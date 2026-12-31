// Estimates how many different questions each game can ask in each grade, for the help page
// docs/guide/built-in-games.md: `npm run count [-- game,game]` writes ../shared/games/variety.json. About two minutes for all.
//
// It plays many rounds and looks at how often the same question comes back (the Chao1 estimate:
// seen + once² / 2 · twice). That is a lower limit. When nothing came back twice, the number is at least
// rounds² / 2. What does not make another question: the order of answers or tiles, the wrong
// answers beside the right one, people's names, pictures that are only decoration.
import { build } from 'esbuild';
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { cpus } from 'node:os';
import { fileURLToPath } from 'node:url';
import { runInNewContext } from 'node:vm';
import { isMainThread, parentPort, Worker, workerData } from 'node:worker_threads';

const here = fileURLToPath(new URL('.', import.meta.url));
const GRADES = ['JK', 'SK', 'G1', 'G2', 'G3', 'G4', 'G5', 'G6', 'G7', 'G8'];
/** Rounds per grade; fewer where making one takes long. */
const ROUNDS = { tangram: 2000, logic: 6000, word_search: 3000, cannon: 3000, make_way: 400, animal_sort: 1200 };

const sorted = (list) => list.map((v) => JSON.stringify(v)).sort();
/** Only the question of a puzzle made of a text and an answer. */
const quiz = (p, names) => [names.reduce((t, n) => t.replaceAll(n, '@'), p.text).replace(/: (.+) or (.+)\?$/, (_, a, b) => `: ${[a, b].sort()}`), p.answer, p.figure];
/** What makes two rounds the same question. Games of several kinds come as { kind, p }. */
const SAME = {
  'arithmetic.target': (p) => [p.ops, p.target, sorted(p.tiles)],
  'fractions.plates': (p) => [sorted(p.plates), p.more, p.name],
  'fractions.cake': (p) => [p.top, p.bottom, p.slices],
  'measurement.order': (p) => [sorted(p.things.map((t) => t.text ?? t.size)), p.up],
  'measurement.clocks': (p) => p,
  'shapes.holes': (p) => [sorted(p.holes), sorted(p.pieces.map((x) => [x.shape, x.turn]))],
  'shapes.fence': (p) => p,
  // Another kind of animal in the same places is the same puzzle.
  animal_sort: (p) => { const seen = []; return [p.high, p.start.map((t) => t.map((k) => { if (!seen.includes(k)) seen.push(k); return seen.indexOf(k); }))]; },
  balance: (p) => [p.times, p.plus, p.total],
  bolts: (p) => [p.marks, sorted(p.clues)],
  cannon: (p) => [p.launch, p.hoop, p.wall, p.wind],
  circuit: (p) => [p.battery, p.bulbs, p.solution],
  coding: (p) => [p.start, p.facing, p.battery, sorted(p.walls)],
  data_bars: (p) => [p.goal, p.topic, p.wanted, sorted(p.items.map(([, name], i) => [name, p.values[i]]))],
  food_chain: (p) => p.chain,
  // Another animal on the podium is the same puzzle.
  logic: (p) => [p.performers.length, sorted(p.clues), p.clues[0].is === 'size' && p.performers.map((x) => x.size)],
  make_way: (p) => [p.size, sorted(p.vehicles.map((v, i) => [v, p.start[i]]))],
  map_grid: (p) => [p.target, p.how],
  matching: (p) => [p.topic, sorted(p.pairs)],
  money: (p) => [p.target, p.price, p.most, p.coins],
  potion: (p) => [p.target, p.ratio, p.size, p.beakers],
  rotation: (p) => [p.size, p.start, p.target],
  sentences: (p) => p.parts.map((x) => (typeof x === 'string' ? x : x.choices[x.right])),
  // The pictures are new every time; what counts is what differs in which scene.
  spot_difference: (p) => [p.scene, p.lie, sorted(p.differences.map((d) => d.words))],
  spelling: (p) => p.word,
  symmetry: (p) => [p.size, p.line, p.pattern],
  tangram: (p) => sorted(p.solution.map((v, i) => [p.pieces[i], v])),
  timing: (p) => p,
  tracing: (p) => [p.text, p.cursive],
  word_forge: (p) => p.word,
  word_search: (p) => sorted(p.hidden.map((h) => h.word)),
  'lab.float': (p) => sorted(p.things),
  'lab.friction': (p) => [p.fixed, p.from],
  'lab.circuit': (p) => [p.switches, p.bulbs, p.lit],
  'lab.lever': (p) => [p.load, p.at, p.weights],
  'lab.fulcrum': (p) => [p.load, p.push, p.bar],
};
function question(game, puzzle, names) {
  const inner = puzzle.kind && puzzle.p ? puzzle.p : puzzle, kind = puzzle.kind ? `${game}.${puzzle.kind}` : game;
  const same = SAME[kind] ?? SAME[game];
  if (!same && inner.text === undefined) throw new Error(`count.mjs doesn't know what makes two rounds of ${kind} the same`);
  return JSON.stringify([puzzle.kind, same ? same(inner) : quiz(inner, names)]);
}

