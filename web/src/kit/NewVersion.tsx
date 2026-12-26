import { Button, Group, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';

/** What the notification says when the server has a newer web app and this page is in use. */
export function NewVersion({ onUpdate }: { onUpdate: () => void }) {
  const { t } = useTranslation();
  return (
    <Group justify="space-between" gap="xs">
      <Text size="sm">{t('up.webNew')}</Text>
      <Button size="xs" onClick={onUpdate}>{t('up.webNow')}</Button>
    </Group>
  );
}
