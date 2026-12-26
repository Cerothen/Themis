import { ActionIcon, Badge, Button, Card, Center, Checkbox, CloseButton, Group, Loader, Menu, Pagination, Select, Stack, Text, TextInput, type OptionsFilter } from '@mantine/core';
import { useLocalStorage, useMediaQuery } from '@mantine/hooks';
import { IconDotsVertical, IconDownload, IconFilter } from '@tabler/icons-react';
import { DataTable, type DataTableSortStatus } from 'mantine-datatable';
import { Fragment, useMemo, useState, type ReactNode } from 'react';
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
  /** What is looked through instead of the value, by a text filter or when typing in a pick list, such as a name with its id. */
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
  /** Neighbours in the menu with another group have a line between them. */
  group?: string;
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
  /** Report tables: filters in a row above the table instead of in its header, and pages. */
  report?: boolean;
  /** The column it is sorted by at first, instead of the first one upwards. */
  startSort?: { key: string; direction: 'asc' | 'desc' };
  /** Rows that come before the others however the table is sorted. */
  first?: (row: T) => boolean;
  /** Rows that can't be ticked. */
  fixed?: (row: T) => boolean;
  /** Rows in bold, such as the latest version. */
  bold?: (row: T) => boolean;
}

const cmp = (a: unknown, b: unknown) =>
  typeof a === 'number' && typeof b === 'number' ? a - b : String(a ?? '').localeCompare(String(b ?? ''), undefined, { numeric: true });

/** Rows on a page of a report table; the choice holds for all of them. */
const PAGE_SIZES = [10, 25, 50, 100, 250];

