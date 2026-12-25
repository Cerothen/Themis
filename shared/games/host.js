/*
 * Host script for games (spec 1.x, 2.x and 3.x, docs/spec/game-packages.md). Themis loads it before the game's own scripts,
 * on the tablet (WebView) and in the web console's sandboxed Try/Replay viewer. It is the one
 * place that turns the host's commands into the game's API and the game's calls into the host's.
 *
 *  - window.MDMBridge for the game: onReady, reportProgress, submitAnswer, saveState, speak,
 *    haptic, reportError, requestSkip. Objects are accepted and sent on as JSON text.
 *  - For what needs a permission: request(name, args) and its short forms listen, flashlight,
 *    keepAwake, brightness and stopSpeaking. They and speak return promises; a refusal has the
 *    code NOT_ALLOWED, NOT_AVAILABLE or FAILED. permissions lists what works here. speak calls its
 *    onWord(start, end) as each word begins, where the voice tells (MDM_WORD).
 *  - random(seed): the seeded generator every Themis host has, the same everywhere.
 *  - Game -> host messages (MDM_READY, MDM_SUBMIT_ANSWER, ...) posted to this window are handled
 *    the same way.
 *  - Host -> game: window.__themisHost.send({type: 'MDM_INIT', payload: config}) and MDM_PAUSE,
 *    MDM_RESUME, MDM_MUTE ({muted}), MDM_DESTROY. Each goes to window.MDM.<method>() when the game
 *    defines it, else is posted to the game as a message: never both, so a game that does both
 *    is not started twice.
 *
 * Transport to the host: on Android the app's __themisNative.post(json); in the console a
 * postMessage {source: 'themis-game', json} to the parent, which sends commands back as
 * {type: 'themis-cmd', cmd} (and {type: 'themis-init', config} to start). Kept in
 * shared/games/host.js; the server and the app copy it.
 */
