import { ActionIcon, Anchor, Button, Drawer, Group, Popover, Text } from '@mantine/core';
import { IconArrowLeft, IconExternalLink, IconHelpCircle, IconInfoCircle } from '@tabler/icons-react';
import { createContext, useContext, useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useEscape } from '../lib/escape';
import { target, helpHref, type Target } from './docs';
import { HelpDoc, plainClick } from './HelpDoc';

const Ctx = createContext<{ show: (to: string) => void }>({ show: () => {} });
export const useHelp = () => useContext(Ctx);

/** What the page or tab around an input is about, for the link in its (i). */
const Topic = createContext('');
export const HelpTopic = Topic.Provider;

/** Shows help beside what the person is doing, so that nothing typed so far is lost. */
export function HelpProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [seen, setSeen] = useState<Target[]>([]);
  const [opened, setOpened] = useState(false);
  const now = seen.at(-1);
  useEscape(opened, () => setOpened(false));
  const api = useMemo(() => ({ show: (to: string) => { setSeen([target(to)]); setOpened(true); } }), []);
  return (
    <Ctx.Provider value={api}>
      {children}
      <Drawer
        opened={opened} onClose={() => setOpened(false)} position="right" size="lg" closeOnEscape={false} zIndex={900} overlayProps={{ backgroundOpacity: 0.25 }}
        title={
          <Group gap="xs">
            {seen.length > 1 && <ActionIcon variant="subtle" aria-label={t('common.back')} onClick={() => setSeen((s) => s.slice(0, -1))}><IconArrowLeft size={18} /></ActionIcon>}
            <Text fw={600}>{t('nav.help')}</Text>
            {now && <Button component="a" href={helpHref(now)} target="_blank" size="compact-sm" variant="subtle" rightSection={<IconExternalLink size={14} />}>{t('help.newTab')}</Button>}
          </Group>
        }
      >
        {now && <HelpDoc {...now} onOpen={(to) => setSeen((s) => [...s, to])} />}
      </Drawer>
    </Ctx.Provider>
  );
}

/** Opens the help about this page. `to` is a document of docs/guide and a heading: schedules.md#windows. */
export function HelpLink({ to, icon }: { to: string; /** Only the question mark, where space is short. */ icon?: boolean }) {
  const { t } = useTranslation();
  const { show } = useHelp();
  const go = { href: helpHref(target(to)), onClick: (e: React.MouseEvent) => { if (plainClick(e)) { e.preventDefault(); show(to); } } };
  return icon
    ? <ActionIcon component="a" variant="subtle" aria-label={t('nav.help')} title={t('nav.help')} {...go}><IconHelpCircle size={18} /></ActionIcon>
    : <Button component="a" variant="subtle" size="compact-sm" leftSection={<IconHelpCircle size={16} />} style={{ flexShrink: 0 }} {...go}>{t('nav.help')}</Button>;
}

/** The title of a window, with its help. */
export function HelpTitle({ to, children }: { to: string; children: ReactNode }) {
  return <Group gap={4} wrap="nowrap"><span>{children}</span><HelpLink to={to} icon /></Group>;
}

/** The (i) that explains one input. `id` is a text under "info" in the catalogues. */
export function Info({ id, text }: { id?: string; /** Already translated, for texts from the registries. */ text?: string }) {
  const { t } = useTranslation();
  const { show } = useHelp();
  const topic = useContext(Topic);
  const [opened, setOpened] = useState(false);
  useEscape(opened, () => setOpened(false));
  // It often sits inside a <label>, which must not move the focus or flip a switch.
  const hold = (e: React.SyntheticEvent) => { e.preventDefault(); e.stopPropagation(); };
  return (
    <Popover width={300} position="top" withArrow shadow="md" opened={opened} onChange={setOpened} withinPortal>
      <Popover.Target>
        <ActionIcon component="button" type="button" variant="transparent" size={18} color="gray" className="kt-info" aria-label={t('help.what')} onClick={(e) => { hold(e); setOpened((o) => !o); }}>
          <IconInfoCircle size={15} />
        </ActionIcon>
      </Popover.Target>
      <Popover.Dropdown onClick={(e) => e.stopPropagation()}>
        <Text size="sm" fw={400} style={{ whiteSpace: 'pre-line' }}>{text ?? t(`info.${id}`)}</Text>
        {topic && <Anchor size="xs" href={helpHref(target(topic))} onClick={(e) => { if (plainClick(e)) { e.preventDefault(); setOpened(false); show(topic); } }}>{t('help.more')}</Anchor>}
      </Popover.Dropdown>
    </Popover>
  );
}

/** Label props for an input that is explained: {...info('ssid', t('f.ssid'))}. */
export const info = (id: string, label: string) => ({ label: <>{label}<Info id={id} /></>, 'aria-label': label });
export type LabelProps = string | ReturnType<typeof info>;
export const labelProps = (l: LabelProps) => (typeof l === 'string' ? { label: l } : l);
