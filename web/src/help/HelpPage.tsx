import { Anchor, Box, Button, Drawer, Group, NavLink, Paper, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { useQuery } from '@tanstack/react-query';
import { IconArrowLeft, IconList, IconSearch } from '@tabler/icons-react';
import { useLocation, useNavigate, useRouter } from '@tanstack/react-router';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useTitle } from '../app/branding';
import { helpHref, HOME, loadDoc, resolve, searchIndex, sections, type Target } from './docs';
import { HelpDoc, plainClick } from './HelpDoc';

/** The documents the contents page links to, under its headings. */
function contents(md: string) {
  return sections(HOME, md).slice(1).map((s) => ({
    title: s.heading,
    docs: [...s.text.matchAll(/\[([^\]]+)\]\(([^)#\s]+\.md)\)/g)].flatMap((m) => { const d = resolve(HOME, m[2]).doc; return d ? [{ title: m[1], path: d.path }] : []; })
      .filter((d, i, all) => all.findIndex((x) => x.path === d.path) === i),
  })).filter((s) => s.docs.length);
}

/** Help: the documents of docs/, with search. The contents stand beside them, or open from a button where there is no room. */
export function HelpPage() {
  const { t } = useTranslation();
  const nav = useNavigate();
  const router = useRouter();
  const at = useLocation();
  const path = decodeURIComponent(at.pathname.replace(/^\/help\/?/, '')) || HOME;
  const [q, setQ] = useState('');
  const [listed, setListed] = useState(false);
  const [wanted] = useDebouncedValue(q.trim(), 150);
  const home = useQuery({ queryKey: ['help', HOME], queryFn: () => loadDoc(HOME), staleTime: Infinity }).data;
  const doc = useQuery({ queryKey: ['help', path], queryFn: () => loadDoc(path), staleTime: Infinity, retry: false }).data;
  const hits = useQuery({ queryKey: ['help-search', wanted], enabled: wanted.length > 1, queryFn: async () => (await searchIndex()).find(wanted) }).data;
  const list = useMemo(() => (home ? contents(home) : []), [home]);
  const heads = useMemo(() => (doc ? sections(path, doc) : []), [doc, path]);
  useTitle(heads[0]?.heading, t('nav.help'));
  const open = (to: Target) => { setQ(''); setListed(false); void nav({ href: helpHref(to) }); };
  const link = (to: Target) => ({ href: helpHref(to), onClick: (e: React.MouseEvent) => { if (plainClick(e)) { e.preventDefault(); open(to); } } });
  const bookmarks = list.map((s) => (
    <div key={s.title}>
      <Text size="xs" c="dimmed" tt="uppercase" px="xs" pt="sm" pb={4}>{s.title}</Text>
      {s.docs.map((d) => <NavLink key={d.path} {...link({ path: d.path, hash: '' })} label={d.title} active={d.path === path} py={4} />)}
    </div>
  ));
  return (
    <Stack>
      <Drawer opened={listed} onClose={() => setListed(false)} title={t('help.contents')} size="xs">{bookmarks}</Drawer>
      <Group wrap="wrap">
        <Button variant="default" size="xs" leftSection={<IconArrowLeft size={14} />} onClick={() => router.history.back()}>{t('common.back')}</Button>
        <Button variant="default" size="xs" hiddenFrom="lg" leftSection={<IconList size={14} />} onClick={() => setListed(true)}>{t('help.contents')}</Button>
        <TextInput size="xs" type="search" flex={1} miw={200} maw={420} leftSection={<IconSearch size={14} />} placeholder={t('help.search')} aria-label={t('help.search')} value={q} onChange={(e) => setQ(e.currentTarget.value)} />
      </Group>
      {wanted.length > 1 && hits && (
        <Paper withBorder p="xs">
          {hits.length === 0 && <Text size="sm" c="dimmed">{t('search.none')}</Text>}
          {hits.map((h) => (
            <NavLink key={h.id} {...link(h)} label={h.heading === h.title ? h.title : `${h.title} › ${h.heading}`} description={h.text.slice(0, 160)} />
          ))}
        </Paper>
      )}
      <Group align="flex-start" wrap="nowrap" gap="xl">
        <Box visibleFrom="lg" w={230} component="nav" aria-label={t('help.contents')} style={{ flexShrink: 0, position: 'sticky', top: 68 }}>
          <ScrollArea.Autosize mah="calc(100dvh - 90px)">
            {bookmarks}
          </ScrollArea.Autosize>
        </Box>
        <Box flex={1} miw={0}><HelpDoc path={path} hash={at.hash} onOpen={open} /></Box>
        {heads.length > 3 && (
          <Stack visibleFrom="xl" gap={4} w={200} style={{ flexShrink: 0, position: 'sticky', top: 68 }}>
            <Text size="xs" c="dimmed" tt="uppercase">{t('help.onThisPage')}</Text>
            <ScrollArea.Autosize mah="calc(100dvh - 120px)">
              <Stack gap={4}>{heads.slice(1).map((h) => <Anchor key={h.hash} size="xs" {...link(h)}>{h.heading}</Anchor>)}</Stack>
            </ScrollArea.Autosize>
          </Stack>
        )}
      </Group>
    </Stack>
  );
}
