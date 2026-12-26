'use strict';

const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { test } = require('node:test');
const { runInNewContext } = require('node:vm');

const key = (name) => 'go-the-dice:' + name;

class Element {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.attributes = {};
    this.disabled = false;
    this.hidden = false;
  }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  append(...children) { this.children.push(...children); }
  appendChild(child) { this.append(child); }
  replaceChildren(...children) { this.children = children; }
  set textContent(text) { this.replaceChildren(String(text)); }
  get textContent() {
    return this.children.map((child) => child instanceof Element ? child.textContent : child).join('');
  }
  set innerHTML(html) {
    assert.equal(html, '');
    this.replaceChildren();
  }
  querySelectorAll(tag) {
    return this.children.filter((child) => child instanceof Element).flatMap((child) =>
      [...(child.tag === tag ? [child] : []), ...child.querySelectorAll(tag)]);
  }
  click() {
    if (!this.disabled) this.onclick();
  }
  addEventListener() {}
  getBoundingClientRect() { return { left: 0, top: 100 }; }
  getContext(kind) {
    if (kind !== '2d') return null;
    return {
      fillRect() {}, save() {}, beginPath() {}, rect() {}, clip() {},
      fillText() {}, restore() {}, putImageData() {}, drawImage() {}, clearRect() {},
      createImageData: (w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }),
    };
  }
}

function open(mode, saved = new Map(), draws = []) {
  const html = readFileSync(__dirname + (mode === 'simple' ? '/simple.html' : '/index.html'), 'utf8');
  const elements = new Map();
  for (const [, tag, id, attributes] of html.matchAll(/<(\w+)\b[^<>]*?\bid="([^"]+)"([^<>]*)>/g)) {
    const element = new Element(tag);
    element.hidden = /\bhidden\b/.test(attributes);
    elements.set(id, element);
  }
  const el = (id) => {
    assert.ok(elements.has(id), 'missing element #' + id);
    return elements.get(id);
  };
  if (mode === 'rich') {
    el('dice').append(el('light'), el('dark'));
    el('tune').append(el('clear'), el('less'), el('more'), el('keep'));
  }
  const timers = [], frames = [];
  const document = {
    getElementById: el,
    createElement: (tag) => new Element(tag),
    createTextNode: String,
    getElementsByTagName: (tag) => [...elements.values()].flatMap((element) =>
      [...(element.tag === tag ? [element] : []), ...element.querySelectorAll(tag)]),
    querySelectorAll(selector) {
      assert.equal(selector, '#tune button,#pool button');
      return [...el('tune').querySelectorAll('button'), ...el('pool').querySelectorAll('button')];
    },
    addEventListener() {},
  };
  const location = { search: '', replace(url) { this.href = url; } };
  const context = {
    document, location,
    localStorage: {
      getItem: (name) => saved.get(name) ?? null,
      setItem: (name, value) => saved.set(name, value),
    },
    crypto: {
      getRandomValues(array) {
        assert.ok(draws.length, 'unexpected random draw');
        array[0] = draws.shift();
      },
    },
    setTimeout: (callback) => timers.push(callback),
    requestAnimationFrame: (callback) => frames.push(callback),
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    performance: { now: () => 1000 },
    innerWidth: 120, innerHeight: 150, devicePixelRatio: 1,
    addEventListener() {},
    Go: class {},
    // Pause the network bootstrap. Rich tests call the real diceReady callback.
    fetch: () => new Promise(() => {}),
  };
  context.window = context;
  const script = mode === 'simple' ? '/simple.js' : '/app.js';
  runInNewContext(readFileSync(__dirname + script, 'utf8'), context, { filename: script.slice(1) });
  return {
    el, location, context,
    finishRoll() {
      const queue = mode === 'simple' ? timers : frames;
      assert.ok(queue.length);
      queue.shift()(1000);
    },
    read: (name) => JSON.parse(saved.get(key(name))),
  };
}

function storage(values) {
  return new Map(Object.entries(values).map(([name, value]) => [key(name), JSON.stringify(value)]));
}

