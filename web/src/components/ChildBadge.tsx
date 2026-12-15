import { Avatar, ColorSwatch, Group, Text } from '@mantine/core';
import { useChildren } from '../api/hooks';

const PALETTE = ['#4dabf7', '#ff922b', '#51cf66', '#cc5de8', '#ff6b6b', '#fcc419', '#20c997', '#f06595'];

/** A stable colour for someone without one chosen: picked from the id. */
export function autoColor(id: string): string {
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return PALETTE[h % PALETTE.length];
}

export const colorOf = (p: { id: string; color?: string } | undefined) => (p?.color ? p.color : autoColor(p?.id ?? ''));

/** A coloured dot and a name. */
export function NameDot({ name, color, size = 'sm' }: { name: string; color: string; size?: 'xs' | 'sm' | 'md' }) {
  return (
    <Group gap={6} wrap="nowrap" component="span" style={{ display: 'inline-flex' }}>
      <ColorSwatch color={color} size={size === 'xs' ? 8 : 10} withShadow={false} />
      <Text size={size} component="span">
        {name}
      </Text>
    </Group>
  );
}

/** A child's name with their colour, looked up by id. */
export function ChildBadge({
  childId,
  size = 'sm',
  fallback = 'Removed child',
}: {
  childId?: string | null;
  size?: 'xs' | 'sm' | 'md';
  fallback?: string;
}) {
  const c = useChildren().data?.items?.find((x) => x.id === childId);
  if (!childId) return null;
  return <NameDot name={c?.name ?? fallback} color={colorOf(c ?? { id: childId })} size={size} />;
}

export const COLOR_SWATCHES = PALETTE;

/** A child's profile picture, or their initial on their colour. */
export function ChildAvatar({ child, size = 28 }: { child: { id: string; name: string; color?: string; avatar?: string }; size?: number }) {
  return (
    <Avatar
      src={child.avatar ? `/api/v1/children/${encodeURIComponent(child.id)}/avatar?v=${child.avatar.slice(0, 12)}` : null}
      alt=""
      size={size}
      radius="xl"
      color={colorOf(child)}
      variant="filled"
    >
      {child.name.slice(0, 1).toUpperCase()}
    </Avatar>
  );
}
