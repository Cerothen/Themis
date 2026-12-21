import { Fieldset, Stack, type FieldsetProps } from '@mantine/core';
import type { ReactNode } from 'react';

/** A bordered group with its title on the top-left of the border. */
export function KtFieldset({ legend, children, ...rest }: { legend: ReactNode; children: ReactNode } & Omit<FieldsetProps, 'legend'>) {
  return (
    <Fieldset legend={legend} {...rest}>
      <Stack gap="sm">{children}</Stack>
    </Fieldset>
  );
}
