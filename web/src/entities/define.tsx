import { Badge, ColorInput, Group, Loader, Modal, Popover, ScrollArea, SimpleGrid, Stack, Textarea, TextInput, Text, Button } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { IconLock, IconPlus } from '@tabler/icons-react';
import { useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { rules } from '../lib/validate';
import { KtColorDot } from '../kit/KtColorBadge';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable, type KtColumn, type KtRowAction } from '../kit/KtDataTable';
import { KtEditorShell } from '../kit/KtEditorShell';
import { KtFormState, KtFormTabs, useProblem, type FormTab } from '../kit/KtFormState';
import { registerEditor, useEditor, type EditorProps } from '../kit/KtEditorStack';
import { PALETTE } from '../lib/color';
import { useFormat } from '../lib/format';
import { errorText } from '../api/errors';
import { mark, problemsOf, problemText, stillWrong, typedAt, type Marked, type Problem } from '../lib/problems';
import { API, rest, useList, type Ent } from './rest';

export type Draft = Record<string, unknown>;

export interface FormProps {
  d: Draft;
  set: (k: string, v: unknown) => void;
  ro: boolean;
  /** null: a new item. */
  id: string | null;
}

/** Data held next to an item but saved by its own call, such as a child's policy links. */
export interface Related {
  key: string;
  url: (id: string) => string;
  /** Maps the GET body to the draft value. */
  fromServer: (body: Record<string, unknown>) => unknown;
  /** Maps the draft value to the PUT body. */
  toServer: (v: unknown) => unknown;
  empty: unknown;
}

export interface Together {
  /** Translation key (use tk). */
  label: string;
  icon?: ReactNode;
  may: (can: ReturnType<typeof useCan>) => boolean;
  mayRow?: (can: ReturnType<typeof useCan>, r: Ent) => boolean;
  Dialog: ComponentType<{ rows: Ent[]; onClose: () => void }>;
}

export interface EntityDef {
  /** Entity kind for locks and the editor registry, e.g. child. */
  kind: string;
  /** The part of the help about one item, if there is one: file.md#heading. */
  help?: (d: Record<string, unknown>) => string | undefined;
  /** API path under /api/v1, e.g. /children. */
  path: string;
  /** Translation keys (use tk). */
  one: string;
  many: string;
  viewPerm: string;
  editPerm: string;
  columns: (t: (k: string) => string) => KtColumn<Ent>[];
  /** Adds to the rows of the list what another call knows about them; called as a hook. */
  useMore?: () => (r: Ent) => Ent;
  blank: () => Draft;
  /** A short form on one page, with the name first. */
  Form?: ComponentType<FormProps>;
  /** A longer form: the tabs after "General", called as a hook. */
  useTabs?: (p: FormProps) => FormTab[];
  /** More fields on the "General" tab, and their names. */
  General?: ComponentType<FormProps>;
  generalFields?: string[];
  /** What is wrong before anything is sent. */
  check?: (d: Draft) => Problem[];
  /** Lists whose order has no meaning, sorted by a field when the item is opened. */
  sorted?: Record<string, string>;
  /** Buttons on the left of the footer. */
  Footer?: ComponentType<{ id: string; d: Draft }>;
  related?: Related[];
  /** Fields the server sets; left out of PUT/POST bodies. */
  serverKeys?: string[];
  noCreate?: boolean;
  noDelete?: boolean;
  /** Filters passed to the list call. */
  query?: Record<string, string>;
  /** More actions in the row menu; called as a hook. */
  useRowActions?: () => KtRowAction<Ent>[];
  /** What can be done with one item or with all that are ticked, in a dialog. */
  together?: Together[];
  /** Items that can't be deleted. */
  keep?: (r: Ent) => boolean;
}

const same = (r: Ent) => r;

const META_RO = ['id', 'createdAt', 'updatedAt', 'createdBy', 'updatedBy', 'usedBy'];

function NameField({ d, set, ro }: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  return <TextInput label={t('f.name')} value={String(d.name ?? '')} onChange={(e) => set('name', e.currentTarget.value)} disabled={ro} error={problem('name')} maxLength={120} required data-autofocus />;
}

function ColorField({ d, set, ro }: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  return <ColorInput {...info('color', t('f.color'))} value={String(d.color ?? '')} onChange={(v) => set('color', v)} swatches={PALETTE} disabled={ro} error={problem('color')} format="hex" withPicker={false} placeholder={t('f.noColor')} />;
}

