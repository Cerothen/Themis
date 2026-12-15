import { Fieldset, Stack } from '@mantine/core';
import type { ReactNode } from 'react';

/** A bordered group of controls with its title on the top-left border. */
export function KtSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Fieldset legend={title} radius="md" variant="default">
      <Stack gap="sm">{children}</Stack>
    </Fieldset>
  );
}
