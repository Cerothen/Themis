import { Alert, Button, Card, Checkbox, Group, Modal, PasswordInput, Select, SimpleGrid, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';

type Target = Schemas['NotifyTarget'];
type Body = Schemas['NotifyTargetBody'];
type Catalogue = Schemas['NotifyCatalogue'];

const blank: Body = { name: '', service: 'smtp', config: {}, events: [], enabled: true, minUrgency: 'low' };
const saved = (t: (k: string) => string) => notifications.show({ message: t('common.saved'), color: 'green' });

function bytes(key: string) {
  const b = atob(key.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((key.length + 3) % 4));
  return Uint8Array.from(b, (c) => c.charCodeAt(0));
}

/** Web Push for the browser in front of the person. */
function ThisBrowser() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const supported = 'serviceWorker' in navigator && 'PushManager' in window;
  const sub = useQuery({
    queryKey: ['push-subscription'],
    enabled: supported,
    queryFn: async () => (await (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription()) ?? null,
  });
  const toggle = useMutation({
    mutationFn: async (on: boolean) => {
      const reg = await navigator.serviceWorker.ready;
      if (on) {
        const key = await unwrap(api.GET('/api/v1/notify/push'));
        const s = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(key.publicKey) });
        const j = s.toJSON();
        await unwrap(api.POST('/api/v1/notify/push/subscription', { body: { endpoint: s.endpoint, keys: { p256dh: j.keys?.p256dh ?? '', auth: j.keys?.auth ?? '' } } }));
      } else {
        const s = await reg.pushManager.getSubscription();
        if (!s) return;
        await unwrap(api.DELETE('/api/v1/notify/push/subscription', { params: { query: { endpoint: s.endpoint } } }));
        await s.unsubscribe();
      }
    },
    onSettled: () => void qc.invalidateQueries({ queryKey: ['push-subscription'] }),
    onError: () => notifications.show({ message: t('n.pushFailed'), color: 'red' }),
  });
  return (
    <KtFieldset legend={t('n.thisBrowser')}>
      {supported ? (
        <Switch label={t('n.pushHere')} checked={!!sub.data} disabled={toggle.isPending} onChange={(e) => toggle.mutate(e.currentTarget.checked)} />
      ) : (
        <Text size="sm" c="dimmed">{t('n.pushUnsupported')}</Text>
      )}
    </KtFieldset>
  );
}

function Editor({ target, cat, onClose }: { target: Target | null; cat: Catalogue; onClose: () => void }) {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const [b, setB] = useState<Body>(() => (target ? { ...target, config: { ...target.config } } : blank));
  const set = <K extends keyof Body>(k: K, v: Body[K]) => setB((x) => ({ ...x, [k]: v }));
  const service = cat.services?.find((s) => s.id === b.service);
  const save = useMutation({
    mutationFn: () => {
      // Response-only fields are not accepted back.
      const body: Body = { name: b.name, service: b.service, config: b.config, events: b.events, enabled: b.enabled, minUrgency: b.minUrgency, quietStart: b.quietStart ?? '', quietEnd: b.quietEnd ?? '', global: b.global };
      return target ? unwrap(api.PUT('/api/v1/notify/targets/{id}', { params: { path: { id: target.id } }, body })) : unwrap(api.POST('/api/v1/notify/targets', { body }));
    },
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['notify-targets'] }); saved(t); onClose(); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const events = b.events ?? [];
  return (
    <Modal opened onClose={onClose} title={target ? target.name : t('n.add')} size="lg">
      <Stack>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t('f.name')} value={b.name} onChange={(e) => set('name', e.currentTarget.value)} required />
          <Select label={t('n.service')} searchable allowDeselect={false} data={(cat.services ?? []).map((s) => ({ value: s.id, label: s.name }))} value={b.service} onChange={(v) => v && setB((x) => ({ ...x, service: v, config: {} }))} />
        </SimpleGrid>
        <KtFieldset legend={t('n.settings')}>
          {(service?.fields ?? []).map((f) => {
            const kept = !!target && target.service === b.service && !!target.secretsSet?.includes(f.id);
            const props = {
              key: f.id,
              label: f.name,
              description: kept ? t('n.secretKept') : f.kind === 'list' ? t('n.listHint') : undefined,
              required: !f.optional && !kept,
              value: b.config[f.id] ?? '',
              onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
                const v = e.currentTarget.value;
                setB((x) => { const config = { ...x.config, [f.id]: v }; if (!v) delete config[f.id]; return { ...x, config }; });
              },
            };
            if (f.id === 'headers') return <Textarea {...props} autosize minRows={2} />;
            return f.secret ? <PasswordInput {...props} autoComplete="off" /> : <TextInput {...props} />;
          })}
        </KtFieldset>
        <KtFieldset legend={t('n.events')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            {(cat.events ?? []).map((ev) => (
              <Checkbox key={ev.id} label={t(`n.event.${ev.id.replace('.', '_')}`)} checked={events.includes(ev.id)}
                onChange={(e) => set('events', e.currentTarget.checked ? [...events, ev.id] : events.filter((x) => x !== ev.id))} />
            ))}
          </SimpleGrid>
        </KtFieldset>
        <KtFieldset legend={t('n.quietHours')}>
          <Text size="xs" c="dimmed">{t('n.quietHint')}</Text>
          <SimpleGrid cols={{ base: 1, sm: 3 }}>
            <TextInput type="time" label={t('n.from')} value={b.quietStart ?? ''} onChange={(e) => set('quietStart', e.currentTarget.value)} />
            <TextInput type="time" label={t('n.to')} value={b.quietEnd ?? ''} onChange={(e) => set('quietEnd', e.currentTarget.value)} />
            <Select label={t('n.minUrgency')} allowDeselect={false} data={[{ value: 'low', label: t('n.low') }, { value: 'normal', label: t('n.normal') }, { value: 'high', label: t('n.high') }]} value={b.minUrgency} onChange={(v) => v && set('minUrgency', v as Body['minUrgency'])} />
          </SimpleGrid>
        </KtFieldset>
        <Switch label={t('n.enabled')} checked={b.enabled} onChange={(e) => set('enabled', e.currentTarget.checked)} />
        {can('notify.global') && <Switch label={t('n.household')} description={t('n.householdHint')} disabled={!!target} checked={!!b.global} onChange={(e) => set('global', e.currentTarget.checked)} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={save.isPending} disabled={!b.name.trim()} onClick={() => save.mutate()}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </Modal>
  );
}

