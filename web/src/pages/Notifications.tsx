import { Alert, Button, Card, Checkbox, Group, Modal, Select, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan, useMe } from '../api/hooks';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { info, HelpTitle, HelpTopic } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { KtPasswordInput, KtTextarea, KtTextInput } from '../kit/KtInput';
import { serviceRule, type Rule } from '../lib/validate';
import { KtFieldset } from '../kit/KtFieldset';
import { LANGUAGES } from '../i18n';
import { useFormat } from '../lib/format';
import { currentEndpoint, pushSupported, subscribe, unsubscribe } from '../lib/push';
import { useRegistryText } from '../lib/registryText';

type Target = Schemas['NotifyTarget'];
type Body = Schemas['NotifyTargetBody'];
type Catalogue = Schemas['NotifyCatalogue'];

const blank: Body = { name: '', service: 'smtp', config: {}, events: [], enabled: true, minUrgency: 'low' };
const saved = (t: (k: string) => string) => notifications.show({ message: t('common.saved'), color: 'green' });

/** An error stored on a target: the server's own codes are translated, a service's words stay as they are. */
export function targetError(t: (k: string) => string, e?: string) {
  if (e === 'browser_gone') return t('n.browserGone');
  if (e === 'browser_endpoint') return t('n.browserBad');
  return e ?? '';
}

/** Picks the browser in front of the person as the place to send to. */
function BrowserFields({ config, onChange }: { config: Body['config']; onChange: (c: Body['config']) => void }) {
  const { t } = useTranslation();
  const here = useQuery({ queryKey: ['push-endpoint'], queryFn: currentEndpoint });
  const use = useMutation({
    mutationFn: subscribe,
    onSuccess: (c) => onChange(c),
    onError: () => notifications.show({ message: t('n.pushFailed'), color: 'red' }),
    onSettled: () => void here.refetch(),
  });
  const isHere = !!config.endpoint && config.endpoint === here.data;
  return (
    <Stack gap="xs">
      {config.endpoint && <Text size="sm">{config.browser}{isHere && ` (${t('n.thisBrowser')})`}</Text>}
      {!pushSupported() ? <Text size="sm" c="dimmed">{t('n.pushUnsupported')}</Text>
        : !isHere && <Group><Button variant="light" loading={use.isPending} onClick={() => use.mutate()}>{t('n.useThisBrowser')}</Button></Group>}
    </Stack>
  );
}

