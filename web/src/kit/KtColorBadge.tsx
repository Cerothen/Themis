import { Badge, Box, type BadgeProps } from '@mantine/core';
import { textOn } from '../lib/color';

/** A small filled dot in an item's colour (nothing when it has none). */
export function KtColorDot({ color, size = 10 }: { color?: string; size?: number }) {
  if (!color) return null;
  return <Box component="span" aria-hidden style={{ display: 'inline-block', width: size, height: size, borderRadius: '50%', background: color, flexShrink: 0 }} />;
}

/** A badge in an item's colour, with black or white text chosen for contrast. */
export function KtColorBadge({ color, children, ...rest }: { color?: string } & Omit<BadgeProps, 'color'>) {
  if (!color) return <Badge variant="default" {...rest}>{children}</Badge>;
  return (
    <Badge variant="filled" styles={{ root: { background: color, color: textOn(color) } }} {...rest}>
      {children}
    </Badge>
  );
}
