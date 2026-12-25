import { describe, expect, it } from 'vitest';
import ios from '../../shared/guides/ios.json';
import windows from '../../shared/guides/windows.json';
import en from './locales/en.json';
import fr from './locales/fr.json';
import de from './locales/de.json';
import it_ from './locales/it.json';

import regFr from './locales/registry/fr.json';
import regDe from './locales/registry/de.json';
import regIt from './locales/registry/it.json';

const mods = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.*', '!./api/schema.d.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const src = Object.values(mods).join('\n');
const literal = new Set([...src.matchAll(/\b(?:t|tk|labelKey:\s*tk)\(\s*['"]([\w.]+)['"]/g)].map((m) => m[1]));
for (const m of src.matchAll(/\?\s*'(\w+\.[\w.]+)'\s*:\s*'(\w+\.[\w.]+)'/g)) literal.add(m[1]).add(m[2]);
const prefixes = [...src.matchAll(/\bt\(\s*`([\w.]*)\$\{/g)].map((m) => m[1]);
const flat = (o: Record<string, unknown>, p = ''): string[] =>
  Object.entries(o).flatMap(([k, v]) => (v && typeof v === 'object' ? flat(v as Record<string, unknown>, p + k + '.') : [p + k]));
const enKeys = flat(en);

// Counted texts are used by their plain key.
const plain = (k: string) => k.replace(/_(one|other)$/, '');
const enPlain = new Set([...enKeys, ...enKeys.map(plain)]);

describe('i18n catalogues', () => {
  it('has every key the code uses', () => {
    expect([...literal].filter((k) => !enPlain.has(k))).toEqual([]);
  });
  it('has no unused keys', () => {
    expect(enKeys.filter((k) => !literal.has(k) && !literal.has(plain(k)) && !prefixes.some((p) => k.startsWith(p)))).toEqual([]);
  });
  for (const [name, cat] of Object.entries({ fr, de, it: it_ })) {
    it(`${name} matches en once translated`, () => {
      const keys = flat(cat);
      if (keys.length === 0) return;
      expect(enKeys.filter((k) => !keys.includes(k))).toEqual([]);
      expect(keys.filter((k) => !enKeys.includes(k))).toEqual([]);
    });
  }
  // A setting renamed in shared/ needs its new English text here as well.
  const shared = Object.values(import.meta.glob(['../../shared/policy/settings.yaml', '../../shared/hardware/features.yaml', '../../shared/permissions.yaml', '../../shared/notify/services.yaml'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>).map((x) => x.split('\nevents:')[0]).join('\n'); // events have their own keys (n.event.*)
  const field = '\\b(?:name|short|help|group|section|none): ';
  const texts = shared.split('\n').flatMap((l) => [...l.matchAll(new RegExp(l.includes('{') ? `${field}(?:"([^"]*)"|([^,}]*))` : `^[\\s-]*${field}(?:"([^"]*)"|([^#>|]+))`, 'g'))]).map((m) => (m[1] ?? m[2]).trim()).filter(Boolean).concat(ios.steps.map((x) => x.text), windows.steps.map((x) => x.text), windows.smartAppControl);
  for (const [name, cat] of Object.entries({ fr: regFr, de: regDe, it: regIt })) {
    it(`${name} translates the shared registries`, () => {
      expect(texts.length).toBeGreaterThan(100);
      expect(texts.filter((x) => !(x in cat))).toEqual([]);
    });
  }
});
