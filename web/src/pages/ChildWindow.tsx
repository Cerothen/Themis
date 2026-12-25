import { Alert, Avatar, Badge, Button, CloseButton, FileButton, Group, NumberInput, PasswordInput, Select, SimpleGrid, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import shared from '../../../shared/symbols.json';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
const saved = (message: string) => notifications.show({ message, color: 'green' });
const EMOJI = new Map(shared.symbols.map((s) => [s.id, s.emoji]));

/** The picture children see: an uploaded photo, or a symbol. */
export function ChildAvatar({ id, symbol, picture, ro, onSymbol, onPicture }: { id: string | null; symbol: string; picture: boolean; ro: boolean; onSymbol: (s: string) => void; onPicture: (on: boolean) => void }) {
  const { t } = useTranslation();
  const [version, setVersion] = useState(0);
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.PUT('/api/v1/children/{id}/avatar', { params: { path: { id: id! } }, body: f as unknown as string, bodySerializer: (b) => b as unknown as File, headers: { 'Content-Type': 'application/octet-stream' } })),
    onSuccess: () => { setVersion(version + 1); onPicture(true); },
    onError: failed,
  });
  const remove = useMutation({ mutationFn: () => unwrap(api.DELETE('/api/v1/children/{id}/avatar', { params: { path: { id: id! } } })), onSuccess: () => onPicture(false), onError: failed });
  return (
    <Group align="flex-end">
      <Avatar size="lg" src={picture && id ? `/api/v1/children/${id}/avatar?v=${version}` : undefined}>{EMOJI.get(symbol) ?? '🙂'}</Avatar>
      <Select label={t('f.avatarSymbol')} data={shared.symbols.map((s) => ({ value: s.id, label: s.emoji }))} value={symbol || null} clearable disabled={ro} onChange={(v) => onSymbol(v ?? '')} w={120} />
      {id && !ro && (
        <>
          <FileButton accept="image/png,image/jpeg,image/gif,image/webp" onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} variant="light" loading={upload.isPending}>{t('kid.picture')}</Button>}</FileButton>
          {picture && <Button variant="subtle" color="red" onClick={() => remove.mutate()}>{t('kid.removePicture')}</Button>}
        </>
      )}
    </Group>
  );
}

const KINDS = ['none', 'pin', 'password', 'symbol', 'pattern'] as const;
type Kind = (typeof KINDS)[number];

/** How a child signs in on devices that ask who is using them. The secret is only ever stored hashed. */
export function ChildSignIn({ id }: { id: string }) {
  const { t } = useTranslation();
  const [kind, setKind] = useState<Kind>('pin');
  const [secret, setSecret] = useState('');
  const save = useMutation({
    mutationFn: () => unwrap(api.PUT('/api/v1/children/{id}/credential', { params: { path: { id } }, body: { kind, secret: kind === 'none' ? undefined : secret } })),
    onSuccess: () => { setSecret(''); saved(t('common.saved')); },
    onError: failed,
  });
  const dots = secret ? secret.split('-') : [];
  const ok = kind === 'none' || (kind === 'pin' ? /^\d{4,12}$/.test(secret) : kind === 'pattern' ? dots.length >= 4 : !!secret);
  return (
    <KtFieldset legend={t('kid.signIn')}>
      <Stack gap="xs">
        <Text size="xs" c="dimmed">{t('kid.signInHint')}</Text>
        <Select {...info('signInWith', t('kid.signInWith'))} data={KINDS.map((k) => ({ value: k, label: t(`kid.kind.${k}`) }))} value={kind} allowDeselect={false} onChange={(v) => { setKind((v as Kind) ?? 'pin'); setSecret(''); }} maw={260} />
        {(kind === 'pin' || kind === 'password') && <PasswordInput label={t(`kid.kind.${kind}`)} description={kind === 'pin' ? t('kid.pinRule') : undefined} inputMode={kind === 'pin' ? 'numeric' : undefined} autoComplete="new-password" value={secret} onChange={(e) => setSecret(e.currentTarget.value)} maw={260} />}
        {kind === 'symbol' && <Group gap={4}>{shared.symbols.map((s) => <Button key={s.id} size="compact-lg" aria-label={s.id} aria-pressed={secret === s.id} variant={secret === s.id ? 'filled' : 'subtle'} onClick={() => setSecret(s.id)}>{s.emoji}</Button>)}</Group>}
        {kind === 'pattern' && (
          <Group align="flex-end">
            <SimpleGrid cols={3} spacing={6} w={150}>
              {['1', '2', '3', '4', '5', '6', '7', '8', '9'].map((d) => <Button key={d} px={0} aria-label={d} variant={dots.includes(d) ? 'filled' : 'default'} onClick={() => !dots.includes(d) && setSecret([...dots, d].join('-'))}>{dots.includes(d) ? dots.indexOf(d) + 1 : '•'}</Button>)}
            </SimpleGrid>
            <Stack gap={4}><Text size="xs" c="dimmed">{t('kid.patternRule')}</Text><Button size="compact-sm" variant="default" onClick={() => setSecret('')}>{t('common.clear')}</Button></Stack>
          </Group>
        )}
        <Group><Button disabled={!ok} loading={save.isPending} onClick={() => save.mutate()}>{t('kid.setSignIn')}</Button></Group>
      </Stack>
    </KtFieldset>
  );
}

const MODES = ['unlimited', 'time_limited', 'no_access'] as const;

