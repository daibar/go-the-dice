// The simple view, for slow or old devices: plain text in the page, no Go, no
// canvas, nothing running between rolls, and old-style script on purpose.
// It reads and writes the same saved state as the rich view (app.js):
//   go-the-dice:pool   notation, as internal/roll writes it
//   go-the-dice:keep   0 all, 1 highest, -1 lowest
//   go-the-dice:dice   "light" or "dark"
//   go-the-dice:past   [{pool, total, omen, text}], newest first, at most 50
//   go-the-dice:sound  used by the rich view, left alone here
//   go-the-dice:view   "rich" or "simple": the one to open next time
(function () {
  'use strict';
  var KINDS = [4, 6, 8, 10, 12, 20, 100], MAX = 20, MAXMOD = 999;
  var count = {}, mod = 0, keep = 0, past = [], busy = false, dark = false, shown = [];
  function $(id) { return document.getElementById(id); }
  function get(k, or) { try { var v = JSON.parse(localStorage.getItem('go-the-dice:' + k)); return v === null ? or : v; } catch (e) { return or; } }
  function set(k, v) { try { localStorage.setItem('go-the-dice:' + k, JSON.stringify(v)); } catch (e) { /* private mode */ } }

  function size() { var n = 0, i; for (i = 0; i < KINDS.length; i++) n += count[KINDS[i]] || 0; return n; }
  function group(k) { return count[k] + 'd' + k + (keep > 0 ? 'kh1' : keep < 0 ? 'kl1' : ''); }
  function notation() {
    var parts = [], i, s;
    for (i = 0; i < KINDS.length; i++) if (count[KINDS[i]]) parts.push(group(KINDS[i]));
    s = parts.join('+');
    return mod ? s + (mod > 0 && s ? '+' : '') + mod : s;
  }
  function read(s) {
    var terms = String(s).match(/[+-]?[^+-]+/g) || [], i, m;
    count = {}; mod = 0;
    for (i = 0; i < terms.length; i++) {
      if ((m = /^\+?(\d+)d(\d+)(k[hl]\d+)?$/.exec(terms[i])) && KINDS.indexOf(+m[2]) >= 0) {
        count[m[2]] = (count[m[2]] || 0) + Math.min(+m[1], MAX - size());
      } else if (/^[+-]?\d+$/.test(terms[i])) mod += +terms[i];
    }
    mod = Math.max(-MAXMOD, Math.min(MAXMOD, mod));
  }

  // 1..n from the secure source, every value equally likely
  function fair(n) {
    var a = new Uint32Array(1), limit = Math.floor(4294967296 / n) * n;
    do { (window.crypto || window.msCrypto).getRandomValues(a); } while (a[0] >= limit);
    return a[0] % n + 1;
  }
  function throwAll() {
    var dice = [], total = mod, hi = 0, lo = 0, text = [], i, j, d, best;
    for (i = 0; i < KINDS.length; i++) {
      best = null;
      for (j = 0; j < (count[KINDS[i]] || 0); j++) {
        d = { sides: KINDS[i], value: fair(KINDS[i]), out: keep !== 0 };
        dice.push(d);
        if (!best || (d.value - best.value) * keep > 0) best = d;
      }
      if (best) best.out = false;
    }
    for (i = 0; i < dice.length; i++) {
      d = dice[i];
      if (!d.out) {
        total += d.value;
        if (d.sides === 20 && d.value === 20) hi = 1;
        if (d.sides === 20 && d.value === 1) lo = 1;
      }
      text.push('d' + d.sides + ' ' + (d.out ? '(' + d.value + ')' : d.value));
    }
    if (mod) text.push((mod > 0 ? '+' : '') + mod);
    return { dice: dice, roll: { pool: notation(), total: total, omen: hi - lo, text: text.join(', ') } };
  }

  // --- pictures ---
  var SHAPES = {
    4: ['   .   ', '  / \\  ', ' /###\\ ', "'-----'"], 6: ['.-----.', '| ### |', '|     |', "'-----'"],
    8: ['  / \\  ', ' /###\\ ', ' \\   / ', '  \\ /  '], 10: ['  .^.  ', ' /###\\ ', '<     >', " '.v.' "],
    12: ['  .-.  ', ".'###'.", ' \\   / ', "  '-'  "], 20: [' .---. ', '/ ### \\', '\\     /', " '---' "],
    100: ['.-----.', '( ### )', '(  %  )', "'-----'"]
  };
  function centre(s, n) { s = String(s); while (s.length < n) s = s.length % 2 ? s + ' ' : ' ' + s; return s; }
  function picture(sides, face) { return SHAPES[sides].join('\n').replace('###', centre(face, 3)); }
  function moon(total) {
    return ['  .        _.-----._        .   ', '     *   .\'         \'.   .      ', '        /' + centre(total, 13) + '\\       +',
      '  .     \\             /    *   ', "         '._       _.'          ", "   /\\  /\\   '-----'   /\\   /\\ /\\", '~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~'].join('\n');
  }
  function showDice(dice) {
    var box = $('dice'), i, p;
    shown = dice;
    box.innerHTML = '';
    for (i = 0; i < dice.length; i++) {
      p = document.createElement('pre');
      p.className = (dark ? 'dark' : 'light') + (dice[i].out ? ' out' : '');
      p.appendChild(document.createTextNode(picture(dice[i].sides, dice[i].value)));
      box.appendChild(p);
    }
  }
  function lay() {
    var dice = [], i, j;
    for (i = 0; i < KINDS.length; i++) for (j = 0; j < (count[KINDS[i]] || 0); j++) dice.push({ sides: KINDS[i], value: '?' });
    showDice(dice); $('moon').textContent = moon(''); $('moon').className = ''; $('say').textContent = '';
  }

  // --- the page ---
  function button(text, label, f) {
    var b = document.createElement('button');
    b.textContent = text; b.setAttribute('aria-label', label); b.onclick = f;
    return b;
  }
  function show() {
    var box = $('pool'), i, all;
    box.innerHTML = '';
    KINDS.forEach(function (k) {
      if (!count[k]) return;
      box.appendChild(button(group(k) + ' x', group(k) + ': take one d' + k + ' away', function () { count[k]--; changed(); }));
      box.appendChild(document.createTextNode(' '));
    });
    if (!size()) box.textContent = 'tap dice to add them';
    $('mod').textContent = (mod < 0 ? '' : '+') + mod;
    $('colour').textContent = dark ? 'dark dice' : 'light dice';
    $('keep').textContent = keep > 0 ? 'keep high' : keep < 0 ? 'keep low' : 'keep all';
    all = document.getElementsByTagName('button');
    for (i = 0; i < all.length; i++) all[i].disabled = busy;
    all = $('add').children;
    for (i = 0; i < all.length; i++) all[i].disabled = busy || size() >= MAX;
    $('roll').disabled = busy || !size();
  }
  function list() {
    var ul = $('past');
    ul.innerHTML = '';
    past.forEach(function (r) {
      var li = document.createElement('li'), b = document.createElement('b');
      b.textContent = r.total; li.appendChild(b);
      li.appendChild(document.createTextNode('  ' + r.pool + ': ' + r.text)); ul.appendChild(li);
    });
  }
  function changed() { set('pool', notation()); set('keep', keep); lay(); show(); }
  function roll() {
    if (busy || !size()) return;
    var r = throwAll();
    busy = true; lay(); show(); $('say').textContent = 'the dice are cast...';
    setTimeout(function () {   // one short pause instead of an animation
      busy = false;
      showDice(r.dice);
      $('moon').textContent = moon(r.roll.total);
      $('moon').className = r.roll.omen > 0 ? 'high' : r.roll.omen < 0 ? 'low' : '';
      $('say').textContent = r.roll.text + ' = ' + r.roll.total;
      past.unshift(r.roll); past = past.slice(0, 50); set('past', past);
      show(); list();
    }, 350);
  }

  read(get('pool', '') || '1d20');
  keep = get('keep', 0); if (keep !== 1 && keep !== -1) keep = 0;
  dark = get('dice', 'light') === 'dark';
  past = get('past', []); if (!Array.isArray(past)) past = [];
  set('view', 'simple');
  KINDS.forEach(function (k) {
    $('add').appendChild(button(k === 100 ? 'd%' : 'd' + k, 'add a d' + k, function () { count[k] = (count[k] || 0) + 1; changed(); }));
  });
  $('clear').onclick = function () { count = {}; mod = 0; keep = 0; changed(); };
  $('less').onclick = function () { mod = Math.max(-MAXMOD, mod - 1); changed(); };
  $('more').onclick = function () { mod = Math.min(MAXMOD, mod + 1); changed(); };
  $('keep').onclick = function () { keep = keep === 0 ? 1 : keep === 1 ? -1 : 0; changed(); };
  $('colour').onclick = function () { dark = !dark; set('dice', dark ? 'dark' : 'light'); showDice(shown); show(); };
  $('roll').onclick = roll;
  $('rich').onclick = function () { set('view', 'rich'); };
  $('forget').onclick = function () { past = []; set('past', past); list(); };
  lay(); show(); list();
})();
