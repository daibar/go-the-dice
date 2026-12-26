// The page round the dice table: buttons, sound, and drawing the characters
// the Go side picks. The rules, the dice and the scene are all in Go.
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const MONO = '"DejaVu Sans Mono", Menlo, Consolas, "Courier New", monospace';
  const KINDS = [4, 6, 8, 10, 12, 20, 100];
  const canvas = $('table'), marks = $('marks'), mctx = marks.getContext('2d');
  const calm = matchMedia('(prefers-reduced-motion: reduce)');
  const now = () => performance.now() / 1000;
  let go = null, cells = null, painter = null, marked = '';
  let cols = 0, rows = 0, cw = 0, ch = 0, moving = false, frameAt = 0, latest = null;

  // --- things kept between visits (the site shares storage, so names start with ours) ---
  const store = {
    get(k, or) { try { const v = JSON.parse(localStorage.getItem('go-the-dice:' + k)); return v === null ? or : v; } catch { return or; } },
    set(k, v) { try { localStorage.setItem('go-the-dice:' + k, JSON.stringify(v)); } catch { /* private mode */ } },
  };
  let past = store.get('past', []);
  past = Array.isArray(past) ? past.filter((r) => r !== null) : [];
  let sound = store.get('sound', true) !== false;

  // --- drawing ---------------------------------------------------------------------------------
  const VERT = 'attribute vec2 p; void main() { gl_Position = vec4(p, 0.0, 1.0); }';
  const FRAG = `precision highp float;
    uniform sampler2D cells, atlas; uniform vec2 grid, cell; uniform float high;
    void main() {
      vec2 at = vec2(gl_FragCoord.x, high - gl_FragCoord.y) / cell, c = floor(at);
      vec4 v = texture2D(cells, (c + 0.5) / grid);
      float g = floor(v.r * 255.0 + 0.5) - 32.0;
      if (g < 0.5) { gl_FragColor = vec4(0.0, 0.0, 0.0, 1.0); return; }
      float ink = texture2D(atlas, vec2((g + at.x - c.x) / 95.0, at.y - c.y)).r;
      gl_FragColor = vec4(v.gba * min(1.0, ink + 0.15), 1.0);   // the character over a faint wash of its colour
    }`;

  // one rectangle: the graphics chip looks up every cell's character and colour
  function glPainter(gl) {
    let cellTex;
    const texture = (unit, filter) => {
      const t = gl.createTexture();
      gl.activeTexture(gl.TEXTURE0 + unit); gl.bindTexture(gl.TEXTURE_2D, t);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, filter); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, filter);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
      return t;
    };
    let prog;
    function build() {
      prog = gl.createProgram();
      for (const [kind, src] of [[gl.VERTEX_SHADER, VERT], [gl.FRAGMENT_SHADER, FRAG]]) {
        const sh = gl.createShader(kind);
        gl.shaderSource(sh, src); gl.compileShader(sh); gl.attachShader(prog, sh);
      }
      gl.linkProgram(prog);
      if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) return false;
      gl.useProgram(prog);
      gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
      gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
      const p = gl.getAttribLocation(prog, 'p');
      gl.enableVertexAttribArray(p); gl.vertexAttribPointer(p, 2, gl.FLOAT, false, 0, 0);
      gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
      cellTex = texture(0, gl.NEAREST); texture(1, gl.NEAREST);
      const at = (n) => gl.getUniformLocation(prog, n);
      gl.uniform1i(at('cells'), 0); gl.uniform1i(at('atlas'), 1);
      return true;
    }
    if (!build()) return null;
    canvas.addEventListener('webglcontextlost', (e) => e.preventDefault());
    canvas.addEventListener('webglcontextrestored', () => { if (build()) resize(); });
    return {
      fit(atlas) {
        gl.viewport(0, 0, canvas.width, canvas.height);
        gl.activeTexture(gl.TEXTURE1); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, atlas);
        const at = (n) => gl.getUniformLocation(prog, n);
        gl.uniform2f(at('grid'), cols, rows); gl.uniform2f(at('cell'), cw, ch); gl.uniform1f(at('high'), canvas.height);
      },
      paint() {
        gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, cellTex);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, cols, rows, 0, gl.RGBA, gl.UNSIGNED_BYTE, cells);
        gl.drawArrays(gl.TRIANGLES, 0, 3);
      },
    };
  }

  // the same picture without WebGL: slower, one character at a time
  function plainPainter(ctx) {
    const tint = document.createElement('canvas'), tctx = tint.getContext('2d');
    let tdata, atlas;
    return {
      fit(a) { atlas = a; tint.width = cols; tint.height = rows; tdata = tctx.createImageData(cols, rows); tdata.data.fill(255); },
      paint() {
        ctx.globalCompositeOperation = 'source-over'; ctx.imageSmoothingEnabled = false;
        ctx.fillStyle = '#000'; ctx.fillRect(0, 0, canvas.width, canvas.height);
        const td = tdata.data;
        for (let r = 0, i = 0; r < rows; r++) {
          for (let c = 0; c < cols; c++, i += 4) {
            const g = cells[i] - 32;
            if (g <= 0) { td[i] = td[i + 1] = td[i + 2] = 0; continue; }
            td[i] = cells[i + 1]; td[i + 1] = cells[i + 2]; td[i + 2] = cells[i + 3];
            ctx.drawImage(atlas, g * cw, 0, cw, ch, c * cw, r * ch, cw, ch);
          }
        }
        tctx.putImageData(tdata, 0, 0);
        ctx.globalCompositeOperation = 'multiply'; ctx.drawImage(tint, 0, 0, cols * cw, rows * ch);
        ctx.globalCompositeOperation = 'lighter'; ctx.globalAlpha = 0.15; ctx.drawImage(tint, 0, 0, cols * cw, rows * ch);
        ctx.globalAlpha = 1;
      },
    };
  }

  function choosePainter() {
    if (!/[?&]plain\b/.test(location.search)) {
      const gl = canvas.getContext('webgl', { alpha: false, antialias: false, depth: false });
      const p = gl && glPainter(gl);
      if (p) return p;
      if (gl) { location.replace('?plain'); return null; } // a canvas can't change its mind
    }
    return plainPainter(canvas.getContext('2d', { alpha: false }));
  }

  function resize() {
    const w = innerWidth, h = innerHeight, dpr = Math.min(devicePixelRatio || 1, 3);
    canvas.width = marks.width = Math.round(w * dpr); canvas.height = marks.height = Math.round(h * dpr);
    // whole device pixels per cell keep the glyphs crisp
    const across = Math.max(3.6, Math.min(5.2, Math.sqrt(w * h) / 190));
    cw = Math.max(3, Math.round(across * dpr)); ch = Math.round(cw * 1.5);
    cols = Math.ceil(canvas.width / cw); rows = Math.ceil(canvas.height / ch);
    const hand = $('hand').getBoundingClientRect(), beside = hand.left > w * 0.3;
    cells = go.resize(cols, rows, ch / cw, beside ? Math.round((w - hand.left - 14) * dpr / cw) : 0,
      beside ? 0 : Math.round((h - hand.top - 14) * dpr / ch));
    const atlas = document.createElement('canvas'); atlas.width = cw * 95; atlas.height = ch;
    const g = atlas.getContext('2d');
    g.fillStyle = '#000'; g.fillRect(0, 0, atlas.width, ch);
    g.fillStyle = '#fff'; g.textAlign = 'center'; g.textBaseline = 'middle';
    g.font = '700 ' + Math.round(ch * 0.98) + 'px ' + MONO;
    for (let i = 1; i < 95; i++) {
      g.save(); g.beginPath(); g.rect(i * cw, 0, cw, ch); g.clip();
      g.fillText(String.fromCharCode(32 + i), (i + 0.5) * cw, ch * 0.54); g.restore();
    }
    painter.fit(atlas);
    marked = ''; frameAt = 0;
  }

  // results over the dice, large enough to read whatever size the dice are
  function mark() {
    const labels = go.labels(), key = JSON.stringify(labels);
    if (key === marked) return;
    marked = key;
    const dpr = canvas.width / innerWidth;
    mctx.clearRect(0, 0, marks.width, marks.height);
    mctx.textAlign = 'center'; mctx.textBaseline = 'middle';
    for (const l of labels) {
      const size = Math.round((l.total ? 30 : 15) * dpr);
      mctx.font = '700 ' + size + 'px ' + MONO;
      const x = l.c * cw, y = l.r * ch, w = mctx.measureText(l.text).width + size * 0.6;
      mctx.fillStyle = 'rgba(5,6,11,.82)'; mctx.fillRect(x - w / 2, y - size * 0.62, w, size * 1.24);
      mctx.fillStyle = l.out ? '#8d8896' : l.best ? '#ffd772' : '#f4eddd';
      mctx.fillText(l.text, x, y + size * 0.06);
      if (l.out) mctx.fillRect(x - w / 2 + 2, y, w - 4, Math.max(1, dpr));
    }
  }

  function tick(ms) {
    requestAnimationFrame(tick);
    // the dice move at up to 40 frames a second; the quiet table needs far fewer
    if (document.hidden || ms - frameAt < (moving ? 24 : calm.matches ? 480 : 78)) return;
    frameAt = ms;
    const f = go.frame(now());
    moving = f.moving || f.loose || now() < layUntil;
    if (f.hits.length) knock(f.hits);
    if (f.done) settled();
    painter.paint(); mark();
  }

  // --- sound: all made on the spot ----------------------------------------------------------------
  let ac = null, out = null, noise = null;
  const quiet = () => { /* no sound, then */ };
  function wake() { try { rouse(); } catch { ac = null; } }
  function rouse() {
    if (!sound) return;
    if (ac) { if (ac.state !== 'running') ac.resume().catch(quiet); return; }
    const AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return;
    ac = new AC(); out = ac.createGain(); out.gain.value = 0.8; out.connect(ac.destination);
    noise = ac.createBuffer(1, ac.sampleRate * 4, ac.sampleRate);
    const d = noise.getChannelData(0);
    for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
    // a light wind
    const src = ac.createBufferSource(), low = ac.createBiquadFilter(), g = ac.createGain(), slow = ac.createOscillator(), deep = ac.createGain();
    src.buffer = noise; src.loop = true; low.type = 'bandpass'; low.frequency.value = 320; low.Q.value = 1.1; g.gain.value = 0.035;
    slow.frequency.value = 0.09; deep.gain.value = 150; slow.connect(deep).connect(low.frequency);
    src.connect(low).connect(g).connect(out); src.start(); slow.start();
  }
  function knock(hits) {
    const loud = Math.max(...hits);
    if (navigator.vibrate && sound && navigator.userActivation?.hasBeenActive) navigator.vibrate(Math.round(5 + 14 * loud));
    if (!ac || !sound) return;
    for (const h of hits.slice(0, 5)) {
      const t = ac.currentTime + Math.random() * 0.02, src = ac.createBufferSource(), f = ac.createBiquadFilter(), g = ac.createGain();
      src.buffer = noise; f.type = 'bandpass'; f.frequency.value = 900 + Math.random() * 1500; f.Q.value = 5;
      g.gain.setValueAtTime(0.75 * h, t); g.gain.exponentialRampToValueAtTime(0.0008, t + 0.07);
      src.connect(f).connect(g).connect(out); src.start(t, Math.random() * 3, 0.1);
      const o = ac.createOscillator(), og = ac.createGain();   // the thud of the table underneath
      o.frequency.setValueAtTime(170, t); o.frequency.exponentialRampToValueAtTime(70, t + 0.09);
      og.gain.setValueAtTime(0.35 * h, t); og.gain.exponentialRampToValueAtTime(0.0008, t + 0.11);
      o.connect(og).connect(out); o.start(t); o.stop(t + 0.13);
    }
  }
  function bell(base, long) {
    if (!ac || !sound) return;
    [[1, 0.2], [2.0, 0.12], [2.4, 0.1], [3.0, 0.06], [4.5, 0.035]].forEach(([m, v]) => {
      const o = ac.createOscillator(), g = ac.createGain(), t = ac.currentTime;
      o.frequency.value = base * m; g.gain.setValueAtTime(v, t); g.gain.exponentialRampToValueAtTime(0.0005, t + long / Math.sqrt(m));
      o.connect(g).connect(out); o.start(t); o.stop(t + long);
    });
  }

  // --- rolling ------------------------------------------------------------------------------------
  let layUntil = 0, busy = false;
  function lay() {
    go.lay(now()); layUntil = now() + 0.8; moving = true; busy = false; latest = null; show();
  }
  function roll(dx = 0, dy = -1) {
    wake();
    const p = go.pool();
    if (busy || !p.groups.length) return;
    latest = { pool: p.text, ...go.roll(now(), dx, dy) };
    busy = moving = true; $('say').textContent = ''; $('past').hidden = true; show();
  }
  // a die let go of from the hand rolls again; the others stay as they are
  function reroll() {
    const r = go.toss(now());
    if (!r) return;
    latest = r === true ? null : { pool: go.pool().text, ...r };
    busy = moving = true; $('say').textContent = ''; show();
  }
  function settled() {
    busy = false;
    if (!latest) { $('say').textContent = 'Some dice are still to be rolled.'; show(); return; }
    $('say').textContent = `${latest.pool}: ${latest.total}. ${latest.text}`;
    past.unshift(latest); past = past.slice(0, 50); store.set('past', past);
    if (latest.omen > 0) bell(523, 3.5); else if (latest.omen < 0) bell(98, 5);
    show();
  }

  // --- buttons ------------------------------------------------------------------------------------
  const keeps = [[0, 'keep all'], [1, 'keep high'], [-1, 'keep low']];
  let keep = 0;
  function show() {
    const p = go.pool(), box = $('pool');
    box.replaceChildren();
    for (const g of p.groups) {
      const b = document.createElement('button'), x = document.createElement('i');
      const name = g.text.replace('dark', '');
      b.className = g.dark ? 'dark' : 'light'; b.textContent = name; x.textContent = '×'; b.append(x);
      b.setAttribute('aria-label', `${g.dark ? 'dark' : 'light'} ${name}: take one away`);
      b.onclick = () => { go.remove(g.sides, g.dark); changed(); };
      box.append(b);
    }
    if (!p.groups.length) box.textContent = 'tap dice to lay them on the table';
    $('mod').textContent = (p.mod < 0 ? '−' : '+') + Math.abs(p.mod);
    $('keep').textContent = keeps.find((k) => k[0] === keep)[1];
    const total = p.groups.reduce((n, g) => n + g.n, 0);
    for (const b of $('dice').querySelectorAll('button')) b.disabled = total >= 20 || busy;
    for (const b of document.querySelectorAll('#tune button,#pool button')) b.disabled = busy;
    $('roll').disabled = busy || !p.groups.length;
    $('roll').textContent = busy ? 'the dice are cast…' : 'ROLL';
    if (!$('past').hidden) list();
  }
  function changed() {
    go.keep(keep);
    store.set('pool', go.pool().text); store.set('keep', keep);
    lay();
  }
  function list() {
    const ol = $('rolls');
    ol.replaceChildren(...past.map((r) => {
      const li = document.createElement('li'), b = document.createElement('b'), s = document.createElement('span'), e = document.createElement('em');
      b.textContent = r.total; b.className = r.omen > 0 ? 'high' : r.omen < 0 ? 'low' : '';
      e.textContent = r.pool; s.append(e, r.text); li.append(b, s);
      return li;
    }));
    if (!past.length) { const p = document.createElement('p'); p.textContent = 'Nothing rolled yet.'; ol.append(p); }
    $('forget').hidden = !past.length;
  }
  function wire() {
    for (const dark of [false, true]) for (const n of KINDS) {
      const b = document.createElement('button');
      b.textContent = n === 100 ? 'd%' : 'd' + n;
      b.setAttribute('aria-label', `add a ${dark ? 'dark' : 'light'} d${n}`);
      b.onclick = () => { wake(); if (go.add(n, dark)) changed(); };
      $(dark ? 'dark' : 'light').append(b);
    }
    $('clear').onclick = () => { go.clear(); keep = 0; changed(); };
    $('less').onclick = () => { go.mod(-1); changed(); };
    $('more').onclick = () => { go.mod(1); changed(); };
    $('keep').onclick = () => { keep = keep === 0 ? 1 : keep === 1 ? -1 : 0; changed(); };
    $('roll').onclick = () => roll();
    $('log').onclick = () => { const p = $('past'); p.hidden = !p.hidden; $('log').setAttribute('aria-expanded', !p.hidden); if (!p.hidden) list(); };
    $('forget').onclick = () => { past = []; store.set('past', past); list(); };
    const voice = () => { $('snd').textContent = 'sound: ' + (sound ? 'on' : 'off'); $('snd').setAttribute('aria-pressed', sound); };
    $('snd').onclick = () => { sound = !sound; store.set('sound', sound); voice(); if (sound) wake(); else if (ac) ac.suspend().catch(quiet); };
    voice();
    $('simple').onclick = () => { store.set('view', 'simple'); location.href = 'simple.html'; };
    // tap the table to roll, swipe it to throw the dice that way, or drag a die to move it
    let from = null;   // where the finger went down: {x, y, slack, die, held, id}
    const cell = (x, y) => { const k = canvas.width / innerWidth; return [x * k / cw, y * k / ch]; };
    const near = (px) => px * canvas.width / innerWidth / cw;
    const down = (x, y, px, id) => {
      if (from && from.held) go.drop();   // a release that never reached us
      from = { x, y, id, slack: near(px), held: false };
      from.die = $('past').hidden && !busy && go.at(...cell(x, y), from.slack);
    };
    const move = (x, y) => {
      if (!from.die) return;
      if (!from.held && Math.hypot(x - from.x, y - from.y) > 6) {
        from.held = from.die = go.grab(...cell(from.x, from.y), from.slack);
        if (from.held) { moving = true; canvas.style.cursor = 'grabbing'; }
      }
      if (from.held) go.drag(...cell(x, y));
    };
    const up = (x, y, cancelled) => {
      const was = from;
      from = null; canvas.style.cursor = '';
      if (was.held) { wake(); if (cancelled) go.drop(); else reroll(); return; }
      if (cancelled) return;
      if (!$('past').hidden) { $('past').hidden = true; $('log').setAttribute('aria-expanded', false); return; }
      const dx = x - was.x, dy = y - was.y;
      if (Math.hypot(dx, dy) > 24) roll(dx, dy); else roll();
    };
    // Fingers come in as touch events, not pointer events: a phone may take a pointer away to
    // scroll or to swipe a page shut, but not a touch whose default has been prevented.
    const finger = (e) => [...e.changedTouches].find((t) => from && t.identifier === from.id);
    const own = { passive: false };
    canvas.addEventListener('touchstart', (e) => {
      if (e.cancelable) e.preventDefault();
      if (e.touches.length > 1) return;   // one die at a time
      const t = e.changedTouches[0];
      down(t.clientX, t.clientY, 20, t.identifier);
    }, own);
    canvas.addEventListener('touchmove', (e) => { if (e.cancelable) e.preventDefault(); const t = finger(e); if (t) move(t.clientX, t.clientY); }, own);
    canvas.addEventListener('touchend', (e) => { if (e.cancelable) e.preventDefault(); const t = finger(e); if (t) up(t.clientX, t.clientY, false); }, own);
    canvas.addEventListener('touchcancel', (e) => { const t = finger(e); if (t) up(t.clientX, t.clientY, true); });
    // a mouse or a pen
    const touch = (e) => e.pointerType === 'touch' && 'ontouchstart' in window;
    canvas.addEventListener('pointerdown', (e) => {
      if (touch(e) || e.button > 0) return;
      down(e.clientX, e.clientY, 4, 'pointer');
      try { canvas.setPointerCapture(e.pointerId); } catch { /* already gone */ }
    });
    canvas.addEventListener('pointermove', (e) => {
      if (touch(e)) return;
      if (from) move(e.clientX, e.clientY);
      else canvas.style.cursor = !busy && go.at(...cell(e.clientX, e.clientY), near(4)) ? 'grab' : '';
    });
    canvas.addEventListener('pointerup', (e) => { if (from && !touch(e)) up(e.clientX, e.clientY, false); });
    canvas.addEventListener('pointercancel', (e) => { if (from && !touch(e)) up(e.clientX, e.clientY, true); });
    addEventListener('keydown', (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
      if ((e.key === ' ' || e.key === 'Enter') && document.activeElement?.tagName !== 'BUTTON') { e.preventDefault(); roll(); }
    });
    let wait = 0;
    addEventListener('resize', () => { clearTimeout(wait); wait = setTimeout(resize, 120); });
    document.addEventListener('visibilitychange', () => { if (ac && sound) (document.hidden ? ac.suspend() : ac.resume()).catch(quiet); });
  }

  window.diceReady = (api) => {
    go = api;
    go.still(calm.matches);
    calm.addEventListener('change', () => go.still(calm.matches));
    wire();
    if (!go.set(store.get('pool', '') || '1d20')) go.set('1d20');
    const k = store.get('keep', 0);
    keep = k === 1 || k === -1 ? k : 0;
    go.keep(keep);
    painter = choosePainter();
    if (!painter) return; // reloading without WebGL
    show(); resize(); lay();
    requestAnimationFrame(tick);
  };

  const failed = (e) => { console.error(e); location.replace('simple.html'); }; // the simple view needs none of this
  (async () => {
    const rt = new Go();
    const got = await fetch('dice.wasm');
    if (!got.ok) throw new Error('dice.wasm: ' + got.status);
    const { instance } = await WebAssembly.instantiate(await got.arrayBuffer(), rt.importObject);
    rt.run(instance).catch(failed);
  })().catch(failed);
})();
