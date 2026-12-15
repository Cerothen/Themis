import { Button, Group, Stack, Textarea } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useState } from 'react';

/** Shows an error from a failed request. */
export function fail(e: unknown) {
  notifications.show({ message: (e as Error).message, color: 'red' });
}

export const splitPackages = (text: string) =>
  text
    .split(/[\s,]+/)
    .map((p) => p.trim())
    .filter(Boolean);

/** Edits a list of Android package names, one per line. */
export function PackagesEditor({
  initial,
  onSave,
  saveLabel = 'Save',
}: {
  initial: string[];
  onSave: (packages: string[]) => Promise<void>;
  saveLabel?: string;
}) {
  const [text, setText] = useState(initial.join('\n'));
  const [busy, setBusy] = useState(false);
  return (
    <Stack gap="xs">
      <Textarea
        autosize
        minRows={3}
        value={text}
        onChange={(e) => setText(e.currentTarget.value)}
        placeholder={'com.example.reader\norg.example.homework'}
        description="Android package names, one per line (for example com.google.android.apps.classroom)."
        styles={{ input: { fontFamily: 'monospace' } }}
      />
      <Group>
        <Button
          size="xs"
          loading={busy}
          onClick={async () => {
            setBusy(true);
            try {
              await onSave(splitPackages(text));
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
