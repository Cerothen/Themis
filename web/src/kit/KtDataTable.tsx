import { ActionIcon, Badge, Button, Card, Center, CloseButton, Group, Loader, Menu, Select, Stack, Text, TextInput } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconDotsVertical, IconDownload, IconFilter } from '@tabler/icons-react';
import { DataTable, type DataTableSortStatus } from 'mantine-datatable';
import { useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Nothing } from '../brand/Brand';
import { downloadCsv } from '../lib/csv';

export interface KtColumn<T> {
  key: string;
  /** Already translated. */
  title: string;
  /** Plain value used for filtering, sorting and CSV. */
  value: (row: T) => string | number | null | undefined;
  render?: (row: T) => ReactNode;
  /** Filter control in the header: free text, or a pick list of the values present. */
  filter?: 'text' | 'select';
  /** What a text filter looks through instead of the value, such as a name with its id. */
  search?: (row: T) => string;
  sortable?: boolean;
  width?: number | string;
  /** What the row of totals under the table shows here, for the rows left by the filters. */
  total?: (rows: T[]) => ReactNode;
  /** Role in the card layout below md; false hides the column there. */
  card?: 'title' | 'badge' | 'kv' | false;
}

export interface KtRowAction<T> {
  label: string;
  icon?: ReactNode;
  color?: string;
  onClick: (row: T) => void;
  hidden?: (row: T) => boolean;
  /** Shown as a button of its own instead of in the ⋯ menu. */
  button?: boolean;
}

export interface KtDataTableProps<T> {
  rows: T[];
  columns: KtColumn<T>[];
  id: (row: T) => string;
  loading?: boolean;
  /** Primary action when a row is clicked or its main button pressed. */
  onOpen?: (row: T) => void;
  openLabel?: string;
  /** More actions in the ⋯ menu. */
  actions?: KtRowAction<T>[];
  /** Selection with a bulk bar. Omit all three to hide selection. */
  onBulkEdit?: (rows: T[]) => void;
  onBulkDelete?: (rows: T[]) => void;
  bulkActions?: { label: string; onClick: (rows: T[]) => void }[];
  /** Report mode: CSV button, no selection. */
  csvName?: string;
  empty?: string;
  /** The column it is sorted by at first, instead of the first one upwards. */
  startSort?: { key: string; direction: 'asc' | 'desc' };
  /** Rows that come before the others however the table is sorted. */
  first?: (row: T) => boolean;
  /** Rows that can't be ticked. */
  fixed?: (row: T) => boolean;
  /** Emphasis for a whole row: bold text, the theme's colour behind it. */
  rowLook?: (row: T) => { bold?: boolean; highlight?: boolean };
}

const cmp = (a: unknown, b: unknown) =>
  typeof a === 'number' && typeof b === 'number' ? a - b : String(a ?? '').localeCompare(String(b ?? ''), undefined, { numeric: true });

