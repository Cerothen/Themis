import { Alert, Badge, Button, Group, SegmentedControl, Select, Stack, Switch, Table, TagsInput, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useChildren, useMe } from '../api/hooks';
import { ChildBadge } from '../components/ChildBadge';

type DomainRules = Schemas['DomainRules'];
const fail = (e: unknown) => notifications.show({ color: 'red', message: (e as Error).message });

/** Block and allow lists for the DNS filter, for every child (no childId) or one child. */
export function DomainRulesEditor({ childId }: { childId?: string }) {
  const admin = useMe().data?.role === 'admin';
  const [r, setR] = useState<DomainRules | null>(null);
  useEffect(() => {
    setR(null);
    const req = childId ? api.GET('/api/v1/children/{id}/domain-rules', { params: { path: { id: childId } } }) : api.GET('/api/v1/domain-rules');
    unwrap(req)
      .then((x) => setR({ blocked: x.blocked ?? [], allowed: x.allowed ?? [] }))
      .catch(fail);
  }, [childId]);
  if (!r) return null;
  async function save() {
    try {
      const body = r!;
      const out = await unwrap(
        childId
          ? api.PUT('/api/v1/children/{id}/domain-rules', { params: { path: { id: childId } }, body })
          : api.PUT('/api/v1/domain-rules', { body }),
      );
      setR({ blocked: out.blocked ?? [], allowed: out.allowed ?? [] });
      notifications.show({ color: 'green', message: 'Saved. Tablets with the DNS filter pick it up at their next sync.' });
    } catch (e) {
      fail(e);
    }
  }
  return (
    <Stack gap="sm">
      <Text size="sm" c="dimmed">
        Applies on tablets with the DNS filter turned on (device window › Network). A domain covers its subdomains, so example.com also blocks
        www.example.com. Allowed wins over blocked{childId ? ', and these add to the lists for every child' : ''}.
      </Text>
      <TagsInput
        label="Blocked domains"
        placeholder="example.com, then Enter"
        value={r.blocked ?? []}
        onChange={(v) => setR({ ...r, blocked: v })}
        disabled={!admin}
        clearable
        splitChars={[',', ' ']}
      />
      <TagsInput
        label="Always allowed domains"
        placeholder="school.example, then Enter"
        value={r.allowed ?? []}
        onChange={(v) => setR({ ...r, allowed: v })}
        disabled={!admin}
        clearable
        splitChars={[',', ' ']}
      />
      {admin && (
        <Group justify="flex-end">
          <Button onClick={save}>Save</Button>
        </Group>
      )}
    </Stack>
  );
}

/** A device's DNS filter switch (device window › Network). */
export function DeviceNetworkPanel({ deviceId, controlTier }: { deviceId: string; controlTier: string }) {
  const admin = useMe().data?.role === 'admin';
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ['device-network', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/network', { params: { path: { id: deviceId } } })),
  });
  const isDO = controlTier === 'device_owner';
  async function set(dnsFilter: boolean, lockdown: boolean) {
    try {
      await unwrap(api.PUT('/api/v1/devices/{id}/network', { params: { path: { id: deviceId } }, body: { dnsFilter, lockdown } }));
      qc.invalidateQueries({ queryKey: ['device-network', deviceId] });
    } catch (e) {
      fail(e);
    }
  }
  if (!data) return null;
  return (
    <Stack>
      <Switch
        label="DNS filter"
        description="Runs a local VPN on the tablet that sees every domain looked up, blocks the ones on your lists and reports them under Reports › Domains. The tablet's own server connection never goes through it."
        checked={data.dnsFilter}
        disabled={!admin}
        onChange={(e) => set(e.currentTarget.checked, data.lockdown && e.currentTarget.checked)}
      />
      <Switch
        label="Block all traffic while the filter is down (lockdown)"
        description="Device Owner only. Android's always-on VPN lockdown: if the filter stops, nothing else reaches the network."
        checked={data.lockdown}
        disabled={!admin || !data.dnsFilter || !isDO}
        onChange={(e) => set(data.dnsFilter, e.currentTarget.checked)}
      />
      {data.dnsFilter && !isDO && (
        <Alert color="yellow">
          Without Device Owner the child has to allow the VPN once (the tablet app shows a button) and can turn it off again in Settings. Apps with
          their own encrypted DNS can bypass it.
        </Alert>
      )}
      {data.dnsFilter && isDO && (
        <Text size="xs" c="dimmed">
          As Device Owner the filter is always on, Private DNS can't be changed, and secure DNS is turned off in Chrome, Edge and Brave.
        </Text>
      )}
    </Stack>
  );
}

/** Domains children's tablets looked up through the DNS filter. */
export function DomainReport() {
  const children = useChildren().data?.items ?? [];
  const [days, setDays] = useState('7');
  const [child, setChild] = useState('');
  const [q, setQ] = useState('');
  const [blocked, setBlocked] = useState(false);
  const { data } = useQuery({
    queryKey: ['domain-report', days, child, q, blocked],
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/reports/domains', { params: { query: { days: Number(days), child: child || undefined, q: q || undefined, blocked } } }),
      ),
  });
  const items = data?.items ?? [];
  return (
    <Stack>
      <Group>
        <SegmentedControl
          value={days}
          onChange={setDays}
          data={[
            { value: '1', label: 'Today' },
            { value: '7', label: '7 days' },
            { value: '30', label: '30 days' },
          ]}
        />
        <Select
          data={[{ value: '', label: 'Every child' }, ...children.map((c) => ({ value: c.id, label: c.name }))]}
          value={child}
          onChange={(v) => setChild(v ?? '')}
          allowDeselect={false}
          w={200}
        />
        <TextInput placeholder="Search domains" value={q} onChange={(e) => setQ(e.currentTarget.value)} w={220} />
        <Switch label="Blocked only" checked={blocked} onChange={(e) => setBlocked(e.currentTarget.checked)} />
      </Group>
      {items.length === 0 ? (
        <Text size="sm" c="dimmed">
          Nothing yet. Turn on the DNS filter for a tablet in its device window (Network tab).
        </Text>
      ) : (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Domain</Table.Th>
              <Table.Th>Child</Table.Th>
              <Table.Th>Lookups</Table.Th>
              <Table.Th>Blocked</Table.Th>
              <Table.Th>Last day</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((d) => (
              <Table.Tr key={d.childId + d.domain}>
                <Table.Td>
                  <Text size="sm" ff="monospace">
                    {d.domain}
                  </Text>
                </Table.Td>
                <Table.Td>
                  <ChildBadge childId={d.childId} />
                </Table.Td>
                <Table.Td>{d.queries}</Table.Td>
                <Table.Td>
                  {d.blocked > 0 ? (
                    <Badge color="red" variant="light">
                      {d.blocked}
                    </Badge>
                  ) : (
                    '—'
                  )}
                </Table.Td>
                <Table.Td>{d.lastDay}</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
    </Stack>
  );
}
