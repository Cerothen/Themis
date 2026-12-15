import { Alert, Badge, Button, Group, SegmentedControl, Select, Stack, Switch, Table, TagsInput, Text, Textarea, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useChildren, useMe } from '../api/hooks';
import { ChildBadge } from '../components/ChildBadge';
import { AppIcon } from '../components/AppIcon';
import { CsvButton } from '../components/CsvButton';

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

/** A device's VPN settings (device window › Network): the DNS filter or a WireGuard tunnel. */
export function DeviceNetworkPanel({ deviceId, controlTier }: { deviceId: string; controlTier: string }) {
  const admin = useMe().data?.role === 'admin';
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: ['device-network', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/network', { params: { path: { id: deviceId } } })),
  });
  const [cfg, setCfg] = useState<string | null>(null);
  useEffect(() => setCfg(null), [deviceId]);
  const isDO = controlTier === 'device_owner';
  async function set(body: { dnsFilter: boolean; lockdown: boolean; wireguard: boolean; wireguardConfig?: string }) {
    try {
      await unwrap(api.PUT('/api/v1/devices/{id}/network', { params: { path: { id: deviceId } }, body }));
      qc.invalidateQueries({ queryKey: ['device-network', deviceId] });
      notifications.show({ color: 'green', message: 'Saved. The tablet applies it at its next sync.' });
      return true;
    } catch (e) {
      fail(e);
      return false;
    }
  }
  if (!data) return null;
  const wg = !!data.wireguard;
  const anyVpn = data.dnsFilter || wg;
  const text = cfg ?? data.wireguardConfig ?? '';
  async function useEveryones() {
    try {
      await unwrap(api.DELETE('/api/v1/devices/{id}/network', { params: { path: { id: deviceId } } }));
      qc.invalidateQueries({ queryKey: ['device-network', deviceId] });
      notifications.show({ color: 'green', message: "Back to everyone's network settings." });
    } catch (e) {
      fail(e);
    }
  }
  return (
    <Stack>
      <Alert variant="light" color={data.inherited ? 'blue' : 'gray'} p="xs">
        <Group justify="space-between">
          <Text size="sm">
            {data.inherited
              ? "Using everyone's settings (Everyone › Network). Changing anything here gives this tablet its own."
              : "This tablet has its own network settings instead of everyone's."}
          </Text>
          {!data.inherited && admin && (
            <Button size="compact-sm" variant="default" onClick={useEveryones} title="Also deletes this tablet's WireGuard configuration">
              Use everyone's
            </Button>
          )}
        </Group>
      </Alert>
      <Switch
        label="DNS filter"
        description="Runs a local VPN on the tablet that sees every domain looked up, blocks the ones on your lists and reports them under Reports › Domains."
        checked={data.dnsFilter}
        disabled={!admin}
        onChange={(e) =>
          set({
            dnsFilter: e.currentTarget.checked,
            lockdown: data.lockdown && (e.currentTarget.checked || wg),
            wireguard: wg && !e.currentTarget.checked,
          })
        }
      />
      <Switch
        label="WireGuard tunnel"
        description="Sends the tablet's traffic through your WireGuard server instead. Android runs one VPN at a time, so this turns the DNS filter off."
        checked={wg}
        disabled={!admin || !data.hasWireguardConfig}
        onChange={(e) =>
          set({
            dnsFilter: data.dnsFilter && !e.currentTarget.checked,
            lockdown: data.lockdown && (e.currentTarget.checked || data.dnsFilter),
            wireguard: e.currentTarget.checked,
          })
        }
      />
      {admin && (
        <Stack gap={6} pl={52}>
          <Textarea
            label="Tunnel configuration"
            description="Paste the wg-quick file for this tablet ([Interface] with its PrivateKey and Address, then [Peer]). Kept encrypted on the server."
            placeholder={
              '[Interface]\nPrivateKey = …\nAddress = 10.8.0.2/32\nDNS = 10.8.0.1\n\n[Peer]\nPublicKey = …\nEndpoint = vpn.example.org:51820\nAllowedIPs = 0.0.0.0/0, ::/0'
            }
            autosize
            minRows={4}
            maxRows={14}
            styles={{ input: { fontFamily: 'var(--mantine-font-family-monospace)' } }}
            value={text}
            onChange={(e) => setCfg(e.currentTarget.value)}
          />
          <Group justify="flex-end">
            <Button
              size="xs"
              variant="default"
              disabled={cfg == null || cfg.trim() === ''}
              onClick={async () => {
                if (await set({ dnsFilter: data.dnsFilter, lockdown: data.lockdown, wireguard: wg, wireguardConfig: cfg! })) setCfg(null);
              }}
            >
              Save configuration
            </Button>
          </Group>
        </Stack>
      )}
      <Switch
        label="Block all traffic while the VPN is down (lockdown)"
        description="Device Owner only. Android's always-on VPN lockdown: if the filter or tunnel stops, other apps can't reach the network."
        checked={data.lockdown}
        disabled={!admin || !anyVpn || !isDO}
        onChange={(e) => set({ dnsFilter: data.dnsFilter, lockdown: e.currentTarget.checked, wireguard: wg })}
      />
      <Text size="xs" c="dimmed">
        The tablet app's own connection to this server (its live connection and check-ins) never goes through the DNS filter or the tunnel.
      </Text>
      {anyVpn && !isDO && (
        <Alert color="yellow">
          Without Device Owner the child has to allow the VPN once (the tablet app shows a button) and can turn it off again in Settings. Apps with
          their own encrypted DNS can bypass the DNS filter.
        </Alert>
      )}
      {data.dnsFilter && isDO && (
        <Text size="xs" c="dimmed">
          As Device Owner the VPN is always on, Private DNS can't be changed, and secure DNS is turned off in Chrome, Edge and Brave.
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
  const [all, setAll] = useState(false);
  const [editHidden, setEditHidden] = useState(false);
  const { data } = useQuery({
    queryKey: ['domain-report', days, child, q, blocked, all],
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/reports/domains', {
          params: { query: { days: Number(days), child: child || undefined, q: q || undefined, blocked, all } },
        }),
      ),
  });
  const items = data?.items ?? [];
  const named = <T extends { childId?: string }>(list: T[]) =>
    list.map((r) => ({ child: children.find((c) => c.id === r.childId)?.name ?? '', ...r }));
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
        <Switch label="Show hidden" checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
        <Button variant="default" size="xs" onClick={() => setEditHidden((v) => !v)}>
          Hidden domains…
        </Button>
        <CsvButton name="domains" rows={named(items)} />
      </Group>
      {editHidden && <HiddenDomainsEditor onClose={() => setEditHidden(false)} />}
      {items.length === 0 ? (
        <Text size="sm" c="dimmed">
          Nothing yet. Turn on the DNS filter for a tablet in its device window (Network tab).
        </Text>
      ) : (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Domain</Table.Th>
              <Table.Th>App</Table.Th>
              <Table.Th>Child</Table.Th>
              <Table.Th>Lookups</Table.Th>
              <Table.Th>Blocked</Table.Th>
              <Table.Th>Last day</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((d) => (
              <Table.Tr key={d.childId + d.domain + d.app}>
                <Table.Td>
                  <Text size="sm" ff="monospace">
                    {d.domain}
                  </Text>
                </Table.Td>
                <Table.Td>
                  {d.app ? (
                    <Group gap={6} wrap="nowrap">
                      <AppIcon pkg={d.app} label={d.appLabel} size={20} />
                      <Text size="sm" title={d.app}>
                        {d.appLabel || d.app}
                      </Text>
                    </Group>
                  ) : (
                    <Text size="sm" c="dimmed" title="Android 9 and older can't tell which app looked a domain up">
                      Unknown
                    </Text>
                  )}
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

/** Patterns of domains left out of the domain report, e.g. *.gstatic.com. Admins edit; others read. */
function HiddenDomainsEditor({ onClose }: { onClose: () => void }) {
  const admin = useMe().data?.role === 'admin';
  const qc = useQueryClient();
  const [patterns, setPatterns] = useState<string[] | null>(null);
  useEffect(() => {
    unwrap(api.GET('/api/v1/reports/domains/hidden'))
      .then((h) => setPatterns(h.patterns ?? []))
      .catch(fail);
  }, []);
  if (!patterns) return null;
  async function save() {
    try {
      const out = await unwrap(api.PUT('/api/v1/reports/domains/hidden', { body: { patterns: patterns! } }));
      setPatterns(out.patterns ?? []);
      await qc.invalidateQueries({ queryKey: ['domain-report'] });
      notifications.show({ message: 'Hidden domains saved' });
      onClose();
    } catch (e) {
      fail(e);
    }
  }
  return (
    <Stack gap="xs">
      <TagsInput
        label="Hidden domains"
        description="Left out of this report only; lookups are still counted and filtered. * matches anything, and *.example.com also covers example.com. Press Enter after each one."
        placeholder="*.gstatic.com"
        value={patterns}
        onChange={setPatterns}
        disabled={!admin}
        clearable
      />
      <Group>
        {admin && <Button onClick={save}>Save</Button>}
        <Button variant="default" onClick={onClose}>
          Close
        </Button>
      </Group>
    </Stack>
  );
}

/** The DNS filter for every tablet without network settings of its own. */
export function EveryoneNetworkPanel() {
  const admin = useMe().data?.role === 'admin';
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ['everyone-network'], queryFn: () => unwrap(api.GET('/api/v1/everyone/network')) });
  if (!data) return null;
  async function set(body: { dnsFilter: boolean; lockdown: boolean }) {
    try {
      await unwrap(api.PUT('/api/v1/everyone/network', { body }));
      qc.invalidateQueries({ queryKey: ['everyone-network'] });
      notifications.show({ color: 'green', message: 'Saved. Tablets without their own settings apply it at their next sync.' });
    } catch (e) {
      fail(e);
    }
  }
  return (
    <Stack>
      <Text size="sm" c="dimmed">
        For every tablet that has no network settings of its own (device window › Network). WireGuard tunnels are always set per tablet, since each
        needs its own keys.
      </Text>
      <Switch
        label="DNS filter"
        description="A local VPN on each tablet that blocks domains on your lists and reports lookups under Reports › Domains."
        checked={data.dnsFilter}
        disabled={!admin}
        onChange={(e) => set({ dnsFilter: e.currentTarget.checked, lockdown: data.lockdown && e.currentTarget.checked })}
      />
      <Switch
        label="Lockdown"
        description="Device Owner tablets only: no traffic leaves while the filter is down."
        checked={data.lockdown}
        disabled={!admin || !data.dnsFilter}
        onChange={(e) => set({ dnsFilter: data.dnsFilter, lockdown: e.currentTarget.checked })}
      />
    </Stack>
  );
}
