import { Badge } from '@mantine/core';

const colors: Record<string, string> = {
  notify: 'gray',
  usage_access: 'cyan',
  accessibility: 'teal',
  device_admin: 'yellow',
  device_owner: 'green',
};

export function KtTierBadge({ tier, label }: { tier: string; label?: string }) {
  return (
    <Badge variant="light" color={colors[tier] ?? 'gray'} size="sm">
      {label ?? tier}
    </Badge>
  );
}
