import { Fieldset, NumberInput, Select, Stack, Switch, TagsInput } from '@mantine/core';
import type { Schemas } from '../api/client';

export type SettingField = Schemas['SettingField'];
export type GameSettings = Record<string, unknown>;

/** Fills in each field's default where a value is missing. */
export function withDefaults(schema: SettingField[], value: GameSettings | null | undefined): GameSettings {
  const out: GameSettings = {};
  for (const f of schema) out[f.key] = value?.[f.key] ?? f.defaultValue;
  return out;
}

/**
 * Renders the host settings every custom game has (minSecondsPerPuzzle) and the game's own
 * settingsSchema from its manifest: BOOLEAN, INT_RANGE, FLOAT_RANGE, ENUM_SELECT, STRING_LIST.
 */
export function DynamicGameSettingsForm({
  schema,
  value,
  onChange,
  minSeconds,
  onMinSeconds,
  disabled,
}: {
  schema: SettingField[];
  value: GameSettings;
  onChange: (v: GameSettings) => void;
  minSeconds?: number;
  onMinSeconds?: (n: number) => void;
  disabled?: boolean;
}) {
  const set = (k: string, v: unknown) => onChange({ ...value, [k]: v });
  return (
    <Stack gap="sm">
      {onMinSeconds && (
        <Fieldset legend="Host settings" disabled={disabled}>
          <NumberInput
            label="Seconds before a solved puzzle earns time"
            description="Puzzles solved faster than this after loading earn nothing. The game never decides the reward."
            min={3}
            max={600}
            value={minSeconds ?? 10}
            onChange={(n) => onMinSeconds(typeof n === 'number' ? n : 10)}
            w={320}
          />
        </Fieldset>
      )}
      {schema.length > 0 && (
        <Fieldset legend="Game settings" disabled={disabled}>
          <Stack gap="sm">
            {schema.map((f) => {
              const v = value[f.key] ?? f.defaultValue;
              const common = { label: f.label, description: f.description, key: f.key };
              switch (f.type) {
                case 'BOOLEAN':
                  return <Switch {...common} checked={!!v} onChange={(e) => set(f.key, e.currentTarget.checked)} />;
                case 'INT_RANGE':
                case 'FLOAT_RANGE':
                  return (
                    <NumberInput
                      {...common}
                      w={320}
                      min={f.min ?? undefined}
                      max={f.max ?? undefined}
                      step={f.step ?? (f.type === 'INT_RANGE' ? 1 : undefined)}
                      allowDecimal={f.type === 'FLOAT_RANGE'}
                      clampBehavior="strict"
                      value={typeof v === 'number' ? v : undefined}
                      onChange={(n) => typeof n === 'number' && set(f.key, n)}
                    />
                  );
                case 'ENUM_SELECT':
                  return (
                    <Select
                      {...common}
                      w={320}
                      allowDeselect={false}
                      data={(f.options ?? []).map((o) => ({ value: o.value, label: o.label || o.value }))}
                      value={typeof v === 'string' ? v : null}
                      onChange={(s) => s && set(f.key, s)}
                    />
                  );
                case 'STRING_LIST':
                  return (
                    <TagsInput
                      {...common}
                      maxTags={200}
                      clearable
                      value={Array.isArray(v) ? (v as string[]) : []}
                      onChange={(list) => set(f.key, list.map((s) => s.trim().slice(0, 100)).filter(Boolean))}
                    />
                  );
                default:
                  return null;
              }
            })}
          </Stack>
        </Fieldset>
      )}
    </Stack>
  );
}