/** The one table every list in the app uses. */
export function KtDataTable<T>(p: KtDataTableProps<T>) {
  const { t } = useTranslation();
  const small = useMediaQuery('(max-width: 62em)');
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [sort, setSort] = useState<DataTableSortStatus<T>>({ columnAccessor: p.startSort?.key ?? p.columns[0]?.key ?? '', direction: p.startSort?.direction ?? 'asc' });
  const [size, setSize] = useLocalStorage({ key: 'report-page-size', defaultValue: 25, getInitialValueInEffect: false });
  const [wanted, setPage] = useState(1);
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

  const pages = Math.max(1, Math.ceil(rows.length / size));
  const page = Math.min(wanted, pages);
  const shown = p.report ? rows.slice((page - 1) * size, page * size) : rows;

  const look = (row: T) => ({ fontWeight: p.bold?.(row) ? 700 : undefined });
  const setFilter = (k: string, v: string) => { setFilters((f) => ({ ...f, [k]: v })); setPage(1); };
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
              {acts.map((a, i) => (
                <Fragment key={a.label}>
                  {i > 0 && a.group !== acts[i - 1].group && <Menu.Divider />}
                  <Menu.Item color={a.color} leftSection={a.icon} onClick={() => a.onClick(row)}>
                    {a.label}
                  </Menu.Item>
                </Fragment>
              ))}
            </Menu.Dropdown>
          </Menu>
        )}
      </Group>
    );
  };

  const filterControl = (c: KtColumn<T>) => {
    if (!c.filter) return undefined;
    const label = p.report ? { label: c.title } : {};
    if (c.filter === 'select') {
      // The chosen value stays on the list when the rows behind it are gone.
      const opts = [...new Set([...p.rows.map((r) => String(c.value(r) ?? '')), filters[c.key] ?? ''])].filter(Boolean).sort(cmp);
      const find: OptionsFilter = ({ options, search }) => {
        const hits = new Set(p.rows.filter((r) => c.search!(r).toLowerCase().includes(search.trim().toLowerCase())).map((r) => String(c.value(r) ?? '')));
        return options.filter((o) => 'value' in o && hits.has(String(o.value)));
      };
      return (
        <Select size="xs" {...label} clearable searchable={!!c.search || opts.length > 10} filter={c.search && find} data={opts} value={filters[c.key] || null} onChange={(v) => setFilter(c.key, v ?? '')} placeholder={p.report ? t('common.all') : c.title} comboboxProps={{ withinPortal: true }} />
      );
    }
    return (
      <TextInput size="xs" {...label} value={filters[c.key] ?? ''} onChange={(e) => setFilter(c.key, e.currentTarget.value)} placeholder={p.report ? t('common.search') : c.title} rightSection={filters[c.key] ? <CloseButton size="xs" aria-label={t('common.clear')} onClick={() => setFilter(c.key, '')} /> : null} />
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
      <Button size="compact-xs" variant="subtle" onClick={() => { setFilters({}); setPage(1); }}>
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

  // A report table has it at the end of its row of filters.
  const csvBelow = p.report && !small && p.columns.some((c) => c.filter) ? null : csv;
  const toolbar = (chips || bulk || csvBelow) && (
    <Group justify="space-between" mb="xs" wrap="wrap">
      <Group gap="md">
        {bulk}
        {chips}
      </Group>
      {csvBelow}
    </Group>
  );

  const filterRow = (small || p.report) && p.columns.some((c) => c.filter) && (
    <Group gap="xs" wrap="wrap" align="flex-end" mb={small ? undefined : 'xs'}>
      {p.columns.filter((c) => c.filter).map((c) => (
        <div key={c.key} style={{ flex: '1 1 140px', maxWidth: small ? undefined : 260 }}>{filterControl(c)}</div>
      ))}
      {!csvBelow && csv && <div style={{ marginInlineStart: 'auto' }}>{csv}</div>}
    </Group>
  );

  const pager = p.report && p.rows.length > 0 && (
    <Group justify="space-between" mt="xs" gap="sm">
      <Group gap="xs">
        <Select size="xs" w={80} aria-label={t('common.perPage')} data={PAGE_SIZES.map(String)} value={String(size)} allowDeselect={false} onChange={(v) => { setSize(Number(v)); setPage(1); }} />
        <Text size="sm" c="dimmed">{t('common.perPage')}</Text>
      </Group>
      <Text size="sm" c="dimmed">{t('common.range', { from: rows.length ? (page - 1) * size + 1 : 0, to: Math.min(page * size, rows.length), total: rows.length })}</Text>
      {pages > 1 && <Pagination size="sm" total={pages} value={page} onChange={setPage} siblings={small ? 0 : 1} getControlProps={(c) => ({ 'aria-label': t(c === 'next' ? 'common.nextPage' : 'common.previousPage') })} />}
    </Group>
  );

  if (small) {
    const cols = p.columns.filter((c) => c.card !== false);
    const title = cols.find((c) => c.card === 'title') ?? cols[0];
    const badge = cols.find((c) => c.card === 'badge');
    const kv = cols.filter((c) => c !== title && c !== badge && c.card === 'kv');
    return (
      <Stack gap="xs">
        {filterRow}
        {toolbar}
        {rows.length === 0 && !p.loading && <Nothing>{p.empty ?? t('common.empty')}</Nothing>}
        {rows.length === 0 && p.loading && <Center py="md"><Loader size="sm" /></Center>}
        {shown.map((row) => (
          <Card key={p.id(row)} withBorder padding="sm" onClick={() => p.onOpen?.(row)} style={{ cursor: p.onOpen ? 'pointer' : undefined, ...look(row) }}>
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              {selectable && !p.fixed?.(row) && (
                <Checkbox aria-label={t('common.select')} checked={sel.some((s) => p.id(s) === p.id(row))} onClick={(e) => e.stopPropagation()}
                  onChange={(e) => setSelected(e.currentTarget.checked ? [...sel, row] : sel.filter((s) => p.id(s) !== p.id(row)))} />
              )}
              <Stack gap={2} style={{ minWidth: 0, flex: 1 }}>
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
        {pager}
      </Stack>
    );
  }

  return (
    <>
      {filterRow}
      {toolbar}
      <DataTable<T>
        withTableBorder
        borderRadius="md"
        striped
        highlightOnHover
        minHeight={rows.length ? undefined : 150}
        fetching={p.loading}
        records={shown}
        idAccessor={(r) => p.id(r)}
        customLoader={<Loader size="sm" />}
        emptyState={p.loading ? <span /> : <Nothing>{p.empty ?? t('common.empty')}</Nothing>}
        pinFirstColumn
        pinLastColumn
        rowStyle={p.bold && look}
        sortStatus={sort}
        onSortStatusChange={(v) => { setSort(v); setPage(1); }}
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
            filter: p.report ? undefined : filterControl(c),
            filtering: !p.report && !!filters[c.key],
            footer: totals ? c.total?.(rows) : undefined,
          })),
          ...(p.onOpen || (p.actions?.length ?? 0) > 0
            ? [{ accessor: '__actions', title: '', width: 150 + (p.actions ?? []).filter((a) => a.button).length * 90, textAlign: 'right' as const, render: rowActions }]
            : []),
        ]}
      />
      {pager}
    </>
  );
}
