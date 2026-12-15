import { Group, Stack, Text } from '@mantine/core';
import type { ReactNode } from 'react';
import { KtSupportBadge } from './KtSupportBadge';

/** A labelled row: label, help text, optional capability badge, then the control. */
export function KtField({
  label,
  description,
  feature,
  children,
}: {
  label: string;
  description?: string;
  feature?: string;
  children?: ReactNode;
}) {
  return (
    <Group justify="space-between" align="flex-start" wrap="nowrap" gap="md">
      <Stack gap={2} style={{ flex: 1, minWidth: 0 }}>
        <Group gap="xs">
          <Text fw={500}>{label}</Text>
          {feature && <KtSupportBadge feature={feature} />}
        </Group>
        {description && (
          <Text size="sm" c="dimmed">
            {description}
          </Text>
        )}
      </Stack>
      {children}
    </Group>
  );
}
