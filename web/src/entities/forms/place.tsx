import { Button, Group, NavLink, Stack, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../../api/client';
import { errorText } from '../../api/errors';
import { KtMap } from '../../kit/KtMap';
import type { FormProps } from '../define';

/** Find an address or click the map to set a place's centre. */
export function PlaceMap(p: FormProps) {
  const { t } = useTranslation();
  const [q, setQ] = useState('');
  const [found, setFound] = useState<Schemas['GeoResult'][] | null>(null);
  const search = useMutation({
    mutationFn: () => unwrap(api.GET('/api/v1/maps/search', { params: { query: { q } } })),
    onSuccess: (r) => setFound(r ?? []),
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const placed = p.d.lat != null && p.d.lon != null;
  const lat = Number(p.d.lat ?? 0);
  const lon = Number(p.d.lon ?? 0);
  const move = (a: number, o: number) => { p.set('lat', a); p.set('lon', o); };
  return (
    <Stack gap="xs">
      {!p.ro && (
        <Group align="flex-start" className="kt-row">
          <TextInput label={t('loc.search')} value={q} onChange={(e) => setQ(e.currentTarget.value)} style={{ flex: 1 }}
            onKeyDown={(e) => { if (e.key === 'Enter' && q.trim().length >= 3) { e.preventDefault(); search.mutate(); } }} />
          <Button variant="light" disabled={q.trim().length < 3} loading={search.isPending} onClick={() => search.mutate()}>{t('loc.find')}</Button>
        </Group>
      )}
      {found?.length === 0 && <NavLink label={t('common.empty')} disabled />}
      {found?.map((r) => (
        <NavLink key={`${r.lat},${r.lon}`} label={r.name} onClick={() => { move(r.lat, r.lon); if (!p.d.address) p.set('address', r.name); setFound(null); }} />
      ))}
      {!placed && <Text size="xs" c="dimmed">{t('loc.choose')}</Text>}
      <KtMap circle={placed ? { lat, lon, radiusM: Number(p.d.radiusM ?? 200) } : undefined} dots={placed ? [{ lat, lon }] : []} onPick={p.ro ? undefined : move} />
    </Stack>
  );
}
