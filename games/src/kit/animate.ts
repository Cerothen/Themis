import { useEffect, useRef, useState } from 'preact/hooks';

/**
 * Plays what the child has set up before the round is judged: at goes from 0 to the length given
 * to run(). Not running it is 0, or the end when there is only something to look at (a replay).
 */
export function useRun(live: boolean, reducedMotion: boolean) {
  const [at, setAt] = useState<number | null>(null);
  const frame = useRef(0);
  useEffect(() => () => cancelAnimationFrame(frame.current), []);
  const run = (length: number, ms: number, then: () => void) => {
    const start = performance.now();
    const step = (now: number) => {
      const t = reducedMotion ? 1 : Math.min(1, (now - start) / ms);
      setAt(t * length);
      if (t < 1) frame.current = requestAnimationFrame(step);
      else then();
    };
    frame.current = requestAnimationFrame(step);
  };
  return { at: at ?? (live ? 0 : Infinity), started: at !== null, run, reset: () => { cancelAnimationFrame(frame.current); setAt(null); } };
}