function richAPI(initial, result = { total: 20, omen: 1, text: 'd20 20' }) {
  let pool = initial;
  const requests = [], keeps = [];
  const api = {
    still() {}, lay() {},
    resize: (cols, rows) => new Uint8Array(cols * rows * 4),
    frame: () => ({ hits: [], done: true, moving: false, loose: false }),
    labels: () => [],
    set(request) {
      requests.push(request);
      return request === initial.text || request === '1d20';
    },
    pool: () => pool,
    keep: (value) => keeps.push(value),
    clear: () => { pool = { text: '', mod: 0, groups: [] }; },
    roll(time, dx, dy) {
      assert.deepEqual([time, dx, dy], [1, 0, -1]);
      return result;
    },
  };
  return { api, requests, keeps };
}

const d20 = { text: '1d20', mod: 0, groups: [{ text: '1d20', sides: 20, n: 1, dark: false }] };

test('simple menu controls build, limit and clear the dice request', () => {
  const page = open('simple');
  const { el, read } = page;
  el('clear').click();
  assert.equal(el('roll').disabled, true);
  const light = el('light').children[1], dark = el('dark').children[6];
  assert.equal(light.textContent, 'd6');
  assert.equal(dark.textContent, 'd%');
  for (let i = 0; i < 19; i++) light.click();
  dark.click();
  assert.equal(light.disabled, true);
  assert.equal(dark.disabled, true);
  assert.equal(read('pool'), '19d6+1d100dark');
  el('pool').querySelectorAll('button')[0].click();
  assert.equal(light.disabled, false);
  el('less').click();
  el('keep').click();
  el('keep').click();
  assert.equal(read('pool'), '18d6kl1+1d100kl1dark-1');
  assert.equal(el('mod').textContent, '-1');
  assert.equal(el('keep').textContent, 'keep low');
  el('keep').click();
  assert.equal(el('keep').textContent, 'keep all');
  el('clear').click();
  assert.equal(read('pool'), '');
  assert.equal(read('keep'), 0);
  assert.equal(el('roll').disabled, true);
});

test('simple reads a saved request and records deterministic kept faces', () => {
  const saved = storage({ pool: '2d20kh1+2d20kh1dark-2', keep: 1, sound: false });
  const page = open('simple', saved, [0xffffffff, 0, 19, 2, 5]);
  const { el, read } = page;
  assert.equal(el('dice').children.length, 4);
  el('roll').click();
  assert.equal(el('roll').disabled, true);
  assert.equal(el('say').textContent, 'the dice are cast...');
  page.finishRoll();
  const roll = { pool: '2d20kh1+2d20kh1dark-2', total: 24, omen: 1,
    text: 'd20 (1), d20 20, dark d20 (3), dark d20 6, -2' };
  assert.deepEqual(read('past'), [roll]);
  assert.equal(el('moon').className, 'high');
  assert.equal(el('roll').disabled, false);
  assert.equal(el('past').children[0].textContent, '24  ' + roll.pool + ': ' + roll.text);
  assert.equal(read('sound'), false);
});

test('rich menu reads the saved request, shows history and hands settings to simple', () => {
  const pool = { text: '2d6kl1+1d100kl1dark+3', mod: 3, groups: [
    { text: '2d6kl1', sides: 6, n: 2, dark: false },
    { text: '1d100kl1dark', sides: 100, n: 1, dark: true },
  ] };
  const roll = { pool: pool.text, total: 13, omen: 0, text: 'd6 (5), d6 2, dark d100 8, +3' };
  const saved = storage({ pool: pool.text, keep: -1, past: [roll], view: 'rich', sound: false });
  const rich = open('rich', saved);
  const bridge = richAPI(pool);
  rich.context.diceReady(bridge.api);
  assert.deepEqual(bridge.requests, [pool.text]);
  assert.deepEqual(bridge.keeps, [-1]);
  assert.equal(rich.el('keep').textContent, 'keep low');
  assert.equal(rich.el('mod').textContent, '+3');
  assert.equal(rich.el('pool').children[1].className, 'dark');
  rich.el('log').click();
  assert.equal(rich.el('past').hidden, false);
  assert.equal(rich.el('log').attributes['aria-expanded'], 'true');
  assert.match(rich.el('rolls').textContent, /dark d100 8/);
  rich.el('log').click();
  assert.equal(rich.el('past').hidden, true);
  assert.equal(rich.el('log').attributes['aria-expanded'], 'false');
  rich.el('snd').click();
  assert.equal(rich.el('snd').attributes['aria-pressed'], 'true');
  rich.el('simple').click();
  assert.equal(rich.location.href, 'simple.html');
  assert.equal(rich.read('view'), 'simple');

  const simple = open('simple', saved);
  assert.equal(simple.el('keep').textContent, 'keep low');
  assert.equal(simple.el('mod').textContent, '+3');
  assert.equal(simple.el('dice').children.length, 3);
  assert.match(simple.el('past').textContent, /dark d100 8/);
  assert.equal(simple.read('sound'), true);
  simple.el('more').click();
  simple.el('keep').click();
  simple.el('rich').click();
  assert.equal(simple.read('view'), 'rich');
  const updated = { text: '2d6+1d100dark+4', mod: 4, groups: [
    { ...pool.groups[0], text: '2d6' }, { ...pool.groups[1], text: '1d100dark' },
  ] };
  const reopened = open('rich', saved);
  const reopenedBridge = richAPI(updated);
  reopened.context.diceReady(reopenedBridge.api);
  assert.deepEqual(reopenedBridge.requests, [updated.text]);
  assert.deepEqual(reopenedBridge.keeps, [0]);
  assert.equal(reopened.el('mod').textContent, '+4');
});

