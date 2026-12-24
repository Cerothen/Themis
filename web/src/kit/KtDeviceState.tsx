import { Badge, Tooltip } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';

export type DeviceState = Schemas['DeviceLive']['state'];

const colors: Record<DeviceState, string> = { awake: 'green', waking: 'cyan', asleep: 'blue', no_answer: 'orange', quiet: 'yellow', missing: 'red', new: 'gray' };

/** Whether a device is in touch, in a word. What it means is told on hover or a tap. */
export function KtDeviceState({ state }: { state: DeviceState }) {
  const { t } = useTranslation();
  return (
    <Tooltip label={t(`devState.${state}Hint`)} multiline maw={320} events={{ hover: true, focus: true, touch: true }}>
      <Badge component="span" variant="light" color={colors[state]} style={{ flexShrink: 0 }}>{t(`devState.${state}`)}</Badge>
    </Tooltip>
  );
}
