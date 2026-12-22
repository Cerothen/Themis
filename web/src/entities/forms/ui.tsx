import { ActionIcon, Button, Group, NumberInput, Paper, Select, Stack, Switch, TextInput, type SelectProps } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconPlus, IconTrash } from '@tabler/icons-react';
import { type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { KtOrderedLinks, type LinkItem } from '../../kit/KtOrderedLinks';
import { useEditor } from '../../kit/KtEditorStack';
import type { FormProps } from '../define';
import type { Option } from '../rest';

export type Row = Record<string, unknown>;

/** Text, number and switch bindings for a draft field. */
export function useBind({ d, set, ro }: FormProps) {
  return {
    text: (k: string, label: string, extra?: { placeholder?: string }) => (
      <TextInput label={label} value={String(d[k] ?? '')} onChange={(e) => set(k, e.currentTarget.value)} disabled={ro} {...extra} />
    ),
    num: (k: string, label: string, { optional, ...o }: { min?: number; max?: number; step?: number; suffix?: string; optional?: boolean } = {}) => (
      <NumberInput label={label} value={optional && d[k] == null ? '' : Number(d[k] ?? 0)} onChange={(v) => set(k, typeof v === 'number' ? v : optional ? undefined : 0)} disabled={ro} allowDecimal={false} {...o} />
    ),
    bool: (k: string, label: string, description?: string) => <Switch label={label} description={description} checked={!!d[k]} onChange={(e) => set(k, e.currentTarget.checked)} disabled={ro} />,
    pick: (k: string, label: string, data: SelectProps['data'], o: { clearable?: boolean } = {}) => (
      <Select label={label} data={data} value={(d[k] as string | null | undefined) ?? (o.clearable ? null : '')} onChange={(v) => set(k, v ?? (o.clearable ? undefined : ''))} disabled={ro} allowDeselect={!!o.clearable} clearable={o.clearable} searchable />
    ),
  };
}

/** Rows the person can add and remove, each drawn by `render`. */
export function RowList({ rows, onChange, render, blank, addLabel, ro, ordered }: { rows: Row[]; onChange: (r: Row[]) => void; render: (r: Row, set: (k: string, v: unknown) => void, i: number) => ReactNode; blank: () => Row; addLabel: string; ro: boolean; ordered?: boolean }) {
  const { t } = useTranslation();
  const move = (i: number, to: number) => {
    const n = [...rows];
    [n[i], n[to]] = [n[to], n[i]];
    onChange(n);
  };
  return (
    <Stack gap="xs">
      {rows.map((r, i) => (
        <Paper key={i} withBorder p="xs">
          <Group align="flex-end" wrap="nowrap" gap="xs">
            <Group align="flex-end" gap="xs" style={{ flex: 1 }}>
              {render(r, (k, v) => onChange(rows.map((x, j) => (j === i ? { ...x, [k]: v } : x))), i)}
            </Group>
            {ordered && (
              <>
                <ActionIcon variant="subtle" disabled={ro || i === 0} onClick={() => move(i, i - 1)} aria-label={t('links.up')}><IconArrowUp size={16} /></ActionIcon>
                <ActionIcon variant="subtle" disabled={ro || i === rows.length - 1} onClick={() => move(i, i + 1)} aria-label={t('links.down')}><IconArrowDown size={16} /></ActionIcon>
              </>
            )}
            <ActionIcon variant="subtle" color="red" disabled={ro} onClick={() => onChange(rows.filter((_, j) => j !== i))} aria-label={t('links.remove')}>
              <IconTrash size={16} />
            </ActionIcon>
          </Group>
        </Paper>
      ))}
      <div>
        <Button size="compact-sm" variant="light" leftSection={<IconPlus size={14} />} disabled={ro} onClick={() => onChange([...rows, blank()])}>
          {addLabel}
        </Button>
      </div>
    </Stack>
  );
}

/**
 * Ordered links to other entities, stored as rows with one id field.
 * `key` is the id field of a row (e.g. gameId); `kindOf` names the editor to open for "Create new".
 */
export function LinkRows({ rows, onChange, field, options, kind, actions, ro }: { rows: Row[]; onChange: (r: Row[]) => void; field: string; options: Option[]; kind?: string; actions?: { value: string; label: string }[]; ro: boolean }) {
  const ed = useEditor();
  const byId = new Map(options.map((o) => [o.value, o]));
  const items: LinkItem[] = rows.map((r) => ({ key: String(r[field]), label: byId.get(String(r[field]))?.label ?? '…', color: byId.get(String(r[field]))?.color, action: r.action as string | undefined, limitMinutes: r.limitMinutes as number | undefined }));
  return (
    <KtOrderedLinks
      items={items}
      disabled={ro}
      options={options}
      actions={actions}
      onOpen={kind ? (key) => ed.open(kind, key) : undefined}
      onCreateNew={kind ? () => ed.open(kind, null, (id) => onChange([...rows, { [field]: id, action: actions?.[0]?.value }])) : undefined}
      onChange={(next) => onChange(next.map((n) => ({ ...(rows.find((r) => String(r[field]) === n.key) ?? {}), [field]: n.key, ...(actions ? { action: n.action ?? actions[0].value } : {}), ...(n.limitMinutes !== undefined ? { limitMinutes: n.limitMinutes } : {}) })))}
    />
  );
}
