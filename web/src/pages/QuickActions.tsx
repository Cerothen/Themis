import { Button, Card, Chip, Group, Menu, SegmentedControl, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconChevronDown, IconMessage, IconVolume } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { Info } from '../help/help';
import { KtColorDot } from '../kit/KtColorBadge';
import { useFormat } from '../lib/format';
import { MessageChildren, VolumeOfChildren } from './SendMessage';

type Child = Schemas['ChildLive'];
type Mode = Schemas['TempWindow']['mode'];

/** Minutes offered as extra time, as the length of a window, and as the limit in one. */
const EXTRA = [15, 30, 60], LASTS = [30, 60, 120], LIMITS = [15, 30, 60, 90];
const TODAY = 'today';

/** When a window that starts now ends. */
function endOf(lasts: string): Date {
  if (lasts !== TODAY) return new Date(Date.now() + Number(lasts) * 60_000);
  const midnight = new Date();
  midnight.setHours(24, 0, 0, 0);
  return midnight;
}

/** Extra time and changed rules for several children at once, in two or three taps. */
export function QuickActions() {
  const { t } = useTranslation();
  const can = useCan();
  const fmt = useFormat();
  const qc = useQueryClient();
  const [picked, setPicked] = useState<string[]>([]);
  const [Doing, setDoing] = useState<typeof MessageChildren | null>(null);
  const [lasts, setLasts] = useState(String(LASTS[1]));
  const children = useQuery({ queryKey: ['live'], queryFn: () => unwrap(api.GET('/api/v1/live')), refetchInterval: 60_000 }).data?.children?.filter((c) => can('children.time', c.id)) ?? [];
  const chosen = children.length === 1 ? children : children.filter((c) => picked.includes(c.id));

  const run = useMutation({
    /** Does the same for each child, and tells for whom it worked. */
    mutationFn: async ({ what }: { what: (c: Child) => Promise<unknown>; done: string }) => {
      const results = await Promise.allSettled(chosen.map(what));
      return chosen.map((c, i) => ({ name: c.name, error: results[i].status === 'rejected' ? errorText(results[i].reason) : undefined }));
    },
    onSuccess: (r, { done }) => {
      const ok = r.filter((x) => !x.error).map((x) => x.name);
      if (ok.length) notifications.show({ message: `${ok.join(', ')}: ${done}`, color: 'green' });
      for (const x of r) if (x.error) notifications.show({ message: `${x.name}: ${x.error}`, color: 'red', autoClose: 10_000 });
    },
    onSettled: () => { for (const key of ['live', 'child-time', 'temp-windows']) void qc.invalidateQueries({ queryKey: [key] }); },
  });
  const give = (minutes: number) => run.mutate({
    done: t('quick.given', { time: fmt.duration(minutes * 60) }),
    what: (c) => unwrap(api.POST('/api/v1/children/{id}/time', { params: { path: { id: c.id } }, body: { target: 'now', seconds: minutes * 60 } })),
  });
  const start = (mode: Mode, limitMinutes = 0) => {
    const ends = endOf(lasts);
    // Quick means strict: the limit is all there is. The child's own page has the choice.
    const body = { mode, limitMinutes, earningAllowed: false, allowBank: false, startsAt: new Date().toISOString(), endsAt: ends.toISOString() } as Schemas['TempWindow'];
    run.mutate({
      done: t('live.temp', { mode: `${t(`kid.mode.${mode}`)}${limitMinutes ? ` (${fmt.duration(limitMinutes * 60)})` : ''}`, when: fmt.time(ends.toISOString()) }),
      what: (c) => unwrap(api.POST('/api/v1/children/{id}/temp-windows', { params: { path: { id: c.id } }, body })),
    });
  };
  const back = () => run.mutate({
    done: t('quick.isBack'),
    what: async (c) => {
      const windows = await unwrap(api.GET('/api/v1/children/{id}/temp-windows', { params: { path: { id: c.id } } }));
      for (const w of windows ?? []) await unwrap(api.DELETE('/api/v1/children/{id}/temp-windows/{window}', { params: { path: { id: c.id, window: w.id } } }));
    },
  });

  if (children.length === 0) return null;
  const off = chosen.length === 0 || run.isPending;
  const all = chosen.length === children.length;
  return (
    <Card withBorder component="section" aria-label={t('quick.title')}>
      <Stack gap="sm">
        <Title order={5}>{t('quick.title')}</Title>
        {children.length > 1 && (
          <Stack gap={4}>
            <Group gap="xs" role="group" aria-label={t('quick.who')}>
              <Chip checked={all} onChange={() => setPicked(all ? [] : children.map((c) => c.id))}>{t('quick.all')}</Chip>
              {children.map((c) => (
                <Chip key={c.id} checked={picked.includes(c.id)} onChange={(on) => setPicked(on ? [...picked, c.id] : picked.filter((x) => x !== c.id))}>
                  <Group component="span" gap={6} wrap="nowrap" display="inline-flex"><KtColorDot color={c.color} />{c.name}</Group>
                </Chip>
              ))}
            </Group>
            {chosen.length === 0 && <Text size="sm" c="dimmed">{t('quick.pick')}</Text>}
          </Stack>
        )}
        <Stack gap={4}>
          <Text size="sm" fw={500}>{t('quick.extra')}</Text>
          <Group gap="xs">
            {EXTRA.map((m) => <Button key={m} variant="light" disabled={off} onClick={() => give(m)}>{t('live.give', { time: fmt.duration(m * 60) })}</Button>)}
          </Group>
          <Text size="xs" c="dimmed">{t('quick.extraHint')}</Text>
        </Stack>
        <Stack gap={4}>
          <Group gap={2} wrap="nowrap"><Text size="sm" fw={500} id="quick-for">{t('quick.change')}</Text><Info id="windowMode" /></Group>
          <SegmentedControl aria-labelledby="quick-for" value={lasts} onChange={setLasts} style={{ alignSelf: 'flex-start', maxWidth: '100%' }}
            data={[...LASTS.map((m) => ({ value: String(m), label: fmt.duration(m * 60) })), { value: TODAY, label: t('quick.today') }]} />
          <Group gap="xs" mt={4}>
            <Button variant="light" color="green" disabled={off} onClick={() => start('unlimited')}>{t('kid.mode.unlimited')}</Button>
            <Menu>
              <Menu.Target><Button variant="light" color="yellow" disabled={off} rightSection={<IconChevronDown size={16} />}>{t('kid.mode.time_limited')}</Button></Menu.Target>
              <Menu.Dropdown>
                <Menu.Label>{t('quick.limit')}</Menu.Label>
                {LIMITS.filter((m) => lasts === TODAY || m <= Number(lasts)).map((m) => <Menu.Item key={m} onClick={() => start('time_limited', m)}>{fmt.duration(m * 60)}</Menu.Item>)}
              </Menu.Dropdown>
            </Menu>
            <Button variant="light" color="red" disabled={off} onClick={() => start('no_access')}>{t('kid.mode.no_access')}</Button>
            {chosen.some((c) => c.tempUntil) && <Button variant="default" disabled={off} onClick={back}>{t('quick.back')}</Button>}
          </Group>
        </Stack>
        {can('devices.command') && (
          <Group gap="xs">
            <Button variant="light" leftSection={<IconMessage size={16} />} disabled={off} onClick={() => setDoing(() => MessageChildren)}>{t('dev.message')}</Button>
            <Button variant="light" leftSection={<IconVolume size={16} />} disabled={off} onClick={() => setDoing(() => VolumeOfChildren)}>{t('vol.title')}</Button>
          </Group>
        )}
        {Doing && <Doing rows={chosen} onClose={() => setDoing(null)} />}
      </Stack>
    </Card>
  );
}
