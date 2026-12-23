import './old';
import { render } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import type { Game, Prefs } from './game';
import { gradeOf } from './grades';
import { bridge, haptic, type Config } from './host';
import { Read, read } from './read';
import { Rng } from './rng';
import { calculatorKeys } from './calculator';
import { Button, Calculator, Cheer, Confetti, cx } from './ui';
import './style.css';

interface Report<S> { prompt: string; answer: string; given: string; durationMs: number; state: S }

/** What a seed and a grade make; the host's generator makes it the same everywhere. */
export function puzzle<P, S>(g: Game<P, S>, config: Pick<Config, 'seed' | 'grade'>, random: (seed: string) => () => number): P {
  return g.make(new Rng(random(config.seed), config.seed), gradeOf(config.grade));
}

function Round<P, S>({ g, config, p }: { g: Game<P, S>; config: Config; p: P }) {
  const left = config.replayMode ? (config.replayState as Report<S> | null)?.state : undefined;
  const [s, set] = useState<S>(() => left ?? g.begin(p));
  /** null while playing. A replay starts at what the child left. */
  const [over, setOver] = useState<boolean | null>(null);
  const [view, setView] = useState<'child' | 'answer' | 'play'>(left ? 'child' : config.replayMode ? 'answer' : 'play');
  const [calc, setCalc] = useState(false);
  const [note, setNote] = useState(g.help?.(p) ?? '');
  /** Counts the misses, and shakes the game at each one. */
  const [misses, setMisses] = useState(0);
  const [missed, setMissed] = useState(false);
  const started = useRef(Date.now());
  const live = view === 'play' && over === null;
  const prefs: Prefs = { reducedMotion: false, colorblindMode: false, highContrast: false, ...config.accessibilityPrefs };
  const n = gradeOf(config.grade).n;
  const ready = g.ready?.(p, s) ?? null;
  const prompt = g.prompt(p), title = g.title?.(p) ?? prompt;
  const tries = (typeof g.tries === 'function' ? g.tries(p) : g.tries) ?? 1;
  const calculator = typeof g.calculator === 'function' ? g.calculator(p) : g.calculator;
  const place = g.place?.(p);
  const say = g.say ? g.say(p) : prompt;
  const help = g.help?.(p);
  /** The youngest also hear what to do. */
  const aloud = say === null ? [] : [...(typeof say === 'string' ? [say] : say), ...(help && n <= 2 && !g.audio ? [help] : [])];
  const canSpeak = aloud.length > 0 && !!bridge()?.permissions.includes('speak');

  useEffect(() => {
    if (config.replayMode && !left) set(g.solve(p));
    bridge()?.onReady();
    started.current = Date.now();
    if (g.audio && !config.replayMode) read(aloud);
  }, []);

  const finish = (end: S) => {
    if (!live || missed) return;
    const passed = g.check(p, end);
    set(() => end);
    if (!passed) {
      setMissed(true);
      if (misses + 1 < tries) {
        haptic('ERROR');
        setMisses(misses + 1);
        setNote(g.hint?.(p, end) ?? 'Not yet. Look again.');
        // Long enough to see what was wrong, and that guessing fast doesn't help.
        setTimeout(() => { setMissed(false); if (g.again) set(g.again(p, end)); }, 1200);
        return;
      }
    }
    setOver(passed);
    haptic(passed ? 'SUCCESS' : 'ERROR');
    const report: Report<S> = { prompt, answer: g.answer(p), given: g.given(p, end), durationMs: Date.now() - started.current, state: end };
    // The child sees how it ended before the host takes over.
    setTimeout(() => bridge()?.submitAnswer(passed, report), prefs.reducedMotion ? 300 : 900);
  };
  const show = (v: typeof view) => {
    setView(v);
    setOver(null);
    setMissed(false);
    set(() => (v === 'child' ? left! : v === 'answer' ? g.solve(p) : g.begin(p)));
  };
  const i = config.safeAreaInsets;
  return (
    <div class={cx('page', prefs.reducedMotion && 'still', prefs.highContrast && 'contrast', missed && 'missed')}
      style={i && { paddingTop: i.top + 8, paddingBottom: i.bottom + 8, paddingLeft: i.left + 12, paddingRight: i.right + 12 }}>
      {config.replayMode && (
        <div class="row tabs" role="group">
          {left && <Button kind={view === 'child' ? 'go' : 'soft'} onTap={() => show('child')}>What was answered</Button>}
          <Button kind={view === 'answer' ? 'go' : 'soft'} onTap={() => show('answer')}>Right answer</Button>
          <Button kind={view === 'play' ? 'go' : 'soft'} onTap={() => show('play')}>Play it</Button>
        </div>
      )}
      <div class="head">
        {!g.ownPrompt?.(p) && <h1 class={title.length > 90 ? 'long' : title.length > 40 ? 'mid' : undefined}><Read text={title} /></h1>}
        {canSpeak && <Button kind="soft" label="Read it aloud" onTap={() => read(aloud)}>🔊</Button>}
        {calculator && calculatorKeys(n).length > 0 && <Button kind="soft" label="Calculator" onTap={() => setCalc(true)}>🧮</Button>}
      </div>
      <div class={cx('stage', !live && 'locked')} key={view}>
        <g.View p={p} s={s} set={(v) => { if (live && !missed) set(v as S); }} finish={finish} prefs={prefs} live={live} />
      </div>
      {note && view === 'play' && <p class="note"><Read text={note} /></p>}
      {ready !== null && view === 'play' && <Button kind="go wide" disabled={!live || missed || !ready} onTap={() => finish(s)}>Check</Button>}
      {over && !prefs.reducedMotion && <Confetti />}
      {over && <Cheer seed={config.seed} />}
      {calc && <Calculator grade={n} onClose={() => setCalc(false)}
        use={place && live && !missed ? { fits: (v) => place(s, v) !== null, put: (v) => set((old) => place(old, v) ?? old) } : undefined} />}
    </div>
  );
}

/** Makes a game what the host expects of a package. */
export function run<P, S>(g: Game<P, S>) {
  const start = (config: Config) => {
    const random = bridge()?.random ?? (() => Math.random);
    render(<Round g={g} config={config} p={puzzle(g, config, random)} />, document.getElementById('app')!);
  };
  window.MDM = { init: start, destroy: () => void bridge()?.stopSpeaking() };
  // Opened as a plain file: something to look at while working on it.
  if (!window.__themisHost) start({ seed: '1', grade: 'G3' });
}
