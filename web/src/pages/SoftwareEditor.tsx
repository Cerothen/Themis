import { Badge, FileInput, Group, SegmentedControl, SimpleGrid, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { AppField, useKnownApps } from '../kit/AppField';
import { useConfirm } from '../kit/KtConfirm';
import { KtEditorShell } from '../kit/KtEditorShell';
import { registerEditor, type EditorProps } from '../kit/KtEditorStack';
import { KtTextInput } from '../kit/KtInput';
import { useFormat } from '../lib/format';
import { problemText } from '../lib/problems';
import { INSTALLERS, newerSoftware, SOFTWARE_SOURCES, softwareKey, softwareQuery, type Software, type SoftwareSource } from '../lib/software';
import { appStoreId, playId } from '../lib/stores';
import { appRule, needed, rules } from '../lib/validate';
import { failed } from './DeviceWindow';

/** Product names, the same in every language; a file has a word of its own. */
export const STORE_NAMES: Record<Exclude<SoftwareSource, 'file'>, string> = { play: 'Google Play', appstore: 'App Store', winget: 'winget', chocolatey: 'Chocolatey' };

interface Draft { source: SoftwareSource; file: File | null; storeId: string; name: string; packageName: string; version: string; arguments: string }

/** Fresh lists wherever software is shown or offered. */
export function useReloadSoftware() {
  const qc = useQueryClient();
  return () => Promise.all(['app-files', 'apps', 'required-software'].map((k) => qc.invalidateQueries({ queryKey: [k] })));
}

/** Makes one version the active one. */
export function useActivate() {
  const reload = useReloadSoftware();
  return useMutation({ mutationFn: (id: string) => unwrap(api.PUT('/api/v1/app-files/{id}/active', { params: { path: { id } } })), onSuccess: reload, onError: failed });
}

/** Uploads a software or names one of a store, or changes what is known about one. */
function SoftwareEditor({ id, onClose, onSaved, initial }: EditorProps) {
  const list = useQuery(softwareQuery);
  const f = list.data?.find((x) => x.id === id);
  if (!list.data || (id && !f)) return null;
  return <Form f={f} all={list.data} os={f?.os ?? String(initial?.os ?? 'android')} onClose={onClose} onSaved={onSaved} />;
}

function Form({ f, all, os, onClose, onSaved }: { f?: Software; all: Software[]; os: string } & Pick<EditorProps, 'onClose' | 'onSaved'>) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const confirm = useConfirm();
  const reload = useReloadSoftware();
  const activate = useActivate();
  const known = useKnownApps(os);
  const sources = SOFTWARE_SOURCES[os] ?? ['file'];
  const [start] = useState<Draft>({ source: f?.source ?? sources[0], file: null, storeId: f?.storeId ?? '', name: f?.name ?? '', packageName: f?.packageName ?? '', version: f?.version ?? '', arguments: f?.arguments ?? '' });
  const [d, setD] = useState(start);
  const set = (p: Partial<Draft>) => setD((x) => ({ ...x, ...p }));
  const isFile = d.source === 'file', android = os === 'android';
  const storeRule = d.source === 'play' ? rules.playApp : d.source === 'appstore' ? rules.appStoreApp : rules.packageId;
  const idWrong = d.packageName && !android ? appRule(os)(d.packageName) : '';
  const ready = !idWrong && (f ? !!d.name.trim() : isFile ? !!d.file : !needed(storeRule)(d.storeId));

  const save = useMutation({
    mutationFn: (): Promise<Software> => {
      const name = d.name.trim(), packageName = d.packageName.trim(), version = d.version.trim(), args = d.arguments.trim();
      if (f) return unwrap(api.PUT('/api/v1/app-files/{id}', { params: { path: { id: f.id } }, body: { name, packageName, version, arguments: args } }));
      if (!isFile) {
        const storeId = d.source === 'play' ? playId(d.storeId) : d.source === 'appstore' ? appStoreId(d.storeId) : d.storeId.trim();
        return unwrap(api.POST('/api/v1/app-files/store', { body: { source: d.source as 'play', storeId, name, packageName } }));
      }
      const form = new FormData();
      for (const [k, v] of Object.entries({ os, name, packageName, version, arguments: args })) if (v) form.set(k, v);
      form.set('file', d.file!);
      return unwrap(api.POST('/api/v1/app-files', { body: form as never, bodySerializer: (b) => b as unknown as FormData }));
    },
    onSuccess: async (made) => {
      await reload();
      notifications.show({ message: t('common.saved'), color: 'green' });
      const before = all.find((x) => x.active && x.id !== made.id && softwareKey(x) === softwareKey(made));
      // The first version of a software is the active one already.
      if (!f && before && !made.active && newerSoftware(made, before)
        && await confirm({ title: t('sw.newActiveTitle', { version: made.version || made.name }), body: t('sw.newActiveBody', { name: made.name, old: before.version || before.name }), confirmLabel: t('sw.makeActive'), cancelLabel: t('ops.keepDefault', { version: before.version || before.name }) })) await activate.mutateAsync(made.id).catch(() => {});
      onSaved?.(made.id);
      onClose();
    },
    onError: failed,
  });

  const title = f ? f.name : t('sw.new', { system: t(`os.${os as 'android'}`) });
  return (
    // Nobody else's changes can get lost here, so there is no lock.
    <KtEditorShell kind="app-file" id={null} title={title} dirty={!save.isSuccess && JSON.stringify({ ...d, file: d.file?.name }) !== JSON.stringify({ ...start, file: undefined })} saving={save.isPending} onSave={() => save.mutate()} onClose={onClose} canSave={ready && can('devices.install')}>
      {() => (
        <Stack>
          {f ? (
            <Group gap="xs">
              <Badge variant="light">{isFile ? t('sw.file') : STORE_NAMES[d.source as 'play']}</Badge>
              {f.active && <Badge color="green" variant="light">{t('sw.active')}</Badge>}
              <Text size="sm" c="dimmed">{isFile ? `${f.fileName} · ${t('inst.mb', { n: fmt.number(Math.max(0.1, Math.round(f.size / 1e5) / 10)) })}` : f.storeId}</Text>
            </Group>
          ) : sources.length > 1 && (
            <SegmentedControl aria-label={t('sw.source')} style={{ alignSelf: 'flex-start' }} value={d.source} onChange={(v) => set({ source: v as SoftwareSource })}
              data={sources.map((s) => ({ value: s, label: s === 'file' ? t('sw.file') : STORE_NAMES[s] }))} />
          )}
          {!f && isFile && <FileInput {...info('installFile', t('inst.file'))} accept={INSTALLERS[os]} clearable value={d.file} onChange={(file) => set({ file })} required />}
          {!f && !isFile && (
            <KtTextInput rule={storeRule} {...info(d.source === 'play' ? 'playApp' : d.source === 'appstore' ? 'appStoreApp' : 'packageId', t(d.source === 'winget' || d.source === 'chocolatey' ? 'inst.packageId' : 'inst.link'))}
              value={d.storeId} maxLength={255} onChange={(e) => set({ storeId: e.currentTarget.value })} required />
          )}
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <KtTextInput rule={rules.any} label={t('f.name')} description={f ? undefined : t(isFile ? 'sw.fromFile' : 'sw.fromStore')} value={d.name} maxLength={120} required={!!f} onChange={(e) => set({ name: e.currentTarget.value })} />
            {!android && (
              <AppField {...info('softwareId', t(os === 'windows' ? 'f.programName' : 'f.bundleId'))} description={t('sw.idHint')} known={known} value={d.packageName} error={idWrong && problemText(idWrong)} onChange={(v) => set({ packageName: v })} />
            )}
            {android && f?.packageName && <KtTextInput rule={rules.any} label={t('f.packageName')} value={f.packageName} readOnly variant="filled" />}
            {!android && isFile && <KtTextInput rule={rules.any} label={t('ops.version')} description={!f && os === 'windows' ? t('sw.versionHint') : undefined} value={d.version} maxLength={100} onChange={(e) => set({ version: e.currentTarget.value })} />}
            {os === 'windows' && isFile && <KtTextInput rule={rules.any} {...info('installArguments', t('inst.arguments'))} value={d.arguments} maxLength={500} onChange={(e) => set({ arguments: e.currentTarget.value })} />}
          </SimpleGrid>
          {d.source === 'play' && <Text size="xs" c="dimmed">{t('inst.playHint')}</Text>}
          {d.source === 'appstore' && <Text size="xs" c="dimmed">{t('inst.appstoreHint')}</Text>}
        </Stack>
      )}
    </KtEditorShell>
  );
}
registerEditor('app-file', SoftwareEditor);