for (const mode of ['simple', 'rich']) {
  test(mode + ' saves the newest roll first, trims history and forgets it', () => {
    const old = Array.from({ length: 50 }, (_, i) => ({
      pool: '1d20', total: i % 20 + 1, omen: 0, text: 'old roll ' + i,
    }));
    const saved = storage({ past: old });
    const page = open(mode, saved, [19]);
    const { el, read } = page;
    if (mode === 'rich') page.context.diceReady(richAPI(d20).api);
    el('roll').click();
    assert.equal(el('roll').disabled, true);
    assert.deepEqual(read('past'), old);
    page.finishRoll();
    assert.deepEqual(read('past'), [{ pool: '1d20', total: 20, omen: 1, text: 'd20 20' }, ...old.slice(0, 49)]);
    if (mode === 'rich') el('log').click();
    const list = el(mode === 'rich' ? 'rolls' : 'past');
    assert.equal(list.querySelectorAll('li').length, 50);
    assert.match(list.children[0].textContent, /d20 20/);
    el('forget').click();
    assert.deepEqual(read('past'), []);
    assert.equal(list.querySelectorAll('li').length, 0);
  });

  test(mode + ' recovers from malformed JSON and wrong saved setting types', () => {
    const saved = storage({ keep: '1', past: { bad: true }, sound: false });
    saved.set(key('pool'), '{bad JSON');
    const page = open(mode, saved);
    if (mode === 'rich') {
      const bridge = richAPI(d20);
      page.context.diceReady(bridge.api);
      assert.deepEqual(bridge.requests, ['1d20']);
      page.el('log').click();
      assert.match(page.el('rolls').textContent, /Nothing rolled yet/);
    } else {
      assert.equal(page.el('dice').children.length, 1);
      assert.equal(page.el('past').children.length, 0);
    }
    assert.equal(page.el('keep').textContent, 'keep all');
    assert.equal(page.el('roll').disabled, false);
  });
}

test('rich falls back when Go rejects the saved notation', () => {
  const page = open('rich', storage({ pool: '0d7' }));
  const bridge = richAPI(d20);
  page.context.diceReady(bridge.api);
  assert.deepEqual(bridge.requests, ['0d7', '1d20']);
  assert.equal(page.el('roll').disabled, false);
});

test('simple bounds huge saved counts and modifiers and ignores unusable terms', () => {
  const page = open('simple', storage({ pool: '0d4+2d7+99999999999999999999d6+5d20-123456789+bad' }));
  assert.equal(page.el('dice').children.length, 20);
  assert.equal(page.el('pool').querySelectorAll('button')[0].textContent, '20d6 x');
  assert.equal(page.el('pool').querySelectorAll('button').length, 1);
  assert.equal(page.el('mod').textContent, '-999');
  page.el('less').click();
  assert.equal(page.read('pool'), '20d6-999');
});

for (const mode of ['simple', 'rich']) {
  test(mode + ' keeps valid history when the saved array contains a null entry', () => {
    const roll = { pool: '1d20', total: 20, omen: 1, text: 'd20 20' };
    const page = open(mode, storage({ past: [null, roll] }));
    if (mode === 'rich') {
      page.context.diceReady(richAPI(d20).api);
      page.el('log').click();
    }
    const list = page.el(mode === 'rich' ? 'rolls' : 'past');
    assert.equal(list.querySelectorAll('li').length, 1);
    assert.match(list.textContent, /d20 20/);
  });
}
