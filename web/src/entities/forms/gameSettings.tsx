import { NumberInput, Select, Slider, Stack, Switch, TagsInput, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../../api/client';
import { KtFieldset } from '../../kit/KtFieldset';

type Field = Schemas['GamesSettingField'];
type Values = Record<string, unknown>;

function Input({ f, value, onChange, ro }: { f: Field; value: unknown; onChange: (v: unknown) => void; ro?: boolean }) {
  const common = { label: f.label, description: f.description, disabled: ro };
  switch (f.type) {
    case 'BOOLEAN':
      return <Switch {...common} checked={!!value} onChange={(e) => onChange(e.currentTarget.checked)} />;
    case 'ENUM_SELECT':
      return <Select {...common} data={f.options ?? []} value={String(value ?? '')} allowDeselect={false} onChange={onChange} />;
    case 'STRING_LIST':
      return <TagsInput {...common} value={(value as string[] | null) ?? []} onChange={onChange} />;
    default: {
      const whole = f.type === 'INT_RANGE';
      const step = f.step ?? (whole ? 1 : 0.1);
      if (f.min === undefined || f.max === undefined)
        return <NumberInput {...common} allowDecimal={!whole} min={f.min} max={f.max} step={step} value={Number(value ?? 0)} onChange={(v) => typeof v === 'number' && onChange(v)} />;
      return (
        <div>
          <Text size="sm" fw={500}>{f.label}: {String(value)}</Text>
          {f.description && <Text size="xs" c="dimmed">{f.description}</Text>}
          <Slider disabled={ro} min={f.min} max={f.max} step={step} value={Number(value ?? f.min)} onChange={onChange} label={null} aria-label={f.label} mt={4} />
        </div>
      );
    }
  }
}

/** The options a custom game offers, drawn from its own manifest (docs/spec/custom-games.md). */
export function GameSettings({ schema, values, onChange, ro }: { schema: Field[]; values: Values; onChange: (v: Values) => void; ro?: boolean }) {
  const { t } = useTranslation();
  if (!schema.length) return <Text size="xs" c="dimmed">{t('cg.noSettings')}</Text>;
  return (
    <KtFieldset legend={t('cg.settings')}>
      <Stack>
        {schema.map((f) => <Input key={f.key} f={f} ro={ro} value={values[f.key] ?? f.defaultValue} onChange={(v) => onChange({ ...values, [f.key]: v })} />)}
      </Stack>
    </KtFieldset>
  );
}
