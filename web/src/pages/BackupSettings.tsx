import { Button, Checkbox, Stack, Text } from '@mantine/core';
import { IconDownload } from '@tabler/icons-react';
import { useState } from 'react';
import { KtCommandBlock } from '../kit';

/** Settings › Server › Backup: download an archive, and how to restore one. */
export function BackupSettings() {
  const [media, setMedia] = useState(false);
  return (
    <Stack gap="sm">
      <Text size="sm">
        One file with everything: children, schedules, tablets, history and the server&apos;s secret key. Keep it somewhere safe, because anyone with
        it can read your data.
      </Text>
      <Checkbox label="Include screenshots" checked={media} onChange={(e) => setMedia(e.currentTarget.checked)} />
      <Button component="a" href={`/api/v1/system/backup${media ? '?media=true' : ''}`} leftSection={<IconDownload size={16} />} w="fit-content">
        Download backup
      </Button>
      <Text size="sm" fw={500} mt="xs">
        To restore
      </Text>
      <Text size="sm" c="dimmed">
        Stop the server, then run this on it with the same data directory option the server uses. An existing data directory is moved aside, not
        deleted. Start the server again afterwards; tablets reconnect on their own.
      </Text>
      <KtCommandBlock command="themis restore --force themis-backup-<time>.tar.gz" />
      <Text size="sm" c="dimmed">
        A scheduled backup can run while the server is up:
      </Text>
      <KtCommandBlock command="themis backup -o /backups/themis-$(date +%F).tar.gz" />
    </Stack>
  );
}
