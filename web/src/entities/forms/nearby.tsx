import { Badge, Button, Group, Loader, Modal, Select, Stack, Text } from '@mantine/core';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../../api/client';
import { errorText } from '../../api/errors';
import { useCan } from '../../api/hooks';
import { useEscape } from '../../lib/escape';
import { isWifi, type Kind } from '../../lib/triggers';
import { useOptions } from '../rest';

/** What a device answers to find_nearby. */
interface Nearby {
  bluetooth?: { name?: string; address?: string; paired?: boolean; connected?: boolean }[] | null;
  wifi?: { name?: string; address?: string } | null;
  /** The networks in range, one entry for each router; older apps leave it out. */
  networks?: { name?: string; address?: string }[] | null;
  error?: string;
}

/** The networks in range by name. A home often has several routers with one name, so none is picked. */
function inRange(n?: Nearby) {
  const names = new Set([n?.wifi?.name, ...(n?.networks ?? []).map((x) => x.name)].filter((x): x is string => !!x));
  return [...names].map((name) => ({ name, address: '', connected: name === n?.wifi?.name }));
}

const ended = (s?: string) => s === 'done' || s === 'failed' || s === 'cancelled';

/** Lets a device look around, and offers what it found for a trigger. */
export function NearbyPicker({ kind, onClose, onPick }: { kind: Kind; onClose: () => void; onPick: (name: string, address: string) => void }) {
  const { t } = useTranslation();
  const can = useCan();
  useEscape(true, onClose);
  const devices = useOptions('/devices', (e) => (e.os === 'android' || e.os === 'windows') && !e.parentId && can('devices.command', e.id));
  const [device, setDevice] = useState<string | null>(null);
  const id = device ?? devices[0]?.value;
  const look = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: id! } }, body: { kind: 'find_nearby' } })) });
  const command = look.data?.id;
  const answer = useQuery({
    queryKey: ['device-command', id, command],
    enabled: !!command && !!id,
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands/{command}', { params: { path: { id: id!, command: command! } } })),
    refetchInterval: (q) => (ended(q.state.data?.status) ? false : 1500),
  }).data;
  const done = command && ended(answer?.status);
  const result = (done ? answer?.result : undefined) as Nearby | undefined;
  const wifi = isWifi(kind);
  const seen = kind === 'wifi_seen';
  const found = seen ? inRange(result) : wifi ? (result?.wifi?.name ? [result.wifi] : []) : [...(result?.bluetooth ?? [])].sort((a, b) => Number(b.connected ?? 0) - Number(a.connected ?? 0) || Number(!a.name) - Number(!b.name) || (a.name ?? '').localeCompare(b.name ?? ''));
  return (
    <Modal opened onClose={onClose} zIndex={600} closeOnEscape={false} title={seen ? t('trg.findNetworks') : t(wifi ? 'trg.findWifi' : 'trg.findBluetooth')}>
      <Stack>
        <Text size="sm" c="dimmed">{seen ? t('trg.findNetworksHint') : t(wifi ? 'trg.findWifiHint' : 'trg.findBluetoothHint')}</Text>
        <Group align="flex-end" className="kt-row">
          <Select label={t('rep.device')} data={devices} value={id ?? null} allowDeselect={false} onChange={(v) => { setDevice(v); look.reset(); }} />
          <Button disabled={!id} loading={look.isPending || (!!command && !done)} onClick={() => look.mutate()}>{t('trg.look')}</Button>
        </Group>
        {look.isError && <Text size="sm" c="red">{errorText(look.error)}</Text>}
        {command && !done && <Group gap="xs"><Loader size="xs" /><Text size="sm">{t(look.data?.status === 'queued' ? 'dev.queued' : 'trg.looking')}</Text></Group>}
        {done && answer?.status !== 'done' && <Text size="sm" c="red">{t('trg.findFailed')} {result?.error}</Text>}
        {done && answer?.status === 'done' && !found.length && <Text size="sm">{seen ? t('trg.noNetworks') : t(wifi ? 'trg.noWifi' : 'trg.noBluetooth')}</Text>}
        {found.map((x) => (
          <Button key={x.address || x.name} variant="default" h="auto" py="xs" justify="flex-start" onClick={() => onPick(x.name ?? '', x.address ?? '')}>
            <Stack gap={2} align="flex-start">
              <Group gap="xs"><Text size="sm" fw={500}>{x.name || t('trg.noName')}</Text>{'connected' in x && x.connected ? <Badge size="xs" variant="light">{t('trg.connected')}</Badge> : null}</Group>
              {x.address && <Text size="xs" c="dimmed">{x.address}</Text>}
            </Stack>
          </Button>
        ))}
      </Stack>
    </Modal>
  );
}
