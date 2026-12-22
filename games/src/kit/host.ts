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
  speak(text: string, opts?: { rate?: number; onWord?: (start: number, end: number) => void }): Promise<unknown>;
  stopSpeaking(): Promise<unknown>;
  haptic(style: 'LIGHT' | 'MEDIUM' | 'SUCCESS' | 'ERROR'): void;
  random(seed: string): () => number;
}
declare global {
  interface Window { MDMBridge?: Bridge; MDM?: object; __themisHost?: unknown }
}

export const bridge = () => window.MDMBridge;
export const haptic = (style: Parameters<Bridge['haptic']>[0]) => bridge()?.haptic(style);
