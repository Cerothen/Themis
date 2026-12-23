import { Box, Group, Modal, NavLink, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useHotkeys } from '@mantine/hooks';
import { useQueries, useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan } from '../api/hooks';
import { entityDefs } from '../entities/define';
import { API, rest, type Ent } from '../entities/rest';
import { searchIndex } from '../help/docs';
import { HelpLink, useHelp } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { useEditor } from '../kit/KtEditorStack';
import { usePageName } from './branding';
import { appTree } from '../tree/appTree';

export interface SearchHit {
  id: string;
  label: string;
  hint?: string;
  open: () => void;
}

/** Ctrl+K palette. Only offers what the signed-in person may open. */
export function SearchPalette({ opened, setOpened }: { opened: boolean; setOpened: (v: boolean) => void }) {
  const { t } = useTranslation();
  const can = useCan();
  const pageName = usePageName();
  const nav = useNavigate();
  const ed = useEditor();
  const { show } = useHelp();
  const [q, setQ] = useState('');
  useHotkeys([['mod+K', () => setOpened(true)]], [], true);

  const defs = [...entityDefs.values()].filter((d) => can(d.viewPerm));
  const lists = useQueries({ queries: defs.map((d) => ({ queryKey: [d.path, d.query ?? {}], queryFn: () => rest<Ent[] | null>('GET', `${API}${d.path}`), enabled: opened, staleTime: 30_000 })) });

  const text = q.trim();
  const help = useQuery({ queryKey: ['help-search', text], queryFn: async () => (await searchIndex()).find(text), enabled: opened && text.length > 2, staleTime: Infinity });

  const hits = (() => {
    const go = (page: string, tab?: string) => () => void nav(tab ? { to: '/$page/$tab', params: { page, tab } } : { to: '/$page', params: { page } });
    const all: SearchHit[] = [];
    for (const g of appTree)
      for (const p of g.pages) {
        if (!can(p.perm)) continue;
        all.push({ id: p.id, label: pageName(p), open: go(p.id) });
        for (const tb of p.tabs ?? []) if (can(tb.perm)) all.push({ id: `${p.id}/${tb.id}`, label: t(tb.labelKey), hint: pageName(p), open: go(p.id, tb.id) });
      }
    const n = text.toLowerCase();
    if (!n) return all.slice(0, 12);
    const items = defs.flatMap((d, i) => (lists[i].data ?? []).map((e): SearchHit => ({ id: `${d.kind}/${e.id}`, label: e.name, hint: t(d.one), open: () => ed.open(d.kind, e.id) })));
    const found = [...all, ...items].filter((h) => h.label.toLowerCase().includes(n) || h.hint?.toLowerCase().includes(n));
    // Names that start with the text come first.
    return found.sort((a, b) => Number(b.label.toLowerCase().startsWith(n)) - Number(a.label.toLowerCase().startsWith(n))).slice(0, 30)
      .concat((help.data ?? []).slice(0, 6).map((s) => ({ id: `help/${s.id}`, label: s.heading, hint: s.heading === s.title ? t('nav.help') : `${t('nav.help')} › ${s.title}`, open: () => show(s.id.replace('guide/', '')) })));
  })();

  const go = (h: SearchHit) => {
    setOpened(false);
    setQ('');
    h.open();
  };

  return (
    <Modal opened={opened} onClose={() => setOpened(false)} withCloseButton={false} padding="xs" size="lg" yOffset="10vh" zIndex={500}>
      <Stack gap="xs">
        <Group gap="xs" wrap="nowrap">
          <Box flex={1}><TextInput autoFocus data-autofocus placeholder={t('search.placeholder')} value={q} onChange={(e) => setQ(e.currentTarget.value)} onKeyDown={(e) => e.key === 'Enter' && hits[0] && go(hits[0])} /></Box>
          <HelpLink to={WINDOW_HELP.search} icon />
        </Group>
        <ScrollArea.Autosize mah="50vh">
          {hits.length === 0 && <Text c="dimmed" p="sm">{t('search.none')}</Text>}
          {hits.map((h) => (
            <NavLink key={h.id} label={h.label} description={h.hint} onClick={() => go(h)} />
          ))}
        </ScrollArea.Autosize>
      </Stack>
    </Modal>
  );
}