function Editor({ target, start, cat, onClose }: { target: Target | null; start: Body; cat: Catalogue; onClose: () => void }) {
  const { t } = useTranslation();
  const word = useRegistryText();
  const can = useCan();
  const qc = useQueryClient();
  const [b, setB] = useState<Body>(() => (target ? { ...target, config: { ...target.config } } : start));
  const set = <K extends keyof Body>(k: K, v: Body[K]) => setB((x) => ({ ...x, [k]: v }));
  const service = cat.services?.find((s) => s.id === b.service);
  const save = useMutation({
    mutationFn: () => {
      // Response-only fields are not accepted back.
      const body: Body = { name: b.name, service: b.service, config: b.config, events: b.events, enabled: b.enabled, minUrgency: b.minUrgency, quietStart: b.quietStart ?? '', quietEnd: b.quietEnd ?? '', language: b.language ?? '', global: b.global };
      return target ? unwrap(api.PUT('/api/v1/notify/targets/{id}', { params: { path: { id: target.id } }, body })) : unwrap(api.POST('/api/v1/notify/targets', { body }));
    },
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['notify-targets'] }); saved(t); onClose(); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  /** What a field needs; a secret already saved may stay empty. */
  const rule = (f: { id: string; optional?: boolean }): Rule => {
    const r = serviceRule(b.service, f.id);
    const kept = !!target && target.service === b.service && !!target.secretsSet?.includes(f.id);
    return (v) => (v.trim() ? r(v) : f.optional || kept ? '' : 'required');
  };
  const wrong = b.service !== 'browser' && (service?.fields ?? []).some((f) => rule(f)(b.config[f.id] ?? ''));
  const events = b.events ?? [];
  return (
    <Modal opened onClose={onClose} title={<HelpTitle to={WINDOW_HELP.notifyTarget}>{target ? target.name : t('n.add')}</HelpTitle>} size="lg">
      <HelpTopic value="notification-services.md"><Stack>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t('f.name')} value={b.name} onChange={(e) => set('name', e.currentTarget.value)} required />
          <Select {...info('service', t('n.service'))} searchable allowDeselect={false} data={(cat.services ?? []).map((s) => ({ value: s.id, label: word(s.name) }))} value={b.service} onChange={(v) => v && setB((x) => ({ ...x, service: v, config: {} }))} />
        </SimpleGrid>
        <KtFieldset legend={t('n.settings')}>
          {b.service === 'browser' ? <BrowserFields config={b.config} onChange={(config) => setB((x) => ({ ...x, config, name: x.name || config.browser }))} /> : (service?.fields ?? []).map((f) => {
            const kept = !!target && target.service === b.service && !!target.secretsSet?.includes(f.id);
            const props = {
              key: `${b.service}.${f.id}`,
              rule: rule(f),
              label: word(f.name),
              description: kept ? t('n.secretKept') : f.kind === 'list' ? t('n.listHint') : undefined,
              required: !f.optional && !kept,
              value: b.config[f.id] ?? '',
              onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
                const v = e.currentTarget.value;
                setB((x) => { const config = { ...x.config, [f.id]: v }; if (!v) delete config[f.id]; return { ...x, config }; });
              },
            };
            if (f.id === 'headers') return <KtTextarea {...props} autosize minRows={2} />;
            return f.secret ? <KtPasswordInput {...props} autoComplete="off" /> : <KtTextInput {...props} />;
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
            <Select {...info('minUrgency', t('n.minUrgency'))} allowDeselect={false} data={[{ value: 'low', label: t('n.low') }, { value: 'normal', label: t('n.normal') }, { value: 'high', label: t('n.high') }]} value={b.minUrgency} onChange={(v) => v && set('minUrgency', v as Body['minUrgency'])} />
          </SimpleGrid>
        </KtFieldset>
        <Select label={t('personal.language')} allowDeselect={false} data={[{ value: '', label: t(b.global ? 'n.languageDefault' : 'n.languageMine') }, ...LANGUAGES.map((l) => ({ value: l.id, label: l.name }))]} value={b.language ?? ''} onChange={(v) => set('language', (v ?? '') as Body['language'])} />
        <Switch label={t('n.enabled')} checked={b.enabled} onChange={(e) => set('enabled', e.currentTarget.checked)} />
        {can('notify.global') && <Switch label={t('n.household')} description={t('n.householdHint')} disabled={!!target} checked={!!b.global} onChange={(e) => set('global', e.currentTarget.checked)} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button loading={save.isPending} disabled={!b.name.trim() || wrong || (b.service === 'browser' && !b.config.endpoint)} onClick={() => save.mutate()}>{t('common.save')}</Button>
        </Group>
      </Stack></HelpTopic>
    </Modal>
  );
}

/** Notification targets, browsers included, used in Settings and in the personal settings window. */
export function NotificationSettings() {
  const { t, i18n } = useTranslation();
  const me = useMe();
  const fmt = useFormat();
  const confirm = useConfirm();
  const word = useRegistryText();
  const qc = useQueryClient();
  const cat = useQuery({ queryKey: ['notify-services'], queryFn: () => unwrap(api.GET('/api/v1/notify/services')), staleTime: Infinity });
  const q = useQuery({ queryKey: ['notify-targets'], queryFn: () => unwrap(api.GET('/api/v1/notify/targets')) });
  const here = useQuery({ queryKey: ['push-endpoint'], queryFn: currentEndpoint });
  const [edit, setEdit] = useState<Target | Body | null>(null);
  // Without a saved language the web app follows the browser, which the server can't know.
  const fresh: Body = { ...blank, language: me.data?.language ? '' : (i18n.language as Body['language']) };
  const thisBrowser = q.data?.find((x) => x.service === 'browser' && x.config.endpoint === here.data);
  const addBrowser = useMutation({
    mutationFn: subscribe,
    onSuccess: (config) => setEdit({ ...fresh, name: config.browser, service: 'browser', config, events: (cat.data?.events ?? []).map((e) => e.id) }),
    onError: () => notifications.show({ message: t('n.pushFailed'), color: 'red' }),
    onSettled: () => void here.refetch(),
  });
  const reload = () => void qc.invalidateQueries({ queryKey: ['notify-targets'] });
  const test = useMutation({
    mutationFn: (id: string) => unwrap(api.POST('/api/v1/notify/targets/{id}/test', { params: { path: { id } } })),
    onSuccess: () => notifications.show({ message: t('n.testSent'), color: 'green' }),
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
    onSettled: reload,
  });
  const remove = useMutation({
    mutationFn: async (x: Target) => {
      await unwrap(api.DELETE('/api/v1/notify/targets/{id}', { params: { path: { id: x.id } } }));
      if (x.service === 'browser') await unsubscribe(x.config.endpoint ?? '');
    },
    onSuccess: reload,
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
    onSettled: () => void here.refetch(),
  });
  const serviceName = (id: string) => word(cat.data?.services?.find((s) => s.id === id)?.name ?? id);
  return (
    <Stack>
      <Card withBorder>
        <Stack>
          <Group justify="space-between">
            <Text size="sm" c="dimmed">{t('n.hint')}</Text>
            <Group>
              {pushSupported() && !here.isLoading && !thisBrowser && <Button variant="light" loading={addBrowser.isPending} onClick={() => addBrowser.mutate()} disabled={!cat.data}>{t('n.pushHere')}</Button>}
              <Button onClick={() => setEdit(fresh)} disabled={!cat.data}>{t('n.add')}</Button>
            </Group>
          </Group>
          {q.data?.some((x) => x.lastError) && <Alert color="red">{t('n.someFailing')}</Alert>}
          <KtDataTable
            rows={q.data ?? []}
            id={(r) => r.id}
            loading={q.isLoading}
            onOpen={(r) => setEdit(r)}
            columns={[
              { key: 'name', title: t('f.name'), card: 'title', value: (r) => r.name },
              { key: 'service', title: t('n.service'), card: 'badge', value: (r) => (r === thisBrowser ? t('n.thisBrowser') : serviceName(r.service)) },
              { key: 'state', title: t('n.state'), card: 'kv', value: (r) => (!r.enabled ? t('n.off') : targetError(t, r.lastError) || (r.lastOkAt ? fmt.relative(r.lastOkAt) : '')) },
            ]}
            actions={[
              { label: t('n.test'), onClick: (r) => test.mutate(r.id) },
              { label: t('common.delete'), color: 'red', onClick: async (r) => { if (await confirm({ title: t('n.deleteTitle'), body: r.name, confirmLabel: t('common.delete'), danger: true })) remove.mutate(r); } },
            ]}
          />
        </Stack>
      </Card>
      {edit && cat.data && <Editor target={'id' in edit ? edit : null} start={edit} cat={cat.data} onClose={() => setEdit(null)} />}
    </Stack>
  );
}
