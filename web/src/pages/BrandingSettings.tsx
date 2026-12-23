import { Button, Card, ColorInput, FileButton, Group, SimpleGrid, Stack, Text, TextInput, Textarea } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { BRANDING, logoUrl, useBranding, type Branding } from '../app/branding';
import { info } from '../help/help';
import { KtFieldset } from '../kit/KtFieldset';
import { PALETTE } from '../lib/color';
import { problemsOf, problemText } from '../lib/problems';
import { rules } from '../lib/validate';
import { allPages } from '../tree/appTree';

type Settings = Schemas['BrandingSettings'];

/** The settings behind what is shown: the product's own name isn't one. */
const settingsOf = (b: Branding): Settings => ({ name: b.name === b.ownName ? '' : b.name, shortName: b.shortName, color: b.color, loginText: b.loginText, pages: b.pages });

/** Settings > Branding: another name, logo and colour for the web app and the devices. */
export function BrandingSettings() {
  const b = useBranding();
  return b ? <Form b={b} /> : null;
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
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.PUT('/api/v1/branding/logo', { body: f as unknown as string, bodySerializer: (x) => x as unknown as File, headers: { 'Content-Type': 'application/octet-stream' } })),
    onSuccess: done, onError: failed,
  });
  const remove = useMutation({ mutationFn: () => unwrap(api.DELETE('/api/v1/branding/logo')), onSuccess: done, onError: failed });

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
            <img src={logoUrl(b)} alt={t('brand.logo')} width={72} height={72} style={{ objectFit: 'contain' }} />
            <Stack gap={4}>
              <Group gap="xs">
                <FileButton accept="image/png,image/jpeg,image/gif,image/webp" onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} variant="light" loading={upload.isPending}>{t('brand.upload')}</Button>}</FileButton>
                {b.logo && <Button variant="subtle" color="red" loading={remove.isPending} onClick={() => remove.mutate()}>{t('brand.removeLogo')}</Button>}
              </Group>
              <Text size="xs" c="dimmed">{t('brand.logoHint')}</Text>
            </Stack>
          </Group>
          <ColorInput {...info('brandColor', t('f.color'))} w={260} format="hex" fixOnBlur={false} swatches={PALETTE} placeholder={t('brand.themeColor')} value={v.color} error={(badColor && problemText(badColor)) || error('color')} onChange={(color) => set({ color })} />
        </KtFieldset>
        <KtFieldset legend={t('brand.pages')}>
          <Text size="xs" c="dimmed">{t('brand.pagesHint')}</Text>
          <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
            {allPages.map((p) => (
              <TextInput key={p.id} label={t(p.labelKey)} placeholder={t(p.labelKey)} maxLength={30} value={v.pages[p.id] ?? ''} error={error(`pages.${p.id}`)} onChange={(e) => set({ pages: { ...v.pages, [p.id]: e.currentTarget.value } })} />
            ))}
          </SimpleGrid>
        </KtFieldset>
        <Group justify="flex-end">
          <Button loading={save.isPending} disabled={!!badColor || JSON.stringify(v) === loaded} onClick={() => save.mutate(v)}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </Card>
  );
}
