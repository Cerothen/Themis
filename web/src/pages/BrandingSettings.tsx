import { Button, Card, ColorInput, FileButton, Group, Input, SegmentedControl, SimpleGrid, Stack, Text, TextInput, Textarea } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { BRANDING, useBranding, type Branding } from '../app/branding';
import { BrandLogo, BrandName, BrandSample } from '../brand/Brand';
import { info } from '../help/help';
import { KtFieldset } from '../kit/KtFieldset';
import { PALETTE } from '../lib/color';
import { problemsOf, problemText } from '../lib/problems';
import { rules } from '../lib/validate';

type Settings = Schemas['BrandingSettings'];

/** The settings behind what is shown: the product's own name isn't one. */
const settingsOf = (b: Branding): Settings => ({ name: b.name === b.ownName ? '' : b.name, shortName: b.shortName, color: b.color, loginText: b.loginText, background: b.background });

/** Settings > Branding: another name, logo and colour for the web app and the devices. */
export function BrandingSettings() {
  const b = useBranding();
  return b ? <Form b={b} /> : null;
}

const ACTIONS = { logo: ['brand.upload', 'brand.removeLogo'], wordmark: ['brand.uploadWordmark', 'brand.removeWordmark'], background: ['brand.uploadPicture', 'brand.removePicture'] } as const;

/** Buttons that put a picture in place of the product's own, and take it away again. */
function Upload({ kind, own, onDone }: { kind: keyof typeof ACTIONS; own: boolean; onDone: (b: Branding) => void }) {
  const { t } = useTranslation();
  const onError = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.PUT(`/api/v1/branding/${kind}`, { body: f as unknown as string, bodySerializer: (x) => x as unknown as File, headers: { 'Content-Type': 'application/octet-stream' } })),
    onSuccess: onDone, onError,
  });
  const remove = useMutation({ mutationFn: () => unwrap(api.DELETE(`/api/v1/branding/${kind}`)), onSuccess: onDone, onError });
  const [add, drop] = ACTIONS[kind];
  return (
    <Group gap="xs">
      <FileButton accept="image/png,image/jpeg,image/gif,image/webp" onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} variant="light" loading={upload.isPending}>{t(add)}</Button>}</FileButton>
      {own && <Button variant="subtle" color="red" loading={remove.isPending} onClick={() => remove.mutate()}>{t(drop)}</Button>}
    </Group>
  );
}

function Form({ b }: { b: Branding }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const loaded = JSON.stringify(settingsOf(b));
  const [v, setV] = useState<Settings>(() => settingsOf(b));
  // Another person's change arrives while nothing is typed here yet.
  useEffect(() => setV(JSON.parse(loaded) as Settings), [loaded]);

  const done = (r: Branding) => { qc.setQueryData(BRANDING, r); void qc.invalidateQueries({ queryKey: BRANDING }); notifications.show({ message: t('common.saved'), color: 'green' }); };
  const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
  const save = useMutation({ mutationFn: (s: Settings) => unwrap(api.PUT('/api/v1/branding', { body: s })), onSuccess: done, onError: failed });
  const refused = problemsOf(save.error);
  const error = (path: string) => { const p = refused.find((x) => x.path === path); return p && problemText(p.code); };
  const set = (x: Partial<Settings>) => { setV((o) => ({ ...o, ...x })); save.reset(); };
  const badColor = rules.color(v.color);

  return (
    <Card withBorder>
      <Stack>
        <Text size="sm" c="dimmed">{t('brand.intro', { name: b.ownName })}</Text>
        <KtFieldset legend={t('brand.names')}>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <TextInput {...info('brandName', t('f.name'))} placeholder={b.ownName} maxLength={60} value={v.name} error={error('name')} onChange={(e) => set({ name: e.currentTarget.value })} />
            <TextInput {...info('brandShort', t('brand.short'))} placeholder={v.name || b.ownName} maxLength={20} value={v.shortName} error={error('shortName')} onChange={(e) => set({ shortName: e.currentTarget.value })} />
          </SimpleGrid>
          <Textarea {...info('brandLogin', t('brand.loginText'))} maxLength={500} autosize minRows={2} value={v.loginText} error={error('loginText')} onChange={(e) => set({ loginText: e.currentTarget.value })} />
        </KtFieldset>
        <KtFieldset legend={t('brand.look')}>
          <Group>
            <div role="img" aria-label={t('brand.logo')} data-own={!!b.logo}><BrandLogo height={72} /></div>
            <Stack gap={4}>
              <Upload kind="logo" own={!!b.logo} onDone={done} />
              <Text size="xs" c="dimmed">{t('brand.logoHint')}</Text>
            </Stack>
          </Group>
          <Input.Wrapper label={t('brand.wordmark')} description={t('brand.wordmarkHint')}>
            <Group my={6}><div style={{ maxWidth: 220 }}><BrandName height={34} /></div><Upload kind="wordmark" own={!!b.wordmark} onDone={done} /></Group>
          </Input.Wrapper>
          <ColorInput {...info('brandColor', t('f.color'))} w={260} format="hex" fixOnBlur={false} swatches={PALETTE} placeholder={t('brand.themeColor')} value={v.color} error={(badColor && problemText(badColor)) || error('color')} onChange={(color) => set({ color })} />
          <Input.Wrapper label={t('brand.background')} description={t('brand.backgroundHint')} error={error('background')}>
            <Stack gap="xs" my={6} align="flex-start">
              <SegmentedControl aria-label={t('brand.background')} value={v.background} onChange={(x) => set({ background: x as Settings['background'] })}
                data={(['hill', 'blocks', 'plain', ...(b.picture ? ['picture' as const] : [])] as const).map((x) => ({ value: x, label: t(`brand.${x}`) }))} />
              <BrandSample background={v.background ?? 'hill'} color={badColor ? '' : v.color} />
              <Upload kind="background" own={!!b.picture} onDone={done} />
            </Stack>
          </Input.Wrapper>
        </KtFieldset>
        <Group justify="flex-end">
          <Button loading={save.isPending} disabled={!!badColor || JSON.stringify(v) === loaded} onClick={() => save.mutate(v)}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </Card>
  );
}
