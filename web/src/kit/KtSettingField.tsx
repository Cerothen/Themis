import { ActionIcon, Box, Button, Group, NumberInput, SegmentedControl, Select, Slider, Stack, Switch, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconDeviceMobileStar, IconPlus, IconUserStar, IconX } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';
import { Info } from '../help/help';
import { useRegistryText } from '../lib/registryText';
import { AppField, nameOf, useKnownApps } from './AppField';
import { problemText } from '../lib/problems';
import { appRule } from '../lib/validate';
import { KtTip } from './KtTip';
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
  os,
  disabled,
  always,
  error,
}: {
  setting: Setting;
  value: unknown;
  onChange: (v: unknown) => void;
  /** The operating system of a device policy; child policies have none. */
  os?: string;
  disabled?: boolean;
  /** A default policy: the value of last resort, so it can't be left out. */
  always?: boolean;
  error?: string;
}) {
  const { t } = useTranslation();
  const reg = useRegistryText();
  const unset = value === undefined && !always;
  const shown = value === undefined ? defaultFor(setting, os) : value;
  const lock = disabled || unset;
  // On a phone the badge goes under the name, which needs the width.
  const narrow = useMediaQuery('(max-width: 48em)', undefined, { getInitialValueInEffect: false });
  const badge = setting.feature && <KtSupportBadge feature={setting.feature} systems={os ? [os] : setting.os ?? []} />;
  return (
    <Stack gap={4} data-option={setting.key}>
      <Group justify="space-between" wrap="nowrap" align="flex-start">
        <div style={{ minWidth: 0, flex: 1 }}>
          <Text size="sm" fw={500}>
            {reg(setting.name)}
            {setting.help && <Info text={reg(setting.help)} />}
            {setting.kinds?.length ? <OnlyIn kind={setting.kinds[0]} /> : null}
          </Text>
          {narrow && badge && <Box mt={2} mb={4}>{badge}</Box>}
        </div>
        <Group gap="xs" wrap="nowrap">
          {!narrow && badge}
          {!always && <SegmentedControl
            size="xs"
            disabled={disabled}
            value={unset ? 'unset' : 'set'}
            onChange={(v) => onChange(v === 'unset' ? undefined : shown)}
            data={[
              { value: 'unset', label: t('settings.unset') },
              { value: 'set', label: t('settings.set') },
            ]}
          />}
        </Group>
      </Group>
      {setting.type === 'bool' && <Switch aria-label={reg(setting.name)} checked={!!shown} disabled={lock} onChange={(e) => onChange(e.currentTarget.checked)} />}
      {setting.type === 'int' && (
        <Group gap="md" wrap="nowrap">
          {setting.unit === '%' && <Slider flex={1} maw={420} label={null} thumbLabel={reg(setting.name)} min={setting.min ?? 0} max={setting.max ?? 100} value={typeof shown === 'number' ? shown : 0} disabled={lock} onChange={onChange} />}
          <NumberInput
            aria-label={reg(setting.name)}
            w={setting.unit === '%' ? 100 : '100%'}
            value={typeof shown === 'number' ? shown : ''}
            min={setting.min ?? undefined}
            max={setting.max ?? undefined}
            suffix={setting.unit ? ` ${reg(setting.unit)}` : undefined}
            disabled={lock}
            allowDecimal={false}
            onChange={(v) => typeof v === 'number' && onChange(v)}
          />
        </Group>
      )}
      {setting.type === 'enum' && (
        <Select aria-label={reg(setting.name)} value={String(shown ?? '')} data={(setting.options ?? []).map((o) => ({ value: o.value, label: reg(o.name) }))} disabled={lock} allowDeselect={false} onChange={(v) => v && onChange(v)} />
      )}
      {setting.type === 'app' && <AppSetting setting={setting} value={String(shown ?? '')} disabled={lock} onChange={onChange} />}
      {setting.type === 'apps' && <AppsSetting setting={setting} value={Array.isArray(shown) ? shown.map(String) : []} disabled={lock} onChange={onChange} />}
      {error && <Text size="xs" c="red">{error}</Text>}
      {unset && (
        <Text size="xs" c="dimmed">
          {t('settings.unsetHint', { value: valueText(setting, shown, t, reg) })}
        </Text>
      )}
    </Stack>
  );
}

