import { Loader, Modal, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconMessage, IconVolume } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import type { Together } from '../entities/define';
import type { Ent } from '../entities/rest';
import { tk } from '../i18n';
import { MessageForm, sendCommand } from './DeviceWindow';
import { limitOf, VolumeForm } from './Volume';

type Can = ReturnType<typeof useCan>;
type Devices = Schemas['DeviceLive'][];
interface Target { id: string; name: string }

/** The devices a child is using right now. */
export const usedBy = (child: string, devices: Devices) => devices.filter((d) => d.connection === 'online' && !d.now?.away && d.now?.childId === child);

/** The same for several children, and the children who use none that can be reached. */
export function inUseBy(children: Target[], devices: Devices, may: (device: string) => boolean) {
  const on = children.map((c) => ({ child: c, devices: usedBy(c.id, devices).filter((d) => may(d.id)) }));
  return {
    targets: on.flatMap((x) => x.devices.map((d) => ({ id: d.id, name: `${x.child.name} (${d.name})` }))),
    missed: on.filter((x) => !x.devices.length).map((x) => x.child.name),
  };
}

const live = { queryKey: ['live'], queryFn: () => unwrap(api.GET('/api/v1/live')) };
const names = (list: Target[]) => list.map((x) => x.name).join(', ');

/** Sends one command to each target and says for whom it worked, waits or failed. */
function useSendAll(kind: string, onDone: () => void) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: async ({ payload, to }: { payload: unknown; to: () => Promise<Target[]> }) => {
      const targets = await to();
      const results = await Promise.allSettled(targets.map((x) => sendCommand(x.id, kind, payload)));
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
      // With nobody left to send it to, what was entered stays.
      if (r.some((x) => 'queued' in x)) onDone();
    },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
}

/** Something to do on several devices, or for several children, at once. */
interface What {
  kind: string;
  title: string;
  missed: string;
  /** An iPhone can't do it. */
  notIos?: boolean;
  Form: (p: { sending: boolean; disabled: boolean; devices: Devices; onSend: (payload: unknown) => void }) => ReactNode;
}
const MESSAGE: What = { kind: 'message', title: tk('dev.message'), missed: tk('dev.messageMissed'), Form: ({ sending, disabled, onSend }) => <MessageForm sending={sending} disabled={disabled} onSend={onSend} /> };
const VOLUME: What = { kind: 'set_volume', title: tk('vol.title'), missed: tk('vol.missed'), notIos: true, Form: ({ devices, ...p }) => <VolumeForm {...p} limits={devices.map(limitOf)} /> };

interface DialogProps { rows: Target[]; onClose: () => void }

/** For several devices; one that is asleep does it when it connects. */
function ToDevices({ what, rows, onClose }: DialogProps & { what: What }) {
  const { t } = useTranslation();
  const can = useCan();
  const send = useSendAll(what.kind, onClose);
  const q = useQuery(live);
  const to = rows.filter((r) => can('devices.command', r.id) && !(what.notIos && (r as Ent).os === 'ios'));
  return (
    <Modal opened onClose={onClose} title={t(what.title)}>
      <Stack gap="xs">
        <Text size="sm">{t('dev.messageTo', { names: names(to) })}</Text>
        <what.Form sending={send.isPending} disabled={!to.length} devices={(q.data?.devices ?? []).filter((d) => to.some((x) => x.id === d.id))} onSend={(payload) => send.mutate({ payload, to: () => Promise.resolve(to) })} />
      </Stack>
    </Modal>
  );
}

/** For several children, on the device each of them is using. */
function ToChildren({ what, rows, onClose }: DialogProps & { what: What }) {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const send = useSendAll(what.kind, onClose);
  const q = useQuery({ ...live, staleTime: 0, refetchInterval: 60_000 });
  const able = (d?: Schemas['Live']) => (d?.devices ?? []).filter((x) => !(what.notIos && x.os === 'ios'));
  const find = (d?: Schemas['Live']) => inUseBy(rows, able(d), (id) => can('devices.command', id));
  const { targets, missed } = find(q.data);
  return (
    <Modal opened onClose={onClose} title={t(what.title)}>
      <Stack gap="xs">
        {q.isLoading ? <Loader size="sm" /> : q.error && !q.data ? <Text size="sm" c="red">{errorText(q.error)}</Text> : (
          <>
            {targets.length > 0 && <Text size="sm">{t('dev.messageTo', { names: names(targets) })}</Text>}
            {missed.length > 0 && <Text size="sm" c="orange">{t(what.missed, { names: missed.join(', ') })}</Text>}
          </>
        )}
        {/* Who is where is asked again when it goes out: writing takes a while. */}
        <what.Form sending={send.isPending} disabled={!targets.length} devices={able(q.data).filter((d) => targets.some((x) => x.id === d.id))} onSend={(payload) => send.mutate({ payload, to: async () => find(await qc.fetchQuery({ ...live, staleTime: 0 })).targets })} />
      </Stack>
    </Modal>
  );
}

export const MessageChildren = (p: DialogProps) => <ToChildren what={MESSAGE} {...p} />;
export const VolumeOfChildren = (p: DialogProps) => <ToChildren what={VOLUME} {...p} />;

const may = (can: Can) => can('devices.command');
const message = { label: MESSAGE.title, icon: <IconMessage size={16} />, may };
const volume = { label: VOLUME.title, icon: <IconVolume size={16} />, may };
export const forDevices: Together[] = [
  { ...message, mayRow: (can: Can, r: Ent) => can('devices.command', r.id), Dialog: (p) => <ToDevices what={MESSAGE} {...p} /> },
  { ...volume, mayRow: (can: Can, r: Ent) => r.os !== 'ios' && can('devices.command', r.id), Dialog: (p) => <ToDevices what={VOLUME} {...p} /> },
];
export const forChildren: Together[] = [{ ...message, Dialog: MessageChildren }, { ...volume, Dialog: VolumeOfChildren }];
