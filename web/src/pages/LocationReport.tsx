import { Group, Select, Stack, Text, TextInput } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { useCan } from '../api/hooks';
import { useOptions } from '../entities/rest';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { KtMap } from '../kit/KtMap';
import { linkParam } from '../lib/link';
import { useFormat } from '../lib/format';

const local = (d: Date) => new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);

/** Reports > Location: a device's path on the map and its arrivals and departures. */
export function LocationReport() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  // Where a device was belongs to the reports of the children who use it.
  const devices = useOptions('/devices', (d) => can('reports.view', d.id));
  const [picked, setDevice] = useState(() => linkParam('device'));
  const [from, setFrom] = useState(() => `${local(new Date()).slice(0, 10)}T00:00`);
  const [to, setTo] = useState(() => local(new Date()));
  const id = devices.some((d) => d.value === picked) ? picked : devices[0]?.value;
  const q = useQuery({
    queryKey: ['locations', id, from, to],
    enabled: !!id && !!from && !!to,
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/locations', { params: { path: { id: id! }, query: { from: new Date(from).toISOString(), to: new Date(to).toISOString() } } })),
  });
  const points = q.data?.points ?? [];
  return (
    <Stack>
      <Group align="flex-start" className="kt-row">
        <Select label={t('rep.device')} data={devices} value={id ?? null} onChange={setDevice} allowDeselect={false} />
        <TextInput type="datetime-local" label={t('n.from')} value={from} onChange={(e) => setFrom(e.currentTarget.value)} />
        <TextInput type="datetime-local" label={t('n.to')} value={to} onChange={(e) => setTo(e.currentTarget.value)} />
      </Group>
      <KtMap height={420} path dots={points.map((p) => ({ lat: p.lat, lon: p.lon, label: fmt.dateTime(p.at) }))} />
      {!q.isLoading && points.length === 0 && <Text size="sm" c="dimmed">{t('loc.none')}</Text>}
      <KtFieldset legend={t('loc.places')}>
        <KtDataTable report csvName="places" loading={q.isLoading} rows={q.data?.events ?? []} id={(r) => r.at + r.place + r.kind} startSort={{ key: 'at', direction: 'desc' }} columns={[
          { key: 'at', title: t('f.when'), card: 'kv', value: (r) => r.at, render: (r) => fmt.dateTime(r.at) },
          { key: 'place', title: t('loc.place'), card: 'title', filter: 'select', value: (r) => r.place },
          { key: 'kind', title: t('loc.event'), card: 'badge', filter: 'select', value: (r) => t(`loc.kind.${r.kind}`) },
        ]} />
      </KtFieldset>
    </Stack>
  );
}
