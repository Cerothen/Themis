import { ActionIcon, Button, Checkbox, Group, NumberInput, Paper, Select, Stack, Switch, TextInput, type SelectProps } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconPencil, IconPlus, IconTrash } from '@tabler/icons-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { info } from '../../help/help';
import { KtOrderedLinks, type LinkItem, type LinkSection } from '../../kit/KtOrderedLinks';
import { useEditor } from '../../kit/KtEditorStack';
import { useCan } from '../../api/hooks';
import { useProblem } from '../../kit/KtFormState';
import { entityDefs, type FormProps } from '../define';
import type { Option } from '../rest';

export type Row = Record<string, unknown>;

/** The label of a field, with an (i) when the catalogues have a text for it. */
function useLabel() {
  const { i18n } = useTranslation();
  return (id: string, label: string) => (i18n.exists(`info.${id}`) ? info(id, label) : { label });
}

/**
 * Text, number and switch bindings for a draft field. A text info.<field> explains it by itself;
 * `info` names another one.
 */
export function useBind({ d, set, ro }: FormProps, prefix = '') {
  const problem = useProblem();
  const error = (k: string) => problem(prefix + k);
  const named = useLabel();
  return {
    text: (k: string, label: string, extra?: { placeholder?: string }) => (
      <TextInput {...named(k, label)} value={String(d[k] ?? '')} onChange={(e) => set(k, e.currentTarget.value)} disabled={ro} error={error(k)} {...extra} />
    ),
    num: (k: string, label: string, { optional, ...o }: { min?: number; max?: number; step?: number; suffix?: string; optional?: boolean } = {}) => (
      <NumberInput {...named(k, label)} value={optional && d[k] == null ? '' : Number(d[k] ?? 0)} onChange={(v) => set(k, typeof v === 'number' ? v : optional ? undefined : 0)} disabled={ro} error={error(k)} allowDecimal={false} {...o} />
    ),
    bool: (k: string, label: string, description?: string) => <Switch {...named(k, label)} description={description} checked={!!d[k]} onChange={(e) => set(k, e.currentTarget.checked)} disabled={ro} error={error(k)} />,
    check: (k: string, label: string, description?: string) => <Checkbox {...named(k, label)} description={description} checked={!!d[k]} onChange={(e) => set(k, e.currentTarget.checked)} disabled={ro} error={error(k)} />,
    pick: (k: string, label: string, data: SelectProps['data'], o: { clearable?: boolean; info?: string } = {}) => (
      <Select {...named(o.info ?? k, label)} data={data} value={(d[k] as string | null | undefined) ?? (o.clearable ? null : '')} onChange={(v) => set(k, v ?? (o.clearable ? undefined : ''))} disabled={ro} error={error(k)} allowDeselect={!!o.clearable} clearable={o.clearable} searchable />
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
  // The button stays above the list however long it is. A new row comes right below it, or last
  // where the order counts, and is brought into view then.
  const last = useRef<HTMLDivElement>(null);
  const [added, setAdded] = useState(0);
  useEffect(() => { if (added) last.current?.scrollIntoView({ block: 'nearest' }); }, [added]);
  const add = () => {
    onChange(ordered ? [...rows, blank()] : [blank(), ...rows]);
    if (ordered) setAdded((n) => n + 1);
  };
  return (
    <Stack gap="xs">
      <div>
        <Button size="compact-sm" variant="light" leftSection={<IconPlus size={14} />} disabled={ro} onClick={add}>
          {addLabel}
        </Button>
      </div>
      {rows.map((r, i) => (
        <Paper key={i} ref={i === rows.length - 1 ? last : undefined} withBorder p="xs">
          <Group align="flex-start" className="kt-row" wrap="nowrap" gap="xs">
            <Group align="flex-start" className="kt-row" gap="xs" style={{ flex: 1 }}>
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
    </Stack>
  );
}

/**
 * Links to other entities, stored as rows with one id field, in order unless `sorted`.
 * `field` is the id field of a row (e.g. gameId). `kind` names the editor that opens a linked item
 * and makes a new one; for mixed lists `kindOf` splits a value into its kind and id, and `made`
 * turns a new item's id into a value.
 */
export function LinkRows({ rows, onChange, field, options, kind, kindOf, made, actions, ro, sorted, bulk, sections, extra, at, initial }: {
  rows: Row[]; onChange: (r: Row[]) => void; field: string; options: Option[]; kind?: string; kindOf?: (v: string) => [string, string]; made?: (id: string) => string;
  actions?: { value: string; label: string }[]; ro: boolean; sorted?: boolean; bulk?: { label: string; options: Option[] }[]; sections?: LinkSection[]; extra?: (r: Row, set: (k: string, v: unknown) => void) => ReactNode;
  /** A row's path in the form, for its error text. */
  at?: (r: Row, i: number) => string;
  /** What a new item starts with. */
  initial?: Record<string, unknown>;
}) {
  const ed = useEditor();
  const can = useCan();
  const problem = useProblem();
  const byId = new Map(options.map((o) => [o.value, o]));
  const wrong = (r: Row, i: number) => {
    const path = at?.(r, i);
    return path ? problem(path) ?? problem(`${path}.${field}`) ?? problem(`${path}.action`) ?? problem(`${path}.limitMinutes`) : undefined;
  };
  const items: LinkItem[] = rows.map((r, i) => {
    const o = byId.get(String(r[field]));
    return { key: String(r[field]), label: o?.label ?? '…', color: o?.color, hint: o?.hint, mark: o?.mark, below: o?.below, error: wrong(r, i), action: r.action as string | undefined, limitMinutes: r.limitMinutes as number | undefined };
  });
  const open = kindOf ? (key: string) => ed.open(...kindOf(key)) : kind ? (key: string) => ed.open(kind, key) : undefined;
  const def = kind ? entityDefs.get(kind) : undefined;
  return (
    <KtOrderedLinks
      items={items}
      disabled={ro}
      options={options}
      actions={actions}
      sorted={sorted}
      bulk={bulk}
      sections={sections}
      extra={extra && ((key) => {
        const row = rows.find((r) => String(r[field]) === key);
        return row && extra(row, (k, v) => onChange(rows.map((r) => (r === row ? { ...r, [k]: v } : r))));
      })}
      onOpen={open}
      onCreateNew={kind && def && !def.noCreate && can(def.editPerm) ? () => ed.open(kind, null, (id) => onChange([...rows, { [field]: made ? made(id) : id, action: actions?.[0]?.value }]), initial) : undefined}
      onChange={(next) => onChange(next.map((n) => ({ ...(rows.find((r) => String(r[field]) === n.key) ?? {}), [field]: n.key, ...(actions ? { action: n.action ?? actions[0].value } : {}), ...(n.limitMinutes !== undefined ? { limitMinutes: n.limitMinutes } : {}) })))}
    />
  );
}

/** A pick list of one kind of item, with buttons to open the chosen one and to make a new one. */
export function PickLink({ label, explain, value, onChange, options, kind, ro, perm, initial, ...rest }: { label?: string; /** Its text under info in the catalogues. */ explain?: string; value?: string; onChange: (id: string | undefined) => void; options: Option[]; kind: string; ro: boolean; /** Needed to make a new one, where the kind has no list of its own. */ perm?: string; /** What a new item starts with. */ initial?: Record<string, unknown> } & Pick<SelectProps, 'description' | 'error' | 'placeholder' | 'clearable' | 'aria-label'>) {
  const { t } = useTranslation();
  const ed = useEditor();
  const can = useCan();
  const makes = perm ?? entityDefs.get(kind)?.editPerm;
  return (
    <Group gap="xs" align="flex-start" className="kt-row" wrap="nowrap">
      <Select {...(explain && label ? info(explain, label) : { label })} searchable data={options.map((o) => ({ value: o.value, label: o.hint ? `${o.label} (${o.hint})` : o.label }))} value={value ?? null} onChange={(v) => onChange(v ?? undefined)} disabled={ro} style={{ flex: 1 }} {...rest} />
      {value && <ActionIcon variant="default" size="lg" aria-label={t('links.open')} title={t('links.open')} onClick={() => ed.open(kind, value)}><IconPencil size={16} /></ActionIcon>}
      {!ro && makes && can(makes) && <Button variant="light" leftSection={<IconPlus size={14} />} onClick={() => ed.open(kind, null, (id) => onChange(id), initial)}>{t('links.new')}</Button>}
    </Group>
  );
}
