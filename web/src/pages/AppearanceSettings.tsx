import { SegmentedControl, useMantineColorScheme } from '@mantine/core';
import { KtField } from '../kit';

export function AppearanceSettings() {
  const { colorScheme, setColorScheme } = useMantineColorScheme();
  return (
    <KtField label="Theme" description="Dark is the default. Stored in this browser.">
      <SegmentedControl
        value={colorScheme}
        onChange={(v) => setColorScheme(v as 'dark' | 'light' | 'auto')}
        data={[
          { value: 'dark', label: 'Dark' },
          { value: 'light', label: 'Light' },
          { value: 'auto', label: 'System' },
        ]}
      />
    </KtField>
  );
}
