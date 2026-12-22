import { Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { setupCommands } from '../lib/adbSetup';

/** The same commands for running by hand from a computer. */
export function ManualCommands() {
  const { t } = useTranslation();
  return (
    <Stack gap={4}>
      <Text size="sm">{t('usb.manual')}</Text>
      <KtCommandBlock command={setupCommands().map((c) => `adb shell ${c.command}`).join('\n')} />
    </Stack>
  );
}