/** The one table every list in the app uses. */
export function KtDataTable<T>(p: KtDataTableProps<T>) {
  const { t } = useTranslation();
  const small = useMediaQuery('(max-width: 62em)');
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [sort, setSort] = useState<DataTableSortStatus<T>>({ columnAccessor: p.startSort?.key ?? p.columns[0]?.key ?? '', direction: p.startSort?.direction ?? 'asc' });
  const [selected, setSelected] = useState<T[]>([]);
  const colByKey = useMemo(() => new Map(p.columns.map((c) => [c.key, c])), [p.columns]);

  const rows = useMemo(() => {
    let r = p.rows.filter((row) =>
      Object.entries(filters).every(([k, f]) => {
        const c = colByKey.get(k);
        if (!c || !f) return true;
        const v = String(c.value(row) ?? '');
        return c.filter === 'select' ? v === f : (c.search?.(row) ?? v).toLowerCase().includes(f.toLowerCase());
      }),
    );
    const sc = colByKey.get(String(sort.columnAccessor));
    if (sc) r = [...r].sort((a, b) => (sort.direction === 'asc' ? 1 : -1) * cmp(sc.value(a), sc.value(b)));
    if (p.first) r = [...r.filter(p.first), ...r.filter((x) => !p.first!(x))];
    return r;
  }, [p.rows, filters, sort, colByKey]);

  const look = (row: T) => ({ fontWeight: p.rowLook?.(row).bold ? 700 : undefined });
  const lit = (row: T) => (p.rowLook?.(row).highlight ? 'kt-highlight' : undefined);
  const setFilter = (k: string, v: string) => setFilters((f) => ({ ...f, [k]: v }));
  const active = Object.entries(filters).filter(([, v]) => v);
  const selectable = !p.csvName && (p.onBulkDelete || p.onBulkEdit || p.bulkActions?.length);
  const sel = p.rows.filter((r) => !p.fixed?.(r) && selected.some((s) => p.id(r) === p.id(s)));
  const totals = rows.length > 0 && p.columns.some((c) => c.total);
  const rowActions = (row: T) => {
    const all = (p.actions ?? []).filter((a) => !a.hidden?.(row));
    const acts = all.filter((a) => !a.button);
    return (
      <Group gap={4} wrap="nowrap" justify="flex-end" onClick={(e) => e.stopPropagation()}>
        {p.onOpen && (
          <Button size="compact-sm" variant="light" onClick={() => p.onOpen!(row)}>
            {p.openLabel ?? t('common.open')}
          </Button>
        )}
        {all.filter((a) => a.button).map((a) => <Button key={a.label} size="compact-sm" variant="light" color={a.color} onClick={() => a.onClick(row)}>{a.label}</Button>)}
        {acts.length > 0 && (
          <Menu position="bottom-end" withinPortal>
            <Menu.Target>
              <ActionIcon variant="subtle" aria-label={t('common.moreActions')}>
                <IconDotsVertical size={16} />
              </ActionIcon>
            </Menu.Target>
            <Menu.Dropdown>
              {acts.map((a) => (
                <Menu.Item key={a.label} color={a.color} leftSection={a.icon} onClick={() => a.onClick(row)}>
                  {a.label}
                </Menu.Item>
              ))}
            </Menu.Dropdown>
          </Menu>
        )}
      </Group>
    );
  };

  const filterControl = (c: KtColumn<T>) => {
    if (!c.filter) return undefined;
    if (c.filter === 'select') {
      const opts = [...new Set(p.rows.map((r) => String(c.value(r) ?? '')).filter(Boolean))].sort();
      return (
        <Select size="xs" clearable data={opts} value={filters[c.key] || null} onChange={(v) => setFilter(c.key, v ?? '')} placeholder={c.title} comboboxProps={{ withinPortal: true }} />
      );
    }
    return (
      <TextInput size="xs" value={filters[c.key] ?? ''} onChange={(e) => setFilter(c.key, e.currentTarget.value)} placeholder={c.title} rightSection={filters[c.key] ? <CloseButton size="xs" aria-label={t('common.clear')} onClick={() => setFilter(c.key, '')} /> : null} />
    );
  };

  const chips = active.length > 0 && (
    <Group gap="xs">
      <IconFilter size={14} />
      {active.map(([k, v]) => (
        <Badge key={k} variant="light" rightSection={<CloseButton size={12} aria-label={t('common.clear')} onClick={() => setFilter(k, '')} />}>
          {colByKey.get(k)?.title}: {v}
        </Badge>
      ))}
      <Button size="compact-xs" variant="subtle" onClick={() => setFilters({})}>
        {t('common.clearAll')}
      </Button>
    </Group>
  );

  const bulk = selectable && sel.length > 0 && (
    <Group gap="xs">
      <Text size="sm">{t('common.selected', { count: sel.length })}</Text>
      {p.bulkActions?.map((a) => <Button key={a.label} size="compact-sm" onClick={() => a.onClick(sel)}>{a.label}</Button>)}
      {p.onBulkEdit && (
        <Button size="compact-sm" variant="light" onClick={() => p.onBulkEdit!(sel)}>
          {t('common.edit')}
        </Button>
      )}
      {p.onBulkDelete && (
        <Button size="compact-sm" variant="light" color="red" onClick={() => p.onBulkDelete!(sel)}>
          {t('common.delete')}
        </Button>
      )}
      <Button size="compact-sm" variant="subtle" onClick={() => setSelected([])}>
        {t('common.clearSelection')}
      </Button>
    </Group>
  );

  const csv = p.csvName && (
    <Button size="compact-sm" variant="light" leftSection={<IconDownload size={14} />} onClick={() => downloadCsv(p.csvName!, rows.map((r) => Object.fromEntries(p.columns.map((c) => [c.title, c.value(r) ?? '']))))}>
      {t('common.csv')}
    </Button>
  );

  const toolbar = (chips || bulk || csv) && (
    <Group justify="space-between" mb="xs" wrap="wrap">
      <Group gap="md">
        {bulk}
        {chips}
      </Group>
      {csv}
    </Group>
  );

  if (small) {
    const cols = p.columns.filter((c) => c.card !== false);
    const title = cols.find((c) => c.card === 'title') ?? cols[0];
    const badge = cols.find((c) => c.card === 'badge');
    const kv = cols.filter((c) => c !== title && c !== badge && c.card === 'kv');
    return (
      <Stack gap="xs">
        <Group gap="xs" wrap="wrap">
          {p.columns.filter((c) => c.filter).map((c) => (
            <div key={c.key} style={{ flex: '1 1 140px' }}>{filterControl(c)}</div>
          ))}
        </Group>
        {toolbar}
        {rows.length === 0 && !p.loading && <Nothing>{p.empty ?? t('common.empty')}</Nothing>}
        {rows.length === 0 && p.loading && <Center py="md"><Loader size="sm" /></Center>}
        {rows.map((row) => (
          <Card key={p.id(row)} withBorder padding="sm" onClick={() => p.onOpen?.(row)} className={lit(row)} style={{ cursor: p.onOpen ? 'pointer' : undefined, ...look(row) }}>
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              <Stack gap={2} style={{ minWidth: 0 }}>
                <Text fw={600}>{title.render ? title.render(row) : String(title.value(row) ?? '')}</Text>
                {kv.map((c) => (
                  <Text key={c.key} size="sm" c="dimmed" fw="inherit">
                    {c.title}: {c.render ? c.render(row) : String(c.value(row) ?? '')}
                  </Text>
                ))}
              </Stack>
              <Group gap="xs" wrap="nowrap">
                {badge && (badge.render ? badge.render(row) : <Badge>{String(badge.value(row) ?? '')}</Badge>)}
                {rowActions(row)}
              </Group>
            </Group>
          </Card>
        ))}
        {totals && (
          <Card withBorder padding="sm">
            {[title, ...kv].filter((c) => c.total).map((c) => (
              <Text key={c.key} size={c === title ? undefined : 'sm'} fw={600}>{c === title ? '' : `${c.title}: `}{c.total!(rows)}</Text>
            ))}
          </Card>
        )}
      </Stack>
    );
  }

  return (
    <>
      {toolbar}
      <DataTable<T>
        withTableBorder
        borderRadius="md"
        striped
        highlightOnHover
        minHeight={rows.length ? undefined : 150}
        fetching={p.loading}
        records={rows}
        idAccessor={(r) => p.id(r)}
        customLoader={<Loader size="sm" />}
        emptyState={p.loading ? <span /> : <Nothing>{p.empty ?? t('common.empty')}</Nothing>}
        pinFirstColumn
        pinLastColumn
        rowStyle={p.rowLook && look}
        rowClassName={lit}
        sortStatus={sort}
        onSortStatusChange={setSort}
        selectedRecords={selectable ? sel : undefined}
        onSelectedRecordsChange={selectable ? setSelected : undefined}
        isRecordSelectable={p.fixed && ((r) => !p.fixed!(r))}
        onRowClick={p.onOpen ? ({ record }) => p.onOpen!(record) : undefined}
        columns={[
          ...p.columns.map((c) => ({
            accessor: c.key,
            title: c.title,
            sortable: c.sortable ?? true,
            width: c.width,
            render: c.render ?? ((r: T) => String(c.value(r) ?? '')),
            filter: filterControl(c),
            filtering: !!filters[c.key],
            footer: totals ? c.total?.(rows) : undefined,
          })),
          ...(p.onOpen || (p.actions?.length ?? 0) > 0
            ? [{ accessor: '__actions', title: '', width: 150 + (p.actions ?? []).filter((a) => a.button).length * 90, textAlign: 'right' as const, render: rowActions }]
            : []),
        ]}
      />
    </>
  );
}
