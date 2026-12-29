import { Badge, Box, Button, Group, Modal, NavLink, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useHotkeys } from '@mantine/hooks';
import { useQueries, useQuery } from '@tanstack/react-query';
import { IconAdjustments, IconArrowLeft } from '@tabler/icons-react';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan, useRegistry } from '../api/hooks';
import { entityDefs } from '../entities/define';
import { API, rest, type Ent } from '../entities/rest';
import { searchIndex } from '../help/docs';
import { HelpLink, useHelp } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { useEditor } from '../kit/KtEditorStack';
import { showOption, type Wanted } from '../lib/findOption';
import { useRegistryText } from '../lib/registryText';
import { rank } from '../lib/searchRank';
import { appTree, pageById } from '../tree/appTree';
import { EVERY_ITEM, PLACES } from '../tree/options';

interface SearchHit {
  id: string;
  label: string;
  hint?: string;
  /** Searched too, but not shown: the explanation of an option. */
  more?: string;
  icon?: ReactNode;
  open: () => void;
  /** The palette stays open for a second question. */
  stays?: boolean;
}

/** An option that several items have, so the next question is which one. */
interface Asked { wanted: Wanted; items: { kind: string; item: Ent }[] }

/** Ctrl+K palette. Only offers what the signed-in person may open. */
export function SearchPalette({ opened, setOpened, openPersonal }: { opened: boolean; setOpened: (v: boolean) => void; openPersonal: (wanted: Wanted) => void }) {
  const { t } = useTranslation();
  const word = useRegistryText();
  const can = useCan();
  const nav = useNavigate();
  const ed = useEditor();
  const { show } = useHelp();
  const [q, setQ] = useState('');
  const [at, setAt] = useState(0);
  const [asked, setAsked] = useState<Asked | null>(null);
  useHotkeys([['mod+K', () => setOpened(true)]], [], true);

  const defs = [...entityDefs.values()].filter((d) => can(d.viewPerm));
  const lists = useQueries({ queries: defs.map((d) => ({ queryKey: [d.path, d.query ?? {}], queryFn: () => rest<Ent[] | null>('GET', `${API}${d.path}`), enabled: opened, staleTime: 30_000 })) });
  const registry = useRegistry().data;

  const text = q.trim();
  const help = useQuery({ queryKey: ['help-search', text], queryFn: async () => (await searchIndex()).find(text), enabled: opened && !asked && text.length > 2, staleTime: Infinity });
  const row = useRef<HTMLAnchorElement>(null);
  useEffect(() => { row.current?.scrollIntoView({ block: 'nearest' }); }, [at]); // braces: newer browsers return a promise here

  const go = (page: string, tab?: string) => nav(tab ? { to: '/$page/$tab', params: { page, tab } } : { to: '/$page', params: { page } });
  const itemHint = (kind: string, e: Ent) => {
    const what = kind === 'policy' ? t(e.kind === 'device' ? 'f.devicePolicy' : 'f.childPolicy') : t(entityDefs.get(kind)!.one);
    return e.os ? `${what} · ${t(`os.${String(e.os)}`)}` : what;
  };

  const pages = (): SearchHit[] => appTree.flatMap((g) => g.pages).filter((p) => can(p.perm)).flatMap((p) => [
    { id: p.id, label: t(p.labelKey), open: () => void go(p.id) },
    ...(p.tabs ?? []).filter((x) => can(x.perm)).map((x) => ({ id: `${p.id}/${x.id}`, label: t(x.labelKey), hint: t(p.labelKey), open: () => void go(p.id, x.id) })),
  ]);

  const options = (): SearchHit[] => {
    const icon = <IconAdjustments size={16} />;
    const why = (id: string) => (id ? t(`info.${id}`) : '');
    const all: SearchHit[] = [];
    /** An option in the editor of a kind: opened at once where only one item has it. Without any, it opens in a new item, which starts as `fresh`. */
    const inItems = (id: string, label: string, hint: string, more: string, kinds: string[], wanted: Wanted, fits: (e: Ent, kind: string) => boolean = () => true, fresh?: Record<string, unknown>) => {
      const items = kinds.flatMap((kind) => (lists[defs.findIndex((d) => d.kind === kind)]?.data ?? []).filter((e) => fits(e, kind)).map((item) => ({ kind, item })));
      if (!items.length) {
        const def = kinds.length === 1 ? entityDefs.get(kinds[0]) : undefined;
        if (def && fresh && !def.noCreate && can(def.editPerm) && lists[defs.indexOf(def)]?.isSuccess) all.push({ id, label, hint, more, icon, open: () => ed.open(def.kind, null, undefined, fresh, wanted) });
        return;
      }
      const [one] = items;
      all.push({ id, label, hint, more, icon, stays: items.length > 1, open: items.length > 1 ? () => { setAsked({ wanted, items }); setQ(''); setAt(0); } : () => ed.open(one.kind, one.item.id, undefined, undefined, wanted) });
    };
    const each = (kind: string, tab?: string) => [t('search.inEach', { what: t(entityDefs.get(kind)!.many) }), tab].filter(Boolean).join(' › ');
    PLACES.forEach((place, n) => {
      const { page, kind, tab, perm, fits } = place;
      for (const [key, about] of Object.entries(place.options)) {
        const label = t(key), id = `option/${n}/${key}`, wanted = { label, tab };
        if (page) {
          const [pageId, tabId] = page.split('/');
          const p = pageById(pageId), x = p?.tabs?.find((y) => y.id === tabId);
          if (p && x && can(p.perm) && can(x.perm) && can(perm)) all.push({ id, label, hint: `${t(p.labelKey)} › ${t(x.labelKey)}`, more: why(about), icon, open: () => void go(pageId, tabId).then(() => showOption(() => document.querySelector('main'), wanted)) });
        } else if (kind) {
          const mine = kind === 'child' || kind === 'device';
          if (defs.some((d) => d.kind === kind)) inItems(id, label, each(kind), why(about), [kind], wanted, (e) => can(perm, mine ? e.id : undefined) && (!fits || fits(e)), {});
        } else all.push({ id, label, hint: `${t('personal.title')} › ${t(`personal.${tab}`)}`, more: why(about), icon, open: () => openPersonal(wanted) });
      }
    });
    if (defs.some((d) => d.kind === 'policy')) for (const s of registry?.settings ?? []) {
      const tab = registry!.tabs?.find((x) => x.id === s.tab);
      inItems(`setting/${s.key}`, word(s.name), each('policy', tab && word(tab.name)), s.help ? word(s.help) : '', ['policy'], { label: word(s.name), key: s.key, tab: s.tab },
        (e) => (!s.kinds?.length || s.kinds.includes(String(e.kind))) && (e.kind !== 'device' || (s.os ?? []).includes(String(e.os ?? 'android') as never)),
        !s.kinds?.length || s.kinds.includes('child') ? { kind: 'child' } : { kind: 'device', os: s.os?.[0] ?? 'android' });
    }
    if (defs.some((d) => d.kind === 'hardware-group')) for (const f of registry?.hardware ?? [])
      inItems(`feature/${f.id}`, word(f.name), `${each('hardware-group')} · ${t(`os.${f.os}`)}`, '', ['hardware-group'], { label: word(f.name), key: f.id, tab: 'features' }, (e) => e.os === f.os, { os: f.os });
    for (const [key, about] of Object.entries(EVERY_ITEM)) inItems(`every/${key}`, t(key), t('search.inEvery'), why(about), defs.map((d) => d.kind), { label: t(key), tab: 'general' });
    return all;
  };

  /** What was shown last stays while the window fades out. */
  const last = useRef<SearchHit[]>([]);
  const hits = ((): SearchHit[] => {
    if (!opened) return last.current;
    const best = (all: SearchHit[]) => all.map((h) => ({ h, r: rank(text, h.label, h.hint, h.more) })).filter((x) => x.r >= 0).sort((a, b) => a.r - b.r).map((x) => x.h);
    if (asked) return best(asked.items.map(({ kind, item }) => ({ id: `${kind}/${item.id}`, label: item.name, hint: itemHint(kind, item), open: () => ed.open(kind, item.id, undefined, undefined, asked.wanted) }))).slice(0, 50);
    if (!text) return pages().slice(0, 12);
    const items = defs.flatMap((d, i) => (lists[i].data ?? []).map((e): SearchHit => ({ id: `${d.kind}/${e.id}`, label: e.name, hint: t(d.one), open: () => ed.open(d.kind, e.id) })));
    return best([...pages(), ...items, ...options()]).slice(0, 30)
      .concat((help.data ?? []).slice(0, 6).map((s) => ({ id: `help/${s.id}`, label: s.heading, hint: s.heading === s.title ? t('nav.help') : `${t('nav.help')} › ${s.title}`, open: () => show(s.id.replace('guide/', '')) })));
  })();

  last.current = hits;

  const leave = () => setOpened(false);
  const back = () => { setAsked(null); setQ(''); setAt(0); };
  const choose = (h?: SearchHit) => {
    if (!h) return;
    if (!h.stays) leave();
    h.open();
  };
  const keys = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') setAt((n) => Math.min(n + 1, hits.length - 1));
    else if (e.key === 'ArrowUp') setAt((n) => Math.max(n - 1, 0));
    else if (e.key === 'Enter') choose(hits[at]);
    else if (e.key === 'Backspace' && !q && asked) back();
    else return;
    e.preventDefault();
  };

  return (
    <Modal opened={opened} onClose={leave} onExitTransitionEnd={back} withCloseButton={false} padding="xs" size="lg" yOffset="10vh" zIndex={500}>
      <Stack gap="xs">
        {asked && (
          <Group gap="xs">
            <Button size="compact-sm" variant="subtle" leftSection={<IconArrowLeft size={14} />} onClick={back}>{t('common.back')}</Button>
            <Badge variant="light" tt="none">{asked.wanted.label}</Badge>
            <Text size="sm">{t('search.which')}</Text>
          </Group>
        )}
        <Group gap="xs" wrap="nowrap">
          <Box flex={1}>
            <TextInput key={asked ? 'which' : 'all'} autoFocus data-autofocus role="combobox" aria-expanded aria-controls="search-hits" aria-activedescendant={hits[at] && `search-hit-${at}`} aria-label={t('search.open')}
              placeholder={asked ? t('search.which') : t('search.placeholder')} value={q} onChange={(e) => { setQ(e.currentTarget.value); setAt(0); }} onKeyDown={keys} />
          </Box>
          <HelpLink to={WINDOW_HELP.search} icon />
        </Group>
        <ScrollArea.Autosize mah="50vh">
          {hits.length === 0 && <Text c="dimmed" p="sm">{t('search.none')}</Text>}
          <div role="listbox" id="search-hits" aria-label={t('search.open')}>
            {hits.map((h, i) => (
              <NavLink key={h.id} ref={i === at ? row : undefined} id={`search-hit-${i}`} role="option" aria-selected={i === at} tabIndex={-1} active={i === at} label={h.label} description={h.hint} leftSection={h.icon} onClick={() => choose(h)} />
            ))}
          </div>
        </ScrollArea.Autosize>
      </Stack>
    </Modal>
  );
}
