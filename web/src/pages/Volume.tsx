import { Button, Group, NumberInput, Slider, Stack, Text } from '@mantine/core';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';

/** How loud the rules let a device get, and on what. An app that doesn't tell stops at its limit all the same. */
export interface Limit { most: number; headphones: boolean }
export const limitOf = (d: { now?: Schemas['DeviceLive']['now'] }): Limit => ({ most: d.now?.volumeMax ?? 100, headphones: !!d.now?.headphones });

/** Where the slider starts. */
const START = 30;

/** Sets the volume once, from 0 to the most that one of the devices allows. */
export function VolumeForm({ limits, sending, disabled, onSend }: { limits: Limit[]; sending?: boolean; disabled?: boolean; onSend: (payload: { percent: number }) => void }) {
  const { t } = useTranslation();
  const [wanted, setWanted] = useState(START);
  const most = limits.length ? Math.max(...limits.map((l) => l.most)) : 100;
  const percent = Math.min(wanted, most);
  const limited = limits.some((l) => l.most < 100);
  return (
    <Stack gap="xs">
      <Group gap="md" wrap="nowrap">
        {/* The whole scale, so that the same place is the same volume on every device. */}
        <Slider flex={1} maw={420} label={null} thumbLabel={t('vol.label')} min={0} max={100} value={percent} disabled={disabled} onChange={(v) => setWanted(Math.min(v, most))} marks={most < 100 ? [{ value: most }] : undefined} />
        <NumberInput aria-label={t('vol.label')} w={100} min={0} max={most} suffix=" %" allowDecimal={false} clampBehavior="strict" value={percent} disabled={disabled} onChange={(v) => typeof v === 'number' && setWanted(v)} />
      </Group>
      {limited && <Text size="sm">{limits.length > 1 ? t('vol.each', { n: most }) : t(limits[0].headphones ? 'vol.mostEars' : 'vol.most', { n: most })}</Text>}
      <Group justify="space-between">
        <Text size="xs" c="dimmed">{t('vol.hint')}</Text>
        <Button loading={sending} disabled={disabled} onClick={() => onSend({ percent })}>{t('vol.set')}</Button>
      </Group>
    </Stack>
  );
}
