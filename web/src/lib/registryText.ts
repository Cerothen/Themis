import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

type Words = Record<string, string>;

// Names and help of settings, hardware features and permissions live in shared/*.yaml in
// English. These catalogues translate them by their English text; what is missing stays English.
const loaders: Record<string, () => Promise<{ default: Words }>> = {
  fr: () => import('../locales/registry/fr.json'),
  de: () => import('../locales/registry/de.json'),
  it: () => import('../locales/registry/it.json'),
};
const loaded = new Map<string, Words>();

/** Translates text that comes from the shared registries. */
export function useRegistryText(): (text: string) => string {
  const lang = useTranslation().i18n.language;
  const [words, setWords] = useState(loaded.get(lang));
  useEffect(() => {
    let stale = false;
    setWords(loaded.get(lang));
    if (loaders[lang] && !loaded.has(lang)) {
      loaders[lang]().then((m) => {
        loaded.set(lang, m.default);
        if (!stale) setWords(m.default);
      }, () => undefined);
    }
    return () => { stale = true; };
  }, [lang]);
  return useCallback((text) => words?.[text] ?? text, [words]);
}

/** Permissions as pick-list options under their group headings. */
export function permissionOptions(perms: { id: string; name: string; group: string }[], word: (s: string) => string) {
  const groups = new Map<string, { value: string; label: string }[]>();
  for (const p of perms) groups.set(p.group, [...(groups.get(p.group) ?? []), { value: p.id, label: word(p.name) }]);
  return [...groups].map(([group, items]) => ({ group: word(group), items }));
}
