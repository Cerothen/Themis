import { expect, it } from 'vitest';
import '../entities';
import { entityDefs } from '../entities/define';
import { EDITOR_HELP } from '../help/topics';
import en from '../locales/en.json';
import { appTree } from './appTree';
import { EVERY_ITEM, NOT_LISTED, PLACES } from './options';

const files = import.meta.glob(['../entities/**/*.tsx', '../pages/*.tsx', '../app/PersonalSettings.tsx', '../app/SecurityTabs.tsx', '../app/SecondStep.tsx'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const code = Object.values(files).join('\n');
const text = (key: string) => key.split('.').reduce<unknown>((o, k) => (o as Record<string, unknown> | undefined)?.[k], en);
const listed = [...PLACES.map((p) => p.options), EVERY_ITEM].flatMap((o) => Object.entries(o));
/** Fields whose label is written out: label={t('…')} or info('…', t('…')) on an input, and the fields made by useBind. */
const fields = [
  ...code.matchAll(/<(?:\w*(?:Input|Textarea|TagsInput)|Select|MultiSelect|Switch|Checkbox|SegmentedControl|PickLink|AppField)\b[^<]*?\b(?:label=\{t\(|info\('\w+', t\()'([\w.]+)'\)/g),
  ...code.matchAll(/\bb\.\w+\('\w+', t\('([\w.]+)'\)/g),
].map((m) => m[1]);

it('knows every field, as an option or as something else', () => {
  expect(fields.length).toBeGreaterThan(80);
  const known = new Set([...listed.map(([k]) => k), ...NOT_LISTED]);
  expect([...new Set(fields)].filter((k) => !known.has(k))).toEqual([]);
  expect(NOT_LISTED.filter((k) => !fields.includes(k))).toEqual([]);
});

it('names options by labels that exist, with the explanation of their field', () => {
  expect(listed.filter(([k, about]) => typeof text(k) !== 'string' || (about && typeof text(`info.${about}`) !== 'string'))).toEqual([]);
  const explained = [...code.matchAll(/info\('(\w+)', t\('([\w.]+)'\)\)/g)].map((m) => `${m[2]}: ${m[1]}`);
  expect(listed.filter(([k, about]) => !about && explained.some((e) => e.startsWith(`${k}: `)))).toEqual([]);
});

it('names pages, kinds and tabs that exist', () => {
  const tabs = appTree.flatMap((g) => g.pages).flatMap((p) => (p.tabs ?? []).map((x) => `${p.id}/${x.id}`));
  expect(PLACES.filter((p) => p.page && !tabs.includes(p.page))).toEqual([]);
  expect(PLACES.filter((p) => p.kind && !entityDefs.has(p.kind))).toEqual([]);
  expect(PLACES.filter((p) => p.kind && p.tab && p.tab !== 'general' && !EDITOR_HELP[`${p.kind}/${p.tab}`] && !new RegExp(`id: '${p.tab}'`).test(code))).toEqual([]);
});
