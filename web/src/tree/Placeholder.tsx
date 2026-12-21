import { Card, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';

/** Stands in for a tab that a later phase builds. */
export function Placeholder() {
  const { t } = useTranslation();
  return (
    <Card withBorder>
      <Text c="dimmed">{t('common.comingSoon')}</Text>
    </Card>
  );
}