function NoteField({ d, set, ro }: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  return <Textarea {...info('note', t('f.note'))} value={String(d.note ?? '')} onChange={(e) => set('note', e.currentTarget.value)} maxLength={4000} disabled={ro} error={problem('note')} autosize minRows={1} maxRows={5} />;
}

const GENERAL = ['name', 'color', 'note'];

/** Name, colour and note on a tab of their own, then the entity's tabs. */
function TabbedForm({ def, p }: { def: EntityDef; p: FormProps }) {
  const { t } = useTranslation();
  const tabs: FormTab[] = [
    { id: 'general', label: t('f.general'), fields: [...GENERAL, ...(def.generalFields ?? [])], content: () => <Stack gap="sm"><NameField {...p} />{def.General && <def.General {...p} />}<ColorField {...p} /><NoteField {...p} /><Details d={p.d} /></Stack> },
    ...def.useTabs!(p),
  ];
  // A new item needs a name first; a saved one is opened for what is in it.
  return <KtFormTabs tabs={tabs} start={p.id ? tabs.slice(1).find((x) => !x.aside)?.id ?? 'general' : 'general'} />;
}

function PlainForm({ def, p }: { def: EntityDef; p: FormProps }) {
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}><NameField {...p} /><ColorField {...p} /></SimpleGrid>
      {def.Form && <def.Form {...p} />}
      <NoteField {...p} />
      <Details d={p.d} />
    </Stack>
  );
}

/** Created/updated line that closes every editor. */
function Details({ d }: { d: Draft }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  if (!d.id) return null;
  return (
    <Text size="xs" c="dimmed" mt="md">
      {t('f.details', { created: fmt.dateTime(d.createdAt as string), updated: fmt.dateTime(d.updatedAt as string) })}
    </Text>
  );
}

/** A refused save of the linked data, with its fields named as in the form. */
class Refused extends Error {
  constructor(public list: Problem[]) {
    super('refused');
  }
}

/** Every entity by its server kind, for names and search. */
export const entityDefs = new Map<string, EntityDef>();

/** Builds the editor for an entity and registers it with the editor stack. Returns hooks for tables. */
type Use = { kind: string; id: string; name: string };
const usesOf = (path: string, id: string) => rest<Use[]>('GET', `${API}${path}/${id}/usage`);

/** How many items use one, as a badge that lists them; each opens. */
function UsedBy({ path, row }: { path: string; row: Ent }) {
  const { t } = useTranslation();
  const ed = useEditor();
  const [open, setOpen] = useState(false);
  const count = row.usedBy?.count ?? 0;
  const q = useQuery({ queryKey: ['usage', path, row.id, row.usedBy], queryFn: () => usesOf(path, row.id), enabled: open });
  if (!count) return <Text size="sm" c="dimmed" span>0</Text>;
  const kinds = [...new Set((q.data ?? []).map((u) => u.kind))];
  return (
    <Popover opened={open} onChange={setOpen} position="bottom-start" withArrow shadow="md" withinPortal>
      <Popover.Target>
        <Badge component="button" type="button" variant="light" style={{ cursor: 'pointer' }} aria-label={t('f.usedByShow', { count, name: row.name })} onClick={(e) => { e.stopPropagation(); setOpen((o) => !o); }}>{count}</Badge>
      </Popover.Target>
      <Popover.Dropdown p="xs" maw="min(360px, 90vw)" onClick={(e) => e.stopPropagation()}>
        {q.isLoading ? <Loader size="sm" /> : q.isError ? <Text size="sm" c="red">{errorText(q.error)}</Text> : (
          <ScrollArea.Autosize mah={300}>
            {kinds.map((k) => {
              const items = q.data!.filter((u) => u.kind === k);
              const d = entityDefs.get(k);
              return (
                <Stack key={k} gap={2} mb={6}>
                  <Text size="xs" c="dimmed">{d ? t(items.length === 1 ? d.one : d.many) : k}</Text>
                  {items.map((u) => (
                    <Button key={u.id} size="compact-sm" variant="subtle" justify="flex-start" disabled={!d} onClick={() => { setOpen(false); ed.open(u.kind, u.id); }}>{u.name}</Button>
                  ))}
                </Stack>
              );
            })}
          </ScrollArea.Autosize>
        )}
      </Popover.Dropdown>
    </Popover>
  );
}

