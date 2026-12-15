import { Badge, Group, Select, Stack, Text } from '@mantine/core';
import { useMemo, useState } from 'react';
import { useCapabilities } from '../api/hooks';
import { KtTable, KtTierBadge, minAndroid } from '../kit';
import type { Schemas } from '../api/client';

type Feature = Schemas['Feature'];

/** Every feature with the tier and Android version each mechanism needs. */
export function CapabilityMatrix() {
  const { data } = useCapabilities();
  const [category, setCategory] = useState<string | null>(null);
  const tiers = useMemo(() => new Map((data?.tiers ?? []).map((t) => [t.id, t])), [data]);
  const rows = (data?.features ?? []).filter((f) => !category || f.category === category);
  return (
    <Stack>
      <Select
        placeholder="All categories"
        clearable
        data={(data?.categories ?? []).map((c) => ({ value: c.id, label: c.name }))}
        value={category}
        onChange={setCategory}
        maw={260}
      />
      <KtTable<Feature>
        rows={rows}
        rowKey={(f) => f.id}
        columns={[
          {
            key: 'name',
            header: 'Feature',
            render: (f) => (
              <Group gap={6}>
                <Text size="sm">{f.name}</Text>
                {f.verify && (
                  <Badge size="xs" variant="outline" color="orange">
                    to verify
                  </Badge>
                )}
              </Group>
            ),
          },
          {
            key: 'android',
            header: 'Android',
            render: (f) => (
              <Stack gap={4}>
                {(f.android.mechanisms ?? []).map((m, i) => (
                  <Group key={i} gap={6} wrap="nowrap">
                    <KtTierBadge tier={m.tier} label={tiers.get(m.tier)?.name} />
                    <Text size="xs" c="dimmed">
                      {minAndroid(m.minSdk)}+
                    </Text>
                  </Group>
                ))}
              </Stack>
            ),
          },
          {
            key: 'ios',
            header: 'iPad',
            render: (f) => (
              <Badge size="sm" variant="light" color={f.ios.support === 'full' ? 'green' : f.ios.support === 'partial' ? 'yellow' : 'gray'}>
                {f.ios.support}
              </Badge>
            ),
          },
        ]}
      />
    </Stack>
  );
}
