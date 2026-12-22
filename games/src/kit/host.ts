/** The part of the host's script that these games use (docs/spec/game-packages.md). */
export interface Config {
  seed: string;
  grade: string;
  permissions?: string[];
  replayMode?: boolean;
  replayState?: unknown;
  accessibilityPrefs?: Partial<import('./game').Prefs>;
  safeAreaInsets?: { top: number; right: number; bottom: number; left: number };
}
interface Bridge {
  permissions: string[];
  onReady(): void;
  submitAnswer(passed: boolean, result: unknown): void;
  speak(text: string, opts?: { rate?: number }): Promise<unknown>;
  stopSpeaking(): Promise<unknown>;
  haptic(style: 'LIGHT' | 'MEDIUM' | 'SUCCESS' | 'ERROR'): void;
  random(seed: string): () => number;
}
declare global {
  interface Window { MDMBridge?: Bridge; MDM?: object; __themisHost?: unknown }
}

export const bridge = () => window.MDMBridge;
export const haptic = (style: Parameters<Bridge['haptic']>[0]) => bridge()?.haptic(style);

const words: [RegExp, string][] = [[/(\d)\s*−\s*(?=\d)/g, '$1 minus '], [/−/g, 'minus '], [/\+/g, ' plus '], [/×/g, ' times '], [/÷/g, ' divided by '], [/ = \?/g, ' equals what'], [/=/g, ' equals '], [/(^|\s)\?(?=\s|$)/g, '$1what'], [/¢/g, ' cents'], [/\bx\b/g, 'ex']];
/** Reads a text aloud, with maths signs as words. */
export const speak = (text: string, rate = 1) => bridge()?.speak(words.reduce((t, [from, to]) => t.replace(from, to), text), { rate });