(function () {
  'use strict';
  if (window.__themisHost) return;
  var framed = window.parent !== window;
  function out(m) {
    var s = JSON.stringify(m);
    try {
      if (window.__themisNative) window.__themisNative.post(s);
      else if (framed) window.parent.postMessage({ source: 'themis-game', json: s }, '*');
    } catch (e) {}
  }
  function text(v) {
    if (v === undefined || v === null) return '';
    return typeof v === 'string' ? v : JSON.stringify(v);
  }
  // Calls that wait for an answer.
  var waiting = Object.create(null), calls = 0;
  function ask(m, word) {
    m.id = ++calls;
    return new Promise(function (done, fail) {
      waiting[m.id] = { done: done, fail: fail, word: word };
      out(m);
    });
  }
  // Promises a game may ignore must not end up in its error trap.
  function quiet(p) { p.catch(function () {}); return p; }
  function request(name, args) { return quiet(ask({ type: 'request', name: String(name), args: args || {} })); }
  // Text to 128 bits of state (cyrb128) and numbers from it (sfc32): the same rounds on every platform.
  function random(seed) {
    var t = String(seed), a = 1779033703, b = 3144134277, c = 1013904242, d = 2773480762;
    for (var i = 0; i < t.length; i++) {
      var k = t.charCodeAt(i);
      a = b ^ Math.imul(a ^ k, 597399067);
      b = c ^ Math.imul(b ^ k, 2869860233);
      c = d ^ Math.imul(c ^ k, 951274213);
      d = a ^ Math.imul(d ^ k, 2716044179);
    }
    a = Math.imul(c ^ (a >>> 18), 597399067);
    b = Math.imul(d ^ (b >>> 22), 2869860233);
    c = Math.imul(a ^ (c >>> 17), 951274213);
    d = Math.imul(b ^ (d >>> 19), 2716044179);
    a ^= b ^ c ^ d; b ^= a; c ^= a; d ^= a;
    function next() {
      a |= 0; b |= 0; c |= 0; d |= 0;
      var n = (((a + b) | 0) + d) | 0;
      d = (d + 1) | 0;
      a = b ^ (b >>> 9);
      b = (c + (c << 3)) | 0;
      c = (c << 21) | (c >>> 11);
      c = (c + n) | 0;
      return (n >>> 0) / 4294967296;
    }
    for (i = 0; i < 12; i++) next();
    return next;
  }
  var bridge = {
    permissions: [],
    request: request,
    listen: function (opts) { return request('listen', opts); },
    flashlight: function (on) { return request('flashlight', { on: !!on }); },
    keepAwake: function (on) { return request('keepAwake', { on: !!on }); },
    brightness: function (level) { return request('brightness', { level: level === undefined ? null : level }); },
    stopSpeaking: function () { return request('stopSpeaking'); },
    random: random,
    onReady: function () { out({ type: 'ready' }); },
    reportProgress: function (data) { out({ type: 'progress', data: text(data) }); },
    submitAnswer: function (passed, result) { out({ type: 'submit', passed: !!passed, result: text(result) }); },
    saveState: function (state) { out({ type: 'save', state: text(state) }); },
    speak: function (t, opts) { return quiet(ask({ type: 'speak', text: String(t || ''), rate: Number(opts && opts.rate) || 1 }, opts && opts.onWord)); },
    haptic: function (style) { out({ type: 'haptic', style: String(style || 'LIGHT') }); },
    reportError: function (err) {
      err = err || {};
      out({ type: 'error', code: String(err.code || ''), message: String(err.message || err), fatal: !!err.fatal, crash: !!err.fatal || err.crash === true });
    },
    requestSkip: function () { out({ type: 'skip' }); }
  };
  try { Object.defineProperty(window, 'MDMBridge', { value: bridge, writable: false, configurable: false }); } catch (e) { window.MDMBridge = bridge; }

  // Game -> host as messages (a top-level page posting to window.parent posts to itself).
  var fromGame = {
    MDM_READY: function () { bridge.onReady(); },
    MDM_PROGRESS: function (m) { bridge.reportProgress(pick(m, ['payload', 'data'])); },
    MDM_SUBMIT_ANSWER: function (m) {
      var p = pick(m, ['payload', 'result', 'resultJson', 'data']);
      var passed = m.passed !== undefined ? m.passed : (p && typeof p === 'object' ? p.passed : false);
      bridge.submitAnswer(passed, p);
    },
    MDM_SAVE_STATE: function (m) { bridge.saveState(pick(m, ['payload', 'state', 'stateJson', 'data'])); },
    MDM_SPEAK: function (m) { var p = pick(m, ['payload']) || {}; bridge.speak(m.text !== undefined ? m.text : p.text, m.opts || p.opts || p); },
    MDM_HAPTIC: function (m) { bridge.haptic(m.style || pick(m, ['payload'])); },
    MDM_ERROR: function (m) { bridge.reportError(pick(m, ['payload', 'error']) || m); },
    MDM_REQUEST_SKIP: function () { bridge.requestSkip(); }
  };
  function pick(m, keys) { for (var i = 0; i < keys.length; i++) if (m[keys[i]] !== undefined) return m[keys[i]]; return undefined; }
  window.addEventListener('message', function (e) {
    var m = e.data;
    if (e.source !== window || !m || typeof m.type !== 'string' || !Object.prototype.hasOwnProperty.call(fromGame, m.type)) return;
    fromGame[m.type](m);
  });

  // Host -> game.
  var methods = { MDM_INIT: 'init', MDM_PAUSE: 'pause', MDM_RESUME: 'resume', MDM_MUTE: 'setMuted', MDM_DESTROY: 'destroy' };
  function send(cmd) {
    if (cmd.type === 'MDM_WORD') {
      var s = waiting[cmd.id];
      if (s && typeof s.word === 'function') s.word(cmd.start, cmd.end);
      return;
    }
    if (cmd.type === 'MDM_REPLY') {
      var w = waiting[cmd.id];
      delete waiting[cmd.id];
      if (!w) return;
      if (cmd.ok) return w.done(cmd.value);
      var e = new Error(String(cmd.message || cmd.code));
      e.code = cmd.code;
      return w.fail(e);
    }
    var name = methods[cmd.type];
    if (!name) return;
    var g = window.MDM;
    try {
      if (g && typeof g[name] === 'function') {
        if (cmd.type === 'MDM_INIT') g.init(cmd.payload);
        else if (cmd.type === 'MDM_MUTE') g.setMuted(!!cmd.muted);
        else g[name]();
      } else {
        window.postMessage(cmd, '*');
      }
    } catch (err) {
      bridge.reportError({ code: 'HOST_CALL', message: name + ': ' + String(err && err.message || err), fatal: cmd.type === 'MDM_INIT' });
    }
  }
  // MDM_INIT waits until the game has defined window.MDM (scripts may still be loading) and the
  // page has a size (a WebView can finish loading before it is laid out), for up to 5 s.
  function start(config) {
    [].push.apply(bridge.permissions, config.permissions || []);
    var tries = 0;
    (function go() {
      var sized = window.innerWidth >= 100 && window.innerHeight >= 100;
      if (window.MDM && typeof window.MDM.init === 'function' && sized) init();
      else if (++tries < 100) setTimeout(go, 50);
      else init(); // no MDM.init: the game may listen for the message
    })();
    function init() {
      size('init');
      send({ type: 'MDM_INIT', payload: config });
    }
  }
  // The page size, for the host's debug log: a game laid out at a tiny size draws nothing.
  var sizes = 0;
  function size(why) {
    var vh = -1;
    try {
      var d = document.createElement('div');
      d.style.cssText = 'position:absolute;visibility:hidden;top:0;height:100vh;width:1px';
      document.documentElement.appendChild(d);
      vh = d.getBoundingClientRect().height;
      d.remove();
    } catch (e) {}
    out({ type: 'host', event: why, width: window.innerWidth, height: window.innerHeight, vh: vh, dpr: window.devicePixelRatio || 1 });
  }
  window.addEventListener('resize', function () { if (++sizes <= 5) size('resize'); });
  window.__themisHost = { send: send, start: start };
  // In the console: commands from the parent window.
  var started = false;
  if (framed) window.addEventListener('message', function (e) {
    var m = e.data;
    if (e.source !== window.parent || !m) return;
    if (m.type === 'themis-init' && !started) { started = true; start(m.config); }
    else if (m.type === 'themis-cmd' && m.cmd && m.cmd.type !== 'MDM_INIT') send(m.cmd);
    else if (m.type === 'themis-ping') out({ type: 'pong' }); // a game stuck in a loop doesn't answer
  });

  // "crash" makes skipping free. A broken asset or script must not leave the child on a blank screen.
  window.addEventListener('error', function (e) {
    bridge.reportError({ code: 'UNCAUGHT', message: String(e.message || 'error'), fatal: false, crash: !/^ResizeObserver loop/.test(e.message) });
  });
  window.addEventListener('unhandledrejection', function (e) {
    var r = e.reason;
    // A refused permission or sound that may not start yet isn't the game breaking down.
    var crash = r instanceof Error && typeof r.code !== 'string' && !(r instanceof DOMException);
    bridge.reportError({ code: 'UNHANDLED_REJECTION', message: String(r && r.message || r), fatal: false, crash: crash });
  });
  // Storage of its own: the tablet gives each game and child a real one. The console's sandbox has
  // none and throws, so there it lasts as long as the page.
  function memory() {
    var m = new Map();
    return {
      getItem: function (k) { k = String(k); return m.has(k) ? m.get(k) : null; },
      setItem: function (k, v) { m.set(String(k), String(v)); },
      removeItem: function (k) { m.delete(String(k)); },
      clear: function () { m.clear(); },
      key: function (i) { return Array.from(m.keys())[i] || null; },
      get length() { return m.size; }
    };
  }
  ['localStorage', 'sessionStorage'].forEach(function (n) {
    try { window[n].length; } catch (e) { Object.defineProperty(window, n, { value: memory() }); }
  });
  // Ways around the sandbox: direct connections and pages that outlive the game.
  ['RTCPeerConnection', 'webkitRTCPeerConnection', 'WebTransport'].forEach(function (n) {
    try { Object.defineProperty(window, n, { value: undefined, writable: false, configurable: false }); } catch (e) {}
  });
  // Games must not open dialogs or windows.
  window.alert = window.confirm = window.prompt = function () { return null; };
  window.open = function () { return null; };
  out({ type: 'loaded' });
})();