/** One app: those the devices have are offered, any other can be typed in. Empty means none. */
function AppSetting({ setting, value, disabled, onChange }: { setting: Setting; value: string; disabled: boolean; onChange: (v: string) => void }) {
  const reg = useRegistryText();
  const known = useKnownApps('android').filter((a) => setting.role !== 'home' || a.home);
  const app = known.find((a) => a.package === value);
  return <AppField aria-label={reg(setting.name)} known={known} value={value} placeholder={setting.none && reg(setting.none)} description={app && nameOf(app)} inputWrapperOrder={['input', 'description']} clearable disabled={disabled} onChange={(v) => onChange(v.trim())} />;
}

/** A list of apps, written the way software groups have them. */
function AppsSetting({ setting, value, disabled, onChange }: { setting: Setting; value: string[]; disabled: boolean; onChange: (v: string[]) => void }) {
  const { t } = useTranslation();
  const reg = useRegistryText();
  const os = setting.os?.[0] ?? 'windows';
  const known = useKnownApps(os);
  const taken = new Set(value.map((v) => v.toLowerCase()));
  const [text, setText] = useState('');
  const [wrong, setWrong] = useState<string>();
  const add = () => {
    const q = text.trim().toLowerCase();
    if (!q) return;
    const id = (known.find((a) => a.package.toLowerCase() === q) ?? known.find((a) => a.label.toLowerCase() === q))?.package ?? text.trim();
    const bad = appRule(os)(id);
    setWrong(bad && problemText(bad));
    if (bad) return;
    setText('');
    if (!taken.has(id.toLowerCase())) onChange([...value, id]);
  };
  const rows = value.map((id) => ({ id, app: known.find((a) => a.package.toLowerCase() === id.toLowerCase()) })).sort((a, b) => (a.app ? nameOf(a.app) : a.id).localeCompare(b.app ? nameOf(b.app) : b.id));
  return (
    <Stack gap="xs">
      {!disabled && (
        <Group gap="xs" align="flex-start" wrap="nowrap">
          <AppField aria-label={reg(setting.name)} known={known} taken={taken} value={text} error={wrong} style={{ flex: 1 }} onChange={(v) => { setWrong(undefined); setText(v); }} />
          <Button variant="light" leftSection={<IconPlus size={14} />} disabled={!text.trim()} onClick={add}>{t('f.addApp')}</Button>
        </Group>
      )}
      {!rows.length && <Text size="sm" c="dimmed">{reg(setting.none ?? '')}</Text>}
      {rows.map(({ id, app }) => (
        <Group key={id} justify="space-between" wrap="nowrap" gap="xs">
          <div style={{ minWidth: 0 }}>
            <Text size="sm">{app ? nameOf(app) : id}</Text>
            {app && <Text size="xs" c="dimmed" style={{ wordBreak: 'break-all' }}>{id}</Text>}
          </div>
          {!disabled && <ActionIcon variant="subtle" color="red" aria-label={`${t('links.remove')}: ${app ? nameOf(app) : id}`} onClick={() => onChange(value.filter((v) => v !== id))}><IconX size={16} /></ActionIcon>}
        </Group>
      ))}
    </Stack>
  );
}

/** Marks a setting that the other kind of policy doesn't have. */
function OnlyIn({ kind }: { kind: string }) {
  const { t } = useTranslation();
  const text = t(kind === 'device' ? 'settings.onlyDevice' : 'settings.onlyChild');
  const Icon = kind === 'device' ? IconDeviceMobileStar : IconUserStar;
  return (
    <KtTip label={text} maw={280}>
      <span role="img" aria-label={text} tabIndex={0} style={{ display: 'inline-flex', verticalAlign: 'middle', marginInlineStart: 4, color: 'var(--mantine-color-grape-text)' }}><Icon size={16} /></span>
    </KtTip>
  );
}

/** A setting's value in words. */
export function valueText(s: Setting | undefined, v: unknown, t: (k: string) => string, reg: (s: string) => string): string {
  if (typeof v === 'boolean') return t(v ? 'settings.on' : 'settings.off');
  const option = s?.options?.find((o) => o.value === v);
  if (option) return reg(option.name);
  if (Array.isArray(v)) return v.length ? v.join(', ') : reg(s?.none ?? '');
  if (s?.type === 'app' && !v) return reg(s.none ?? '');
  return typeof v === 'number' && s?.unit ? `${v} ${reg(s.unit)}` : String(v ?? '');
}

/** The registry default; some settings have one per operating system. */
function defaultFor(s: Setting, os?: string): unknown {
  const d = s.default;
  if (!d || typeof d !== 'object' || Array.isArray(d)) return d;
  const per = d as Record<string, unknown>;
  return per[os ?? 'android'] ?? Object.values(per)[0];
}