/** A window that beats the child's schedules for a while, starting now. */
export function ChildTempWindows({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const qc = useQueryClient();
  const [mode, setMode] = useState<Schemas['TempWindow']['mode']>('unlimited');
  const [minutes, setMinutes] = useState(60);
  const [limit, setLimit] = useState(30);
  const [earn, setEarn] = useState(false);
  const [bank, setBank] = useState(false);
  const q = useQuery({ queryKey: ['temp-windows', id], queryFn: () => unwrap(api.GET('/api/v1/children/{id}/temp-windows', { params: { path: { id } } })) });
  const reload = () => void qc.invalidateQueries({ queryKey: ['temp-windows', id] });
  const add = useMutation({
    mutationFn: () => {
      const now = Date.now();
      return unwrap(api.POST('/api/v1/children/{id}/temp-windows', { params: { path: { id } }, body: { mode, limitMinutes: mode === 'time_limited' ? limit : 0, earningAllowed: mode !== 'unlimited' && earn, allowBank: mode === 'time_limited' && bank, startsAt: new Date(now).toISOString(), endsAt: new Date(now + minutes * 60_000).toISOString() } as Schemas['TempWindow'] }));
    },
    onSuccess: reload,
    onError: failed,
  });
  const end = useMutation({ mutationFn: (window: string) => unwrap(api.DELETE('/api/v1/children/{id}/temp-windows/{window}', { params: { path: { id, window } } })), onSuccess: reload, onError: failed });
  if (!can('children.time', id)) return null;
  return (
    <KtFieldset legend={t('kid.temp')}>
      <Stack gap="xs">
        <Text size="xs" c="dimmed">{t('kid.tempHint')}</Text>
        {(q.data ?? []).map((w) => (
          <Group key={w.id} gap="xs">
            <Badge variant="light">{t(`kid.mode.${w.mode}`)}</Badge>
            <Text size="sm">{t('kid.until', { when: fmt.dateTime(w.endsAt) })}</Text>
            <CloseButton size="sm" aria-label={t('kid.endNow')} onClick={() => end.mutate(w.id)} />
          </Group>
        ))}
        <Group align="flex-start" className="kt-row">
          <Select {...info('windowMode', t('kid.modeLabel'))} data={MODES.map((m) => ({ value: m, label: t(`kid.mode.${m}`) }))} value={mode} allowDeselect={false} onChange={(v) => v && setMode(v as typeof mode)} />
          <NumberInput {...info('tempLasts', t('kid.lasts'))} min={5} max={1440} step={15} value={minutes} onChange={(v) => setMinutes(Number(v) || 60)} w={130} />
          {mode === 'time_limited' && <NumberInput label={t('f.limitMinutes')} min={1} max={1440} step={15} value={limit} onChange={(v) => setLimit(Number(v) || 30)} w={130} />}
          <Button loading={add.isPending} onClick={() => add.mutate()}>{t('kid.start')}</Button>
        </Group>
        {mode !== 'unlimited' && <Switch {...info('canEarn', t('f.canEarn'))} checked={earn} onChange={(e) => setEarn(e.currentTarget.checked)} />}
        {mode === 'time_limited' && <Switch {...info('allowBank', t('f.allowBank'))} checked={bank} onChange={(e) => setBank(e.currentTarget.checked)} />}
        {mode === 'time_limited' && earn && !bank && <Alert color="yellow" variant="light">{t('f.bankWarning')}</Alert>}
      </Stack>
    </KtFieldset>
  );
}

const STEP = 15;

/** Gives or takes screen time today, or in the bank. */
export function ChildTime({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const qc = useQueryClient();
  const [minutes, setMinutes] = useState(STEP);
  const q = useQuery({ queryKey: ['child-time', id], queryFn: () => unwrap(api.GET('/api/v1/children/{id}/time', { params: { path: { id } } })) });
  const change = useMutation({
    mutationFn: (v: { seconds: number; target: 'now' | 'bank' }) => unwrap(api.POST('/api/v1/children/{id}/time', { params: { path: { id } }, body: v })),
    onSuccess: () => { for (const key of ['child-time', 'temp-windows']) void qc.invalidateQueries({ queryKey: [key, id] }); },
    onError: failed,
  });
  if (!can('children.time', id)) return null;
  return (
    <KtFieldset legend={t('kid.time')}>
      <Stack gap="xs">
        <Group gap="lg">
          <Text size="sm">{t('kid.usedToday', { time: fmt.duration(q.data?.todaySeconds ?? 0) })}</Text>
          <Text size="sm">{t('kid.bank', { time: fmt.duration(q.data?.bankSeconds ?? 0) })}</Text>
        </Group>
        <Group align="flex-start" className="kt-row">
          <NumberInput {...info('giveMinutes', t('req.minutes'))} min={1} max={600} step={STEP} value={minutes} onChange={(v) => setMinutes(Number(v) || STEP)} w={110} />
          {(['now', 'bank'] as const).map((target) => (
            <Button.Group key={target}>
              <Button variant="default" onClick={() => change.mutate({ seconds: -minutes * 60, target })}>{t(`kid.take.${target}`)}</Button>
              <Button variant="light" onClick={() => change.mutate({ seconds: minutes * 60, target })}>{t(`kid.give.${target}`)}</Button>
            </Button.Group>
          ))}
        </Group>
      </Stack>
    </KtFieldset>
  );
}