const scoped = (kind: string) => kind === 'child' || kind === 'device';

export function defineEntity(def: EntityDef) {
  entityDefs.set(def.kind, def);
  const invalidate = (qc: ReturnType<typeof useQueryClient>) => qc.invalidateQueries({ queryKey: [def.path] });

  function Editor({ id, onClose, onSaved, initial: given }: EditorProps) {
    const { t } = useTranslation();
    const qc = useQueryClient();
    const can = useCan();
    // Children and devices are the items that somebody can hold a permission for one by one.
    const may = can(def.editPerm, scoped(def.kind) ? id : undefined);
    const loaded = useQuery({
      queryKey: [def.path, 'one', id],
      enabled: !!id,
      gcTime: 0,
      queryFn: async () => {
        const item = await rest<Draft>('GET', `${API}${def.path}/${id}`);
        for (const r of def.related ?? []) item[r.key] = r.fromServer(await rest<Record<string, unknown>>('GET', `${API}${r.url(id!)}`));
        for (const [k, by] of Object.entries(def.sorted ?? {})) item[k] = [...((item[k] as Draft[] | null) ?? [])].sort((a, b) => String(a[by] ?? '').localeCompare(String(b[by] ?? ''), undefined, { numeric: true, sensitivity: 'base' }));
        return item;
      },
    });
    const [d, setD] = useState<Draft | null>(null);
    const initial = useRef('');
    const [start, setStart] = useState<Draft>({});
    const [marked, setMarked] = useState<{ list: Marked[]; refused: number }>({ list: [], refused: 0 });
    useEffect(() => {
      const start = id ? loaded.data : { ...def.blank(), ...Object.fromEntries((def.related ?? []).map((r) => [r.key, r.empty])), ...given };
      if (start && !d) {
        setD(start);
        setStart(start);
        initial.current = JSON.stringify(start);
      }
    }, [loaded.data, id, d]);

    /** Set once a new item exists but its linked data is not saved yet, so a retry does not create it again. */
    const made = useRef<string | null>(null);
    const dirty = !!d && JSON.stringify(d) !== initial.current;
    const save = useMutation({
      mutationFn: async (draft: Draft) => {
        const skip = new Set([...META_RO, ...(def.serverKeys ?? []), ...(def.related ?? []).map((r) => r.key)]);
        const body = Object.fromEntries(Object.entries(draft).filter(([k]) => !skip.has(k)));
        const known = id ?? made.current;
        if (!id && known) await rest('POST', `${API}/locks`, { kind: def.kind, id: known });
        const saved = known ? await rest<Draft>('PUT', `${API}${def.path}/${known}`, body) : await rest<Draft>('POST', `${API}${def.path}`, body);
        const sid = String(saved.id);
        if (!id) made.current = sid;
        if ((def.related ?? []).length) {
          // A new item has no editor lock yet; take one just for the linked data.
          if (!id) await rest('POST', `${API}/locks`, { kind: def.kind, id: sid });
          for (const r of def.related ?? []) {
            await rest('PUT', `${API}${r.url(sid)}`, r.toServer(draft[r.key])).catch((e: unknown) => {
              const list = problemsOf(e, r.key);
              throw list.length ? new Refused(list) : e;
            });
          }
          if (!id) await rest('DELETE', `${API}/locks/${def.kind}/${sid}`);
        }
        return sid;
      },
      onSuccess: (sid) => {
        void invalidate(qc);
        void qc.invalidateQueries({ queryKey: [def.path, 'one'] });
        notifications.show({ message: t('common.saved'), color: 'green' });
        onSaved?.(sid);
        initial.current = JSON.stringify(d);
        onClose();
      },
      onError: (e, draft) => {
        const list = e instanceof Refused ? e.list : problemsOf(e);
        if (list.length) refuse(draft, list);
        else notifications.show({ message: errorText(e), color: 'red' });
      },
    });
    /** Marks the fields and says in words what is missing; nothing is sent or lost. */
    const refuse = (draft: Draft, list: Problem[]) => {
      setMarked((m) => ({ list: mark(draft, list), refused: m.refused + 1 }));
      const lines = [...new Set(list.map((p) => {
        const row = /\[(\d+)\]/.exec(p.path);
        return row ? `${t('editor.row', { n: Number(row[1]) + 1 })}: ${problemText(p.code)}` : problemText(p.code);
      }))];
      notifications.show({ title: t('editor.notSaved'), message: <>{lines.slice(0, 5).map((l) => <div key={l}>{l}</div>)}</>, color: 'red', autoClose: 10_000 });
    };
    const found = (draft: Draft): Problem[] => [...(rules.color(String(draft.color ?? '')) ? [{ path: 'color', code: 'color' }] : []), ...(def.check?.(draft) ?? [])];
    /** After leaving a field: what was typed wrongly shows at once, what is still empty only when saving. */
    const look = () => {
      if (!d) return;
      const list = mark(d, found(d).filter((p) => typedAt(d, p.path)));
      if (list.length) setMarked((m) => ({ ...m, list: [...stillWrong(d, m.list).filter((x) => !list.some((y) => y.path === x.path)), ...list] }));
    };
    const trySave = () => {
      if (!d) return;
      const list = [...(String(d.name ?? '').trim() ? [] : [{ path: 'name', code: 'name' }]), ...found(d)];
      if (list.length) refuse(d, list);
      else save.mutate(d);
    };

    const set = (k: string, v: unknown) => setD((x) => (x ? { ...x, [k]: v } : x));
    const title = d?.name ? String(d.name) : id ? '…' : t('f.newItem', { what: t(def.one) });
    const problems = useMemo(() => (d ? stillWrong(d, marked.list) : []), [d, marked]);
    return (
      <KtEditorShell kind={def.kind} id={id} help={d ? def.help?.(d) : undefined} title={title} dirty={dirty} saving={save.isPending} onSave={trySave} onClose={onClose} canSave={!!d && may} mayEdit={may}
        extraFooter={id && d && def.Footer && <def.Footer id={id} d={d} />}>
        {(lockRO) => {
          const ro = lockRO || !may;
          // What is open stays open when a later refresh fails.
          if (loaded.error && !d) return <Text c="red">{errorText(loaded.error)}</Text>;
          if (!d) return null;
          const p: FormProps = { d, set, ro, id };
          return <KtFormState value={{ d, start, problems, refused: marked.refused }}><div onBlur={ro ? undefined : look}>{def.useTabs ? <TabbedForm def={def} p={p} /> : <PlainForm def={def} p={p} />}</div></KtFormState>;
        }}
      </KtEditorShell>
    );
  }
  registerEditor(def.kind, Editor);

  const useMore = def.useMore ?? (() => same);
  const useRowActions = def.useRowActions ?? (() => []);

  /** The list tab for this entity. */
  function Tab({ query, extra, filter, actions = [], fixed }: { query?: Record<string, string>; extra?: ReactNode; filter?: (r: Ent) => boolean; actions?: KtRowAction<Ent>[]; /** Always the same items: none added, deleted or changed in bulk. */ fixed?: boolean }) {
    const { t } = useTranslation();
    const can = useCan();
    const confirm = useConfirm();
    const ed = useEditor();
    const qc = useQueryClient();
    const fmt = useFormat();
    const list = useList<Ent>(def.path, { ...def.query, ...query });
    const more = useMore();
    const rowActions = useRowActions();
    const rows = useMemo(() => (list.data ?? []).filter((r) => !filter || filter(r)).map(more), [list.data, filter, more]);
    const locks = useQuery({ queryKey: ['locks', def.kind], queryFn: () => rest<Schemas['LockInfo'][] | null>('GET', `${API}/locks?kind=${def.kind}`) }).data;
    const [bulkColor, setBulkColor] = useState<{ ids: string[]; color: string } | null>(null);
    const [doing, setDoing] = useState<{ what: Together; rows: Ent[] } | null>(null);
    const together = (def.together ?? []).filter((x) => x.may(can));
    const canEdit = can(def.editPerm);
    const mayEdit = (r: Ent) => can(def.editPerm, scoped(def.kind) ? r.id : undefined);
    const cols = useMemo<KtColumn<Ent>[]>(() => {
      const name: KtColumn<Ent> = {
        key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (r) => r.name,
        render: (r) => (
          <Group gap={6} wrap="nowrap">
            <KtColorDot color={r.color} />
            <span>{r.name}</span>
          </Group>
        ),
      };
      const used: KtColumn<Ent> = { key: 'usedBy', title: t('f.usedBy'), card: 'kv', value: (r) => r.usedBy?.count ?? 0, render: (r) => <UsedBy path={def.path} row={r} /> };
      const upd: KtColumn<Ent> = { key: 'updatedAt', title: t('f.updated'), card: false, value: (r) => r.updatedAt ?? '', render: (r) => fmt.dateTime(r.updatedAt) };
      const by = new Map((locks ?? []).map((l) => [l.entityId, l.userName]));
      const locked: KtColumn<Ent> = { key: 'lockedBy', title: t('f.lockedBy'), card: 'kv', value: (r) => by.get(r.id) ?? '', render: (r) => by.has(r.id) && <Group gap={4} wrap="nowrap"><IconLock size={14} />{by.get(r.id)}</Group> };
      return [name, ...def.columns(t), used, ...(by.size ? [locked] : []), upd];
    }, [t, fmt, locks]);

    const remove = async (rows: Ent[]) => {
      const uses = (await Promise.all(rows.map((r) => usesOf(def.path, r.id).catch(() => [])))).flat();
      const ok = await confirm({
        title: t('f.deleteTitle', { count: rows.length, what: t(rows.length === 1 ? def.one : def.many) }),
        body: rows.length === 1 ? rows[0].name : rows.map((r) => r.name).join(', '),
        list: uses.length ? uses.map((u) => ({ id: u.kind + u.id, label: `${u.name} (${entityDefs.has(u.kind) ? t(entityDefs.get(u.kind)!.one) : u.kind})` })) : undefined,
        listTitle: t('f.removedFrom'),
        confirmLabel: t('common.delete'),
        danger: true,
      });
      if (!ok) return;
      try {
        for (const r of rows) await rest('DELETE', `${API}${def.path}/${r.id}`);
        notifications.show({ message: t('f.deleted'), color: 'green' });
      } catch (e) {
        notifications.show({ message: errorText(e), color: 'red' });
      }
      void invalidate(qc);
    };

    const applyColor = async () => {
      if (!bulkColor) return;
      try {
        await rest('PATCH', `${API}${def.path}?ids=${bulkColor.ids.join(',')}`, { color: bulkColor.color });
      } catch (e) {
        notifications.show({ message: errorText(e), color: 'red' });
      }
      setBulkColor(null);
      void invalidate(qc);
    };

    return (
      <Stack>
        <Group justify="space-between">
          <div>{extra}</div>
          {!def.noCreate && !fixed && canEdit && (
            <Button leftSection={<IconPlus size={16} />} onClick={() => ed.open(def.kind, null)}>
              {t('f.new', { what: t(def.one) })}
            </Button>
          )}
        </Group>
        <KtDataTable
          rows={rows}
          loading={list.isLoading}
          id={(r) => r.id}
          columns={cols}
          onOpen={(r) => ed.open(def.kind, r.id)}
          openLabel={canEdit ? t('common.edit') : t('common.open')}
          actions={[...actions, ...rowActions, ...together.map((x) => ({ group: 'together', label: t(x.label), icon: x.icon, hidden: (r: Ent) => !!x.mayRow && !x.mayRow(can, r), onClick: (r: Ent) => setDoing({ what: x, rows: [r] }) })), ...(def.noDelete || fixed || !canEdit ? [] : [{ label: t('common.delete'), color: 'red', hidden: (r: Ent) => !mayEdit(r) || !!def.keep?.(r), onClick: (r: Ent) => void remove([r]) }])]}
          bulkActions={together.map((x) => ({ label: t(x.label), onClick: (rows: Ent[]) => setDoing({ what: x, rows }) }))}
          onBulkEdit={canEdit && !fixed ? (rows) => setBulkColor({ ids: rows.map((r) => r.id), color: '' }) : undefined}
          onBulkDelete={canEdit && !fixed && !def.noDelete ? (rows) => void remove(rows) : undefined}
        />
        {doing && <doing.what.Dialog rows={doing.rows} onClose={() => setDoing(null)} />}
        <Modal opened={!!bulkColor} onClose={() => setBulkColor(null)} title={t('f.bulkColor')}>
          <Stack>
            <ColorInput label={t('f.color')} value={bulkColor?.color ?? ''} onChange={(v) => setBulkColor((b) => b && { ...b, color: v })} swatches={PALETTE} withPicker={false} format="hex" />
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setBulkColor(null)}>{t('common.cancel')}</Button>
              <Button onClick={() => void applyColor()}>{t('common.save')}</Button>
            </Group>
          </Stack>
        </Modal>
      </Stack>
    );
  }
  return { def, Tab };
}
