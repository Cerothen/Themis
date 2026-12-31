import { Badge } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';
import { KtTip } from './KtTip';

export type DeviceState = Schemas['DeviceLive']['state'];

export const stateColors: Record<DeviceState, string> = { awake: 'green', waking: 'cyan', asleep: 'blue', no_answer: 'orange', quiet: 'yellow', missing: 'red', new: 'gray', example: 'grape' };

/** Whether a device is in touch, in a word. What it means is told on hover or a tap. */
export function KtDeviceState({ state }: { state: DeviceState }) {
  const { t } = useTranslation();
  return (
    <KtTip label={t(`devState.${state}Hint`)}>
      <Badge component="span" variant="light" color={stateColors[state]} style={{ flexShrink: 0 }}>{t(`devState.${state}`)}</Badge>
    </KtTip>
  );
}