/** Counts from a map of how often each question came. */
function estimate(seen, rounds) {
  let once = 0, twice = 0;
  for (const n of seen.values()) { if (n === 1) once++; else if (n === 2) twice++; }
  return Math.round(twice ? seen.size + once ** 2 / (2 * twice) : once === rounds ? rounds ** 2 / 2 : seen.size + (once * (once - 1)) / 2);
}

if (isMainThread) {
  const only = process.argv[2]?.split(','), file = `${here}../shared/games/variety.json`, out = only ? JSON.parse(readFileSync(file, 'utf8')) : {};
  const games = readdirSync(`${here}src/games`).sort(), left = games.filter((g) => !only || only.includes(g));
  await Promise.all(Array.from({ length: Math.min(cpus().length, games.length) }, () => new Promise((done, fail) => {
    const next = () => {
      const game = left.shift();
      if (!game) return done();
      new Worker(new URL(import.meta.url), { workerData: game }).on('message', (r) => { out[game] = r; next(); }).on('error', fail);
    };
    next();
  })));
  writeFileSync(file, `${JSON.stringify(Object.fromEntries(games.map((g) => [g, out[g]])), null, 1)}\n`);
} else {
  const game = workerData, rounds = ROUNDS[game] ?? 12000;
  const { outputFiles } = await build({
    stdin: { contents: `import g from './src/games/${game}/index.tsx'; import { puzzle } from './src/kit/run.tsx'; import { NAMES } from './src/kit/people.ts'; globalThis.made = { g, puzzle, NAMES };`, resolveDir: here, loader: 'ts' },
    bundle: true, write: false, platform: 'node', format: 'iife', jsx: 'automatic', jsxImportSource: 'preact', loader: { '.json': 'json', '.css': 'empty' }, logLevel: 'error',
  });
  const window = { addEventListener() {}, localStorage: {}, sessionStorage: {} };
  window.parent = window;
  runInNewContext(readFileSync(`${here}../shared/games/host.js`, 'utf8'), { window, document: {}, setTimeout, Math });
  globalThis.window = window;
  (0, eval)(outputFiles[0].text);
  const { g, puzzle, NAMES } = globalThis.made, { random } = window.MDMBridge, all = new Map(), result = {};
  for (const grade of GRADES) {
    const seen = new Map(), draw = random(`count ${game} ${grade}`);
    for (let i = 0; i < rounds; i++) {
      const key = question(game, puzzle(g, { seed: String(Math.floor(draw() * 1e15)), grade }, random), NAMES);
      seen.set(key, (seen.get(key) ?? 0) + 1);
      all.set(key, (all.get(key) ?? 0) + 1);
    }
    result[grade] = estimate(seen, rounds);
    if (process.env.TIMES) console.log(game, grade, result[grade], seen.size, Math.round(performance.now()));
  }
  parentPort.postMessage({ ...result, all: Math.max(estimate(all, rounds * GRADES.length), ...Object.values(result)) });
}