/** Notification targets and Web Push, used in Settings and in the personal settings window. */
export function NotificationSettings() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const cat = useQuery({ queryKey: ['notify-services'], queryFn: () => unwrap(api.GET('/api/v1/notify/services')), staleTime: Infinity });
  const q = useQuery({ queryKey: ['notify-targets'], queryFn: () => unwrap(api.GET('/api/v1/notify/targets')) });
  const [edit, setEdit] = useState<Target | 'new' | null>(null);
  const reload = () => void qc.invalidateQueries({ queryKey: ['notify-targets'] });
  const test = useMutation({
    mutationFn: (id: string) => unwrap(api.POST('/api/v1/notify/targets/{id}/test', { params: { path: { id } } })),
    onSuccess: () => notifications.show({ message: t('n.testSent'), color: 'green' }),
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
    onSettled: reload,
  });
  const remove = useMutation({ mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/notify/targets/{id}', { params: { path: { id } } })), onSuccess: reload });
  const serviceName = (id: string) => cat.data?.services?.find((s) => s.id === id)?.name ?? id;
  return (
    <Stack>
      <ThisBrowser />
      <Card withBorder>
        <Stack>
          <Group justify="space-between">
            <Text size="sm" c="dimmed">{t('n.hint')}</Text>
            <Button onClick={() => setEdit('new')} disabled={!cat.data}>{t('n.add')}</Button>
          </Group>
          {q.data?.some((x) => x.lastError) && <Alert color="red">{t('n.someFailing')}</Alert>}
          <KtDataTable
            rows={q.data ?? []}
            id={(r) => r.id}
            loading={q.isLoading}
            onOpen={(r) => setEdit(r)}
            columns={[
              { key: 'name', title: t('f.name'), card: 'title', value: (r) => r.name },
              { key: 'service', title: t('n.service'), card: 'badge', value: (r) => serviceName(r.service) },
              { key: 'state', title: t('n.state'), card: 'kv', value: (r) => (!r.enabled ? t('n.off') : r.lastError || (r.lastOkAt ? fmt.relative(r.lastOkAt) : '')) },
            ]}
            actions={[
              { label: t('n.test'), onClick: (r) => test.mutate(r.id) },
              { label: t('common.delete'), color: 'red', onClick: async (r) => { if (await confirm({ title: t('n.deleteTitle'), body: r.name, confirmLabel: t('common.delete'), danger: true })) remove.mutate(r.id); } },
            ]}
          />
        </Stack>
      </Card>
      {edit && cat.data && <Editor target={edit === 'new' ? null : edit} cat={cat.data} onClose={() => setEdit(null)} />}
    </Stack>
  );
}
