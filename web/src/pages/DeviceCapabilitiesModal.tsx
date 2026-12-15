import { Badge, Group, Modal, Stack, Text, Tooltip } from '@mantine/core';
import { useCapabilities, useDevice } from '../api/hooks';
import { KtTable, KtTierBadge, minAndroid } from '../kit';
import type { Schemas } from '../api/client';

type Feature = Schemas['Feature'];

/**
 * Every feature and whether this device can do it: supported at all (by its
 * Android version), and active in its current control tier.
 */
export function DeviceCapabilitiesModal({ deviceId, onClose }: { deviceId: string | null; onClose: () => void }) {
  const { data: device } = useDevice(deviceId);
  const { data: caps } = useCapabilities();
  const tiers = new Map((caps?.tiers ?? []).map((t) => [t.id, t]));
  const myOrder = tiers.get(device?.controlTier ?? '')?.order ?? -1;
  const reported = new Map((device?.capabilities ?? []).map((c) => [c.feature, c]));

  function state(f: Feature): { label: string; color: string; why: string } {
    const sdk = device?.sdk ?? 0;
    const mechs = f.android.mechanisms ?? [];
    const onVersion = mechs.filter((m) => sdk === 0 || sdk >= m.minSdk);
    const r = reported.get(f.id);
    if (onVersion.length === 0) {
      const min = Math.min(...mechs.map((m) => m.minSdk));
      return { label: 'Not supported', color: 'gray', why: `Needs ${minAndroid(min)} or later` };
    }
    const active = onVersion.some((m) => (tiers.get(m.tier)?.order ?? 99) <= myOrder);
    if (r && !r.available) return { label: 'Unavailable', color: 'orange', why: r.reason || 'Reported unavailable by the device' };
    if (active) return { label: 'Active', color: 'green', why: 'Available in the current control tier' };
    const need = onVersion.map((m) => tiers.get(m.tier)).sort((a, b) => (a?.order ?? 0) - (b?.order ?? 0))[0];
    return { label: 'Needs higher tier', color: 'yellow', why: `Needs ${need?.name ?? 'a higher'} tier` };
  }

  return (
    <Modal opened={!!deviceId} onClose={onClose} size="xl" title={device ? `${device.name}: capabilities` : 'Capabilities'}>
      <Stack>
        {device && (
          <Group gap="xs">
            <KtTierBadge tier={device.controlTier} label={tiers.get(device.controlTier)?.name} />
            <Text size="sm" c="dimmed">
              {device.sdk ? minAndroid(device.sdk) : 'Android version unknown'}
            </Text>
          </Group>
        )}
        <KtTable<Feature>
          rows={caps?.features ?? []}
          rowKey={(f) => f.id}
          columns={[
            { key: 'name', header: 'Feature', render: (f) => <Text size="sm">{f.name}</Text> },
            {
              key: 'state',
              header: 'On this device',
              render: (f) => {
                const s = state(f);
                return (
                  <Tooltip label={s.why} withArrow>
                    <Badge color={s.color} variant="light">
                      {s.label}
                    </Badge>
                  </Tooltip>
                );
              },
            },
          ]}
        />
      </Stack>
    </Modal>
  );
}
