import { Button, Card, Group, Modal, NumberInput, Select, Stack, Switch } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { useOptions } from '../entities/rest';
import { HelpTitle, info } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { AppName } from '../kit/AppName';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { linkParam } from '../lib/link';
import { useFormat } from '../lib/format';

type Time = Schemas['TimeRequest'];
type App = Schemas['AppRequest'];
type Chore = Schemas['ChoreRequest'];

/** Children > Requests: more time, new apps and ticked chores waiting for an answer. */
export function Requests() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const qc = useQueryClient();
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['requests', all], queryFn: () => unwrap(api.GET('/api/v1/requests', { params: { query: { all } } })), refetchInterval: 15_000 });
  const done = () => { void qc.invalidateQueries({ queryKey: ['requests'] }); setTime(null); setApp(null); };
  const failed = (e: unknown) => { notifications.show({ message: errorText(e), color: 'red' }); done(); };
  const [time, setTime] = useState<Time | null>(null);
  const [minutes, setMinutes] = useState(15);
  const [app, setApp] = useState<App | null>(null);
  const [group, setGroup] = useState<string | null>(null);
  const groups = useOptions('/software-groups', (g) => (g as { os?: string }).os === app?.os);
  const decideTime = useMutation({ mutationFn: (v: { id: string; approve: boolean; minutes?: number }) => unwrap(api.POST('/api/v1/requests/time/{id}', { params: { path: { id: v.id } }, body: { approve: v.approve, minutes: v.minutes } })), onSuccess: done, onError: failed });
  const decideApp = useMutation({ mutationFn: (v: { id: string; approve: boolean; softwareGroupId?: string }) => unwrap(api.POST('/api/v1/requests/apps/{id}', { params: { path: { id: v.id } }, body: { approve: v.approve, softwareGroupId: v.softwareGroupId } })), onSuccess: done, onError: failed });
  const decideChore = useMutation({ mutationFn: (v: { id: string; approve: boolean }) => unwrap(api.POST('/api/v1/requests/chores/{id}', { params: { path: { id: v.id } }, body: { approve: v.approve } })), onSuccess: done, onError: failed });
  // A link in a notification names a request: ask for what its approval needs.
  const linked = useRef(linkParam('request'));
  useEffect(() => {
    if (!linked.current || !q.data) return;
    const one = <T extends { id: string; status: string }>(l: T[] | null | undefined) => l?.find((r) => r.id === linked.current && r.status === 'pending');
    const [a, b] = [one(q.data.time), one(q.data.apps)];
    if (a) { setMinutes(a.minutes); setTime(a); }
    if (b) { setGroup(null); setApp(b); }
    linked.current = null;
  }, [q.data]);
  const state = (s: string) => t(`req.${s}`);
  const answered = (r: { status: string }) => r.status !== 'pending';
  return (
    <Stack>
      <Switch label={t('req.showAnswered')} checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
      {can('requests.decide') && (
        <>
          <KtFieldset legend={t('req.time')}>
            <Card withBorder>
              <KtDataTable rows={q.data?.time ?? []} id={(r) => r.id} loading={q.isLoading} columns={[
                { key: 'childName', title: t('rep.child'), card: 'title', filter: 'select', value: (r) => r.childName },
                { key: 'minutes', title: t('req.minutes'), card: 'kv', value: (r) => r.minutes },
                { key: 'reason', title: t('req.reason'), card: 'kv', value: (r) => r.reason },
                { key: 'createdAt', title: t('f.when'), card: 'kv', value: (r) => r.createdAt, render: (r) => fmt.relative(r.createdAt) },
                { key: 'status', title: t('n.state'), card: 'badge', value: (r) => state(r.status) },
              ]} actions={[
                { label: t('req.approve'), hidden: answered, onClick: (r: Time) => { setMinutes(r.minutes); setTime(r); } },
                { label: t('req.deny'), color: 'red', hidden: answered, onClick: (r: Time) => decideTime.mutate({ id: r.id, approve: false }) },
              ]} />
            </Card>
          </KtFieldset>
          <KtFieldset legend={t('req.apps')}>
            <Card withBorder>
              <KtDataTable rows={q.data?.apps ?? []} id={(r) => r.id} loading={q.isLoading} columns={[
                { key: 'childName', title: t('rep.child'), card: 'title', filter: 'select', value: (r) => r.childName },
                { key: 'label', title: t('rep.app'), card: 'kv', filter: 'text', search: (r) => `${r.label}\n${r.package}`, value: (r) => r.label || r.package, render: (r) => <AppName id={r.package} label={r.label} /> },
                { key: 'package', title: t('req.packageName'), card: 'kv', value: (r) => r.package },
                { key: 'status', title: t('n.state'), card: 'badge', value: (r) => state(r.status) },
              ]} actions={[
                { label: t('req.approve'), hidden: answered, onClick: (r: App) => { setGroup(null); setApp(r); } },
                { label: t('req.deny'), color: 'red', hidden: answered, onClick: (r: App) => decideApp.mutate({ id: r.id, approve: false }) },
              ]} />
            </Card>
          </KtFieldset>
        </>
      )}
      {can('chores.manage') && (
        <KtFieldset legend={t('req.chores')}>
          <Card withBorder>
            <KtDataTable rows={q.data?.chores ?? []} id={(r) => r.id} loading={q.isLoading} columns={[
              { key: 'childName', title: t('rep.child'), card: 'title', filter: 'select', value: (r) => r.childName },
              { key: 'chore', title: t('req.chore'), card: 'kv', value: (r) => r.chore },
              { key: 'day', title: t('rep.day'), card: 'kv', value: (r) => r.day },
              { key: 'rewardSeconds', title: t('req.reward'), card: 'kv', value: (r) => r.rewardSeconds, render: (r) => fmt.duration(r.rewardSeconds) },
              { key: 'status', title: t('n.state'), card: 'badge', value: (r) => state(r.status) },
            ]} actions={[
              { label: t('req.approve'), hidden: answered, onClick: (r: Chore) => decideChore.mutate({ id: r.id, approve: true }) },
              { label: t('req.deny'), color: 'red', hidden: answered, onClick: (r: Chore) => decideChore.mutate({ id: r.id, approve: false }) },
            ]} />
          </Card>
        </KtFieldset>
      )}
      <Modal opened={!!time} onClose={() => setTime(null)} title={<HelpTitle to={WINDOW_HELP.approveTime}>{time?.childName}</HelpTitle>}>
        <Stack>
          <NumberInput {...info('approveMinutes', t('req.minutes'))} min={1} max={240} allowDecimal={false} value={minutes} onChange={(v) => setMinutes(Number(v) || 1)} />
          <Group justify="flex-end"><Button loading={decideTime.isPending} onClick={() => decideTime.mutate({ id: time!.id, approve: true, minutes })}>{t('req.approve')}</Button></Group>
        </Stack>
      </Modal>
      <Modal opened={!!app} onClose={() => setApp(null)} title={<HelpTitle to={WINDOW_HELP.approveTime}>{app?.label || app?.package}</HelpTitle>}>
        <Stack>
          <Select label={t('req.addTo')} description={t('req.addToHint')} data={groups} value={group} onChange={setGroup} />
          <Group justify="flex-end"><Button disabled={!group} loading={decideApp.isPending} onClick={() => decideApp.mutate({ id: app!.id, approve: true, softwareGroupId: group! })}>{t('req.approve')}</Button></Group>
        </Stack>
      </Modal>
    </Stack>
  );
}
