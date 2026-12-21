import { Modal, NavLink, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useHotkeys } from '@mantine/hooks';
import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan } from '../api/hooks';
import { appTree } from '../tree/appTree';

export interface SearchHit {
  id: string;
  label: string;
  hint?: string;
  to: { page: string; tab?: string };
}

/** Sources of search hits beyond pages; entity pages register theirs in later phases. */
export const searchSources: ((query: string) => SearchHit[])[] = [];

/** Ctrl+K palette. Only offers what the signed-in person may open. */
export function SearchPalette({ opened, setOpened }: { opened: boolean; setOpened: (v: boolean) => void }) {
  const { t } = useTranslation();
  const can = useCan();
  const nav = useNavigate();
  const [q, setQ] = useState('');
  useHotkeys([['mod+K', () => setOpened(true)]], [], true);

  const hits = useMemo<SearchHit[]>(() => {
    const all: SearchHit[] = [];
    for (const g of appTree)
      for (const p of g.pages) {
        if (!can(p.perm)) continue;
        all.push({ id: p.id, label: t(p.labelKey), to: { page: p.id } });
        for (const tb of p.tabs ?? []) if (can(tb.perm)) all.push({ id: `${p.id}/${tb.id}`, label: t(tb.labelKey), hint: t(p.labelKey), to: { page: p.id, tab: tb.id } });
      }
    const n = q.trim().toLowerCase();
    if (!n) return all.slice(0, 12);
    return [...all, ...searchSources.flatMap((s) => s(n))].filter((h) => h.label.toLowerCase().includes(n) || h.hint?.toLowerCase().includes(n)).slice(0, 30);
  }, [q, can, t]);

  const go = (h: SearchHit) => {
    setOpened(false);
    setQ('');
    void nav(h.to.tab ? { to: '/$page/$tab', params: { page: h.to.page, tab: h.to.tab } } : { to: '/$page', params: { page: h.to.page } });
  };

  return (
    <Modal opened={opened} onClose={() => setOpened(false)} withCloseButton={false} padding="xs" size="lg" yOffset="10vh">
      <Stack gap="xs">
        <TextInput autoFocus data-autofocus placeholder={t('search.placeholder')} value={q} onChange={(e) => setQ(e.currentTarget.value)} onKeyDown={(e) => e.key === 'Enter' && hits[0] && go(hits[0])} />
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
