import { Avatar } from '@mantine/core';

/** An app's launcher icon as a tablet uploaded it (GET /api/v1/apps/{package}/icon), or its first letter. */
export function AppIcon({ pkg, label, size = 28 }: { pkg: string; label?: string; size?: number }) {
  return (
    <Avatar src={`/api/v1/apps/${encodeURIComponent(pkg)}/icon`} alt="" size={size} radius="sm" color="gray">
      {(label || pkg).slice(0, 1).toUpperCase()}
    </Avatar>
  );
}
