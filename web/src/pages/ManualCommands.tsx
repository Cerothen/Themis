import { Loader, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { setupCommands } from '../lib/adbSetup';
import { useAppId } from '../lib/appId';

/** The same commands for running by hand from a computer. */
export function ManualCommands() {
  const { t } = useTranslation();
  const app = useAppId().data;
  return (
    <Stack gap={4}>
      <Text size="sm">{t('usb.manual')}</Text>
      {app ? <KtCommandBlock command={setupCommands(app.packageName).map((c) => `adb shell ${c.command}`).join('\n')} /> : <Loader size="sm" />}
    </Stack>
  );
}
