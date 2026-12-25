import { Loader, Modal, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconMessage } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import type { Together } from '../entities/define';
import type { Ent } from '../entities/rest';
import { tk } from '../i18n';
import { MessageForm, sendCommand, type Message } from './DeviceWindow';

type Can = ReturnType<typeof useCan>;
interface Target { id: string; name: string }

/** The devices a child is using right now. */
export const usedBy = (child: string, devices: Schemas['DeviceLive'][]) => devices.filter((d) => d.connection === 'online' && !d.now?.away && d.now?.childId === child);

/** The same for several children, and the children who use none that can get a message. */
export function inUseBy(children: Target[], devices: Schemas['DeviceLive'][], may: (device: string) => boolean) {
  const on = children.map((c) => ({ child: c, devices: usedBy(c.id, devices).filter((d) => may(d.id)) }));
  return {
    targets: on.flatMap((x) => x.devices.map((d) => ({ id: d.id, name: `${x.child.name} (${d.name})` }))),
    missed: on.filter((x) => !x.devices.length).map((x) => x.child.name),
  };
}

const live = { queryKey: ['live'], queryFn: () => unwrap(api.GET('/api/v1/live')) };
const names = (list: Target[]) => list.map((x) => x.name).join(', ');

/** Sends one message to each target and says for whom it worked, waits or failed. */
function useSendAll(onDone: () => void) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: async ({ message, to }: { message: Message; to: () => Promise<Target[]> }) => {
      const targets = await to();
      const results = await Promise.allSettled(targets.map((x) => sendCommand(x.id, 'message', message)));
      return targets.map((x, i) => {
        const r = results[i];
        return r.status === 'rejected' ? { ...x, error: errorText(r.reason) } : { ...x, queued: r.value.status === 'queued' };
      });
    },
    onSuccess: (r) => {
      const say = (list: Target[], what: string, color: string) => { if (list.length) notifications.show({ message: `${names(list)}: ${what}`, color }); };
      say(r.filter((x) => 'queued' in x && !x.queued), t('dev.sent'), 'green');
      say(r.filter((x) => 'queued' in x && x.queued), t('dev.queued'), 'green');
      for (const x of r) if ('error' in x) notifications.show({ message: `${x.name}: ${x.error}`, color: 'red', autoClose: 10_000 });
      // With nobody left to send it to, the text stays.
      if (r.some((x) => 'queued' in x)) onDone();
    },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
}

interface DialogProps { rows: Target[]; onClose: () => void }

/** A message to several devices; one that is asleep gets it when it connects. */
function ToDevices({ rows, onClose }: DialogProps) {
  const { t } = useTranslation();
  const can = useCan();
  const send = useSendAll(onClose);
  const to = rows.filter((r) => can('devices.command', r.id));
  return (
    <Modal opened onClose={onClose} title={t('dev.message')}>
      <Stack gap="xs">
        <Text size="sm">{t('dev.messageTo', { names: names(to) })}</Text>
        <MessageForm sending={send.isPending} disabled={!to.length} onSend={(message) => send.mutate({ message, to: () => Promise.resolve(to) })} />
      </Stack>
    </Modal>
  );
}

/** A message to several children, on the device each of them is using. */
export function ToChildren({ rows, onClose }: DialogProps) {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const send = useSendAll(onClose);
  const q = useQuery({ ...live, staleTime: 0, refetchInterval: 60_000 });
  const find = (d?: Schemas['Live']) => inUseBy(rows, d?.devices ?? [], (id) => can('devices.command', id));
  const { targets, missed } = find(q.data);
  return (
    <Modal opened onClose={onClose} title={t('dev.message')}>
      <Stack gap="xs">
        {q.isLoading ? <Loader size="sm" /> : q.error && !q.data ? <Text size="sm" c="red">{errorText(q.error)}</Text> : (
          <>
            {targets.length > 0 && <Text size="sm">{t('dev.messageTo', { names: names(targets) })}</Text>}
            {missed.length > 0 && <Text size="sm" c="orange">{t('dev.messageMissed', { names: missed.join(', ') })}</Text>}
          </>
        )}
        {/* Who is where is asked again when it goes out: writing takes a while. */}
        <MessageForm sending={send.isPending} disabled={!targets.length} onSend={(message) => send.mutate({ message, to: async () => find(await qc.fetchQuery({ ...live, staleTime: 0 })).targets })} />
      </Stack>
    </Modal>
  );
}

const may = (can: Can) => can('devices.command');
const look = { label: tk('dev.message'), icon: <IconMessage size={16} />, may };
export const messageDevices: Together = { ...look, mayRow: (can: Can, r: Ent) => can('devices.command', r.id), Dialog: ToDevices };
export const messageChildren: Together = { ...look, Dialog: ToChildren };
