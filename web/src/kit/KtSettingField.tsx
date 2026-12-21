import { Group, NumberInput, SegmentedControl, Select, Stack, Switch, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';
import { KtSupportBadge } from './KtSupportBadge';

export type Setting = Schemas['PolicyspecSetting'];

/**
 * One policy setting drawn from the registry. `value === undefined` means unset:
 * the policy says nothing and the next policy (or the OS default) decides.
 */
export function KtSettingField({
  setting,
  value,
  onChange,
  inherited,
  disabled,
}: {
  setting: Setting;
  value: unknown;
  onChange: (v: unknown) => void;
  /** What applies when this policy leaves it unset, and where it comes from. */
  inherited?: { value: unknown; from: string };
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const unset = value === undefined;
  const shown = unset ? inherited?.value ?? setting.default : value;
  const lock = disabled || unset;
  return (
    <Stack gap={4}>
      <Group justify="space-between" wrap="nowrap" align="flex-start">
        <div style={{ minWidth: 0, flex: 1 }}>
          <Text size="sm" fw={500}>
            {setting.name}
          </Text>
          {setting.help && (
            <Text size="xs" c="dimmed">
              {setting.help}
            </Text>
          )}
        </div>
        <Group gap="xs" wrap="nowrap">
          {setting.feature && <KtSupportBadge feature={setting.feature} />}
          <SegmentedControl
            size="xs"
            disabled={disabled}
            value={unset ? 'unset' : 'set'}
            onChange={(v) => onChange(v === 'unset' ? undefined : shown ?? defaultFor(setting))}
            data={[
              { value: 'unset', label: t('settings.unset') },
              { value: 'set', label: t('settings.set') },
            ]}
          />
        </Group>
      </Group>
      {setting.type === 'bool' && <Switch checked={!!shown} disabled={lock} onChange={(e) => onChange(e.currentTarget.checked)} />}
      {setting.type === 'int' && (
        <NumberInput
          value={typeof shown === 'number' ? shown : ''}
          min={setting.min ?? undefined}
          max={setting.max ?? undefined}
          suffix={setting.unit ? ` ${setting.unit}` : undefined}
          disabled={lock}
          allowDecimal={false}
          onChange={(v) => typeof v === 'number' && onChange(v)}
        />
      )}
      {setting.type === 'enum' && (
        <Select value={String(shown ?? '')} data={(setting.options ?? []).map((o) => ({ value: o.value, label: o.name }))} disabled={lock} allowDeselect={false} onChange={(v) => v && onChange(v)} />
      )}
      {unset && (
        <Text size="xs" c="dimmed">
          {t('settings.unsetHint', { from: inherited?.from ?? t('settings.osDefault'), value: String(shown) })}
        </Text>
      )}
    </Stack>
  );
}

/** The registry default as a plain value (per-OS maps resolved by the caller). */
function defaultFor(s: Setting): unknown {
  const d = s.default;
  if (d && typeof d === 'object') return Object.values(d as Record<string, unknown>)[0];
  return d;
}
