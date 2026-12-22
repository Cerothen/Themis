// What Preact and the games use of ES2019, for browsers that stop at ES2018 (docs/spec/game-packages.md).
// tsconfig.json knows only ES2018 and what is declared here, so anything newer doesn't compile.
declare global {
  interface Array<T> {
    flat(): T extends readonly (infer U)[] ? U[] : T[];
    flatMap<U>(f: (v: T, i: number) => U | readonly U[]): U[];
  }
  interface ObjectConstructor { fromEntries<V>(pairs: Iterable<readonly [PropertyKey, V]>): Record<string, V> }
}

const add = (on: object, name: string, value: unknown) => { if (!(name in on)) Object.defineProperty(on, name, { value, writable: true, configurable: true }); };
add(Array.prototype, 'flat', function (this: unknown[]) { return ([] as unknown[]).concat(...this); });
add(Array.prototype, 'flatMap', function (this: unknown[], f: (v: unknown, i: number) => unknown) { return this.map((v, i) => f(v, i)).flat(); });
add(Object, 'fromEntries', (pairs: Iterable<readonly [string, unknown]>) => { const o: Record<string, unknown> = {}; for (const [k, v] of pairs) o[k] = v; return o; });

export {};
