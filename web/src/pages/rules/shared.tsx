import { Button, Checkbox, Group, MultiSelect, Stack, TextInput } from '@mantine/core';
import { AppIcon } from '../../components/AppIcon';
import { notifications } from '@mantine/notifications';
import { useState } from 'react';
import { useAppCatalog } from '../../api/hooks';

/** Shows an error from a failed request. */
export function fail(e: unknown) {
  notifications.show({ message: (e as Error).message, color: 'red' });
}

export const splitPackages = (text: string) =>
  text
    .split(/[\s,]+/)
    .map((p) => p.trim())
    .filter(Boolean);

/** Picks apps from those the tablets reported, or by typing a package name. */
export function PackagesEditor({
  initial,
  onSave,
  saveLabel = 'Save',
}: {
  initial: string[];
  onSave: (packages: string[]) => Promise<void>;
  saveLabel?: string;
}) {
  const catalog = useAppCatalog();
  const [value, setValue] = useState<string[]>(initial);
  const [manual, setManual] = useState('');
  const [showSystem, setShowSystem] = useState(false);
  const [busy, setBusy] = useState(false);
  const known = new Map((catalog.data?.items ?? []).map((a) => [a.package, a]));
  const data = [
    ...(catalog.data?.items ?? [])
      .filter((a) => showSystem || !a.system || value.includes(a.package))
      .map((a) => ({ value: a.package, label: a.label ? `${a.label} (${a.package})` : a.package })),
    ...value.filter((p) => !known.has(p)).map((p) => ({ value: p, label: p })),
  ];
  const add = () => {
    const extra = splitPackages(manual).filter((p) => !value.includes(p));
    if (extra.length) setValue([...value, ...extra]);
    setManual('');
  };
  return (
    <Stack gap="xs">
      <MultiSelect
        searchable
        clearable
        data={data}
        value={value}
        onChange={setValue}
        placeholder={known.size ? 'Search apps' : 'No apps reported by tablets yet'}
        nothingFoundMessage="Not on any tablet yet. Add it by package name below."
        maxDropdownHeight={320}
        renderOption={({ option }) => (
          <Group gap="xs" wrap="nowrap">
            <AppIcon pkg={option.value} label={option.label} size={22} />
            <span>{option.label}</span>
          </Group>
        )}
      />
      <Group gap="xs" align="flex-end">
        <TextInput
          size="xs"
          label="Add by package name"
          placeholder="com.example.reader"
          value={manual}
          onChange={(e) => setManual(e.currentTarget.value)}
          onKeyDown={(e) => e.key === 'Enter' && add()}
          styles={{ input: { fontFamily: 'monospace' } }}
          style={{ flex: 1 }}
        />
        <Button size="xs" variant="default" onClick={add} disabled={!manual.trim()}>
          Add
        </Button>
        <Checkbox size="xs" label="Show system apps" checked={showSystem} onChange={(e) => setShowSystem(e.currentTarget.checked)} mb={6} />
      </Group>
      <Group>
        <Button
          size="xs"
          loading={busy}
          onClick={async () => {
            setBusy(true);
            try {
              await onSave(value);
              notifications.show({ message: 'Saved', color: 'green' });
            } catch (e) {
              fail(e);
            } finally {
              setBusy(false);
            }
          }}
        >
          {saveLabel}
        </Button>
      </Group>
    </Stack>
  );
}
