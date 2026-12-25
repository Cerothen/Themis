import { Avatar, Group, Text } from '@mantine/core';

/** An app with its icon; the first letter stands in for an icon the server doesn't have. */
export function AppName({ id, label }: { id: string; label?: string }) {
  const name = label || id;
  return (
    <Group gap={8} wrap="nowrap">
      <Avatar src={`/api/v1/apps/${encodeURIComponent(id)}/icon`} alt="" size={24} radius="sm" imageProps={{ loading: 'lazy' }}>{/[\p{L}\p{N}]/u.exec(label || id.split('.').pop() || id)?.[0]?.toUpperCase()}</Avatar>
      <Text size="sm" fw="inherit" span style={{ overflowWrap: 'anywhere' }}>{name}</Text>
    </Group>
  );
}
