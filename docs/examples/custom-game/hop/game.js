// Number Line Hop: an example custom game for Themis (see docs/spec/custom-games-source.md, Part 2).
(function () {
  'use strict';

  function createSeededRng(seedStr) {
    let h = 2166136261 >>> 0;
    for (let i = 0; i < seedStr.length; i++) { h ^= seedStr.charCodeAt(i); h = Math.imul(h, 16777619); }
    let a = h >>> 0;
    return function () {
      a |= 0; a = (a + 0x6D2B79F5) | 0;
      let t = Math.imul(a ^ (a >>> 15), 1 | a);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  // Development fallback so the game also opens straight in a desktop browser.
  const bridge = window.MDMBridge || {
    onReady() {}, speak(t) { try { speechSynthesis.speak(new SpeechSynthesisUtterance(t)); } catch (e) {} },
    submitAnswer(p, s) { console.log('submitAnswer', p, s); }, requestSkip() {}
  };

  const $ = (id) => document.getElementById(id);
  const svgNS = 'http://www.w3.org/2000/svg';
  let puzzle, jump, runs, triesLeft, busy = false, done = false;

  // Grade sets the range of jump sizes.
  const MAX_STEP = { SK: 2, G1: 3, G2: 5, G3: 10, G4: 25 };

  function generate(cfg) {
    const rng = createSeededRng(String(cfg.seed));
    const hops = cfg.settings.hops || 3;
    const maxStep = MAX_STEP[cfg.grade] || 5;
    const step = 1 + Math.floor(rng() * maxStep);
    const start = Math.floor(rng() * step * 2);
    return { start, step, hops, target: start + step * hops, end: start + step * hops + step + Math.floor(rng() * step * 2) };
  }

  function x(n) { return 50 + (n - puzzle.start) * (900 / (puzzle.end - puzzle.start)); }

  function draw(cfg) {
    const b = $('board');
    b.textContent = '';
    const add = (tag, attrs) => { const e = document.createElementNS(svgNS, tag); for (const k in attrs) e.setAttribute(k, attrs[k]); b.appendChild(e); return e; };
    add('line', { x1: 40, y1: 220, x2: 960, y2: 220, class: 'tick' });
    const every = cfg.settings.showTicks === false ? 5 : 1;
    const span = puzzle.end - puzzle.start;
    const labelEvery = Math.max(every, Math.ceil(span / 20));
    for (let n = puzzle.start; n <= puzzle.end; n++) {
      add('line', { x1: x(n), y1: 205, x2: x(n), y2: 235, class: 'tick' });
      if ((n - puzzle.start) % labelEvery === 0 || n === puzzle.target) add('text', { x: x(n), y: 275, class: 'label' }).textContent = n;
    }
    add('ellipse', { cx: x(puzzle.target), cy: 222, rx: 34, ry: 12, class: 'pad' });
    puzzle.frog = add('circle', { cx: x(puzzle.start), cy: 195, r: 22, class: 'frog' });
    puzzle.trail = add('path', { d: '', class: 'trail' });
  }

  function promptText() { return 'The frog starts at ' + puzzle.start + '. Make ' + puzzle.hops + ' equal hops to land on the lily pad at ' + puzzle.target + '.'; }

  function show() { $('jump').textContent = jump; $('less').disabled = busy || jump <= 1; $('more').disabled = busy || jump >= 50; $('run').disabled = busy || done; }

  function run() {
    if (busy || done) return;
    busy = true; show();
    runs.push(jump);
    let n = 0, pos = puzzle.start, d = 'M' + x(pos) + ' 195';
    const hop = () => {
      if (n === puzzle.hops) return finish(pos);
      const from = pos, to = pos + jump, t0 = performance.now();
      const frame = (now) => {
        const k = Math.min(1, (now - t0) / 450);
        const cx = x(from) + (x(to) - x(from)) * k, cy = 195 - Math.sin(Math.PI * k) * 90;
        puzzle.frog.setAttribute('cx', cx); puzzle.frog.setAttribute('cy', cy);
        if (k < 1) requestAnimationFrame(frame);
        else { d += ' Q' + (x(from) + x(to)) / 2 + ' 60 ' + x(to) + ' 195'; puzzle.trail.setAttribute('d', d); pos = to; n++; hop(); }
      };
      requestAnimationFrame(frame);
    };
    hop();
  }

  function finish(pos) {
    busy = false;
    const passed = pos === puzzle.target;
    triesLeft--;
    if (passed || triesLeft <= 0) {
      done = true;
      $('msg').textContent = passed ? 'Splash! Right on the pad.' : 'Out of runs. Each hop was ' + puzzle.step + '.';
      bridge.submitAnswer(passed, JSON.stringify({ start: puzzle.start, target: puzzle.target, hops: puzzle.hops, answer: puzzle.step, runs: runs }));
    } else {
      $('msg').textContent = (pos > puzzle.target ? 'Too far' : 'Not far enough') + ' (landed on ' + pos + '). ' + triesLeft + (triesLeft === 1 ? ' run' : ' runs') + ' left.';
      puzzle.frog.setAttribute('cx', x(puzzle.start)); puzzle.frog.setAttribute('cy', 195); puzzle.trail.setAttribute('d', '');
    }
    show();
  }

  window.MDM = {
    init(config) {
      puzzle = generate(config);
      jump = 1; runs = []; triesLeft = parseInt(config.settings.tries || '3', 10); done = false; busy = false;
      draw(config);
      $('prompt').textContent = promptText();
      $('msg').textContent = '';
      if (config.replayMode && config.replayState && config.replayState.runs) {
        $('msg').textContent = 'Replay: the child tried jumps of ' + config.replayState.runs.join(', ') + '.';
      }
      show();
      bridge.onReady();
    }
  };

  $('less').onclick = () => { if (jump > 1) { jump--; show(); } };
  $('more').onclick = () => { if (jump < 50) { jump++; show(); } };
  $('run').onclick = run;
  $('say').onclick = () => bridge.speak(promptText());

  if (!window.MDMBridge) {
    // Opened directly in a browser: start with a sample config.
    setTimeout(() => { if (!puzzle) window.MDM.init({ seed: '12345678901234567890', grade: 'G2', settings: { hops: 3, showTicks: true, tries: '3' }, replayMode: false, replayState: null }); }, 300);
  }
})();
