import { Text } from '@mantine/core';

/** Placeholder for areas whose API lands in a later build step. */
export function comingSoon(what: string) {
  return function ComingSoon() {
    return (
      <Text c="dimmed" size="sm">
        {what}
      </Text>
    );
  };
}
