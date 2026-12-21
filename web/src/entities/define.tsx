import { ColorInput, Group, Modal, Stack, Textarea, TextInput, Text, Button } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { IconPlus } from '@tabler/icons-react';
import type { TFunction } from 'i18next';
import { useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan } from '../api/hooks';
import { KtColorDot } from '../kit/KtColorBadge';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable, type KtColumn } from '../kit/KtDataTable';
import { KtEditorShell } from '../kit/KtEditorShell';
import { registerEditor, useEditor, type EditorProps } from '../kit/KtEditorStack';
import { PALETTE } from '../lib/color';
import { useFormat } from '../lib/format';
import { ApiError } from '../api/errors';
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

export interface EntityDef {
  /** Entity kind for locks and the editor registry, e.g. child. */
  kind: string;
  /** API path under /api/v1, e.g. /children. */
  path: string;
  /** Translation keys (use tk). */
  one: string;
  many: string;
  viewPerm: string;
  editPerm: string;
  columns: (t: (k: string) => string) => KtColumn<Ent>[];
  blank: () => Draft;
  Form: ComponentType<FormProps>;
  related?: Related[];
  /** Fields the server sets; left out of PUT/POST bodies. */
  serverKeys?: string[];
  noCreate?: boolean;
  noDelete?: boolean;
  /** Filters passed to the list call. */
  query?: Record<string, string>;
  /** Title of the editor for an existing item. */
  noMeta?: boolean;
}

const META_RO = ['id', 'createdAt', 'updatedAt', 'createdBy', 'updatedBy', 'usedBy'];

/** Name, colour and note: every editor starts with them. */
function MetaFields({ d, set, ro }: FormProps) {
  const { t } = useTranslation();
  return (
    <Stack gap="sm" mb="md">
      <TextInput label={t('f.name')} value={String(d.name ?? '')} onChange={(e) => set('name', e.currentTarget.value)} disabled={ro} required data-autofocus />
      <ColorInput label={t('f.color')} value={String(d.color ?? '')} onChange={(v) => set('color', v)} swatches={PALETTE} disabled={ro} format="hex" withPicker={false} placeholder={t('f.noColor')} />
      <Textarea label={t('f.note')} value={String(d.note ?? '')} onChange={(e) => set('note', e.currentTarget.value)} disabled={ro} autosize minRows={1} maxRows={5} />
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

function errText(t: TFunction, e: unknown) {
  return e instanceof ApiError ? t(`errors.${e.code}`, { defaultValue: e.message }) : t('errors.unknown');
}

/** Builds the editor for an entity and registers it with the editor stack. Returns hooks for tables. */
export function defineEntity(def: EntityDef) {
  const invalidate = (qc: ReturnType<typeof useQueryClient>) => qc.invalidateQueries({ queryKey: [def.path] });

  function Editor({ id, onClose, onSaved }: EditorProps) {
    const { t } = useTranslation();
    const qc = useQueryClient();
    const can = useCan();
    const loaded = useQuery({
      queryKey: [def.path, 'one', id],
      enabled: !!id,
      gcTime: 0,
      queryFn: async () => {
        const item = await rest<Draft>('GET', `${API}${def.path}/${id}`);
        for (const r of def.related ?? []) item[r.key] = r.fromServer(await rest<Record<string, unknown>>('GET', `${API}${r.url(id!)}`));
        return item;
      },
    });
    const [d, setD] = useState<Draft | null>(null);
    const initial = useRef('');
    useEffect(() => {
      const start = id ? loaded.data : { ...def.blank(), ...Object.fromEntries((def.related ?? []).map((r) => [r.key, r.empty])) };
      if (start && !d) {
        setD(start);
        initial.current = JSON.stringify(start);
      }
    }, [loaded.data, id, d]);

    const dirty = !!d && JSON.stringify(d) !== initial.current;
    const save = useMutation({
      mutationFn: async (draft: Draft) => {
        const skip = new Set([...META_RO, ...(def.serverKeys ?? []), ...(def.related ?? []).map((r) => r.key)]);
        const body = Object.fromEntries(Object.entries(draft).filter(([k]) => !skip.has(k)));
        const saved = id ? await rest<Draft>('PUT', `${API}${def.path}/${id}`, body) : await rest<Draft>('POST', `${API}${def.path}`, body);
        const sid = String(saved.id);
        if ((def.related ?? []).length) {
          // A new item has no editor lock yet; take one just for the linked data.
          if (!id) await rest('POST', `${API}/locks`, { kind: def.kind, id: sid });
          for (const r of def.related ?? []) await rest('PUT', `${API}${r.url(sid)}`, r.toServer(draft[r.key]));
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
      onError: (e) => notifications.show({ message: errText(t, e), color: 'red' }),
    });

    const set = (k: string, v: unknown) => setD((x) => (x ? { ...x, [k]: v } : x));
    const title = d?.name ? String(d.name) : id ? '…' : t('f.newItem', { what: t(def.one) });
    return (
      <KtEditorShell kind={def.kind} id={id} title={title} dirty={dirty} saving={save.isPending} onSave={() => d && save.mutate(d)} onClose={onClose} canSave={!!d && !!String(d.name ?? '').trim() && can(def.editPerm)}>
        {(lockRO) => {
          const ro = lockRO || !can(def.editPerm);
          if (loaded.error) return <Text c="red">{errText(t, loaded.error)}</Text>;
          if (!d) return null;
          const p: FormProps = { d, set, ro, id };
          return (
            <>
              {!def.noMeta && <MetaFields {...p} />}
              <def.Form {...p} />
              <Details d={d} />
            </>
          );
        }}
      </KtEditorShell>
    );
  }
  registerEditor(def.kind, Editor);

  /** The list tab for this entity. */
  function Tab({ query, extra, filter }: { query?: Record<string, string>; extra?: ReactNode; filter?: (r: Ent) => boolean }) {
    const { t } = useTranslation();
    const can = useCan();
    const confirm = useConfirm();
    const ed = useEditor();
    const qc = useQueryClient();
    const fmt = useFormat();
    const list = useList<Ent>(def.path, { ...def.query, ...query });
    const [bulkColor, setBulkColor] = useState<{ ids: string[]; color: string } | null>(null);
    const canEdit = can(def.editPerm);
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
      const used: KtColumn<Ent> = { key: 'usedBy', title: t('f.usedBy'), card: 'kv', value: (r) => r.usedBy?.count ?? 0 };
      const upd: KtColumn<Ent> = { key: 'updatedAt', title: t('f.updated'), card: false, value: (r) => r.updatedAt ?? '', render: (r) => fmt.dateTime(r.updatedAt) };
      return [name, ...def.columns(t), used, upd];
    }, [t, fmt]);

    const remove = async (rows: Ent[]) => {
      const uses = (await Promise.all(rows.map((r) => rest<{ kind: string; id: string; name: string }[]>('GET', `${API}${def.path}/${r.id}/usage`).catch(() => [])))).flat();
      const ok = await confirm({
        title: t('f.deleteTitle', { count: rows.length, what: t(rows.length === 1 ? def.one : def.many) }),
        body: rows.length === 1 ? rows[0].name : rows.map((r) => r.name).join(', '),
        list: uses.length ? uses.map((u) => ({ id: u.kind + u.id, label: `${u.name} (${u.kind})` })) : undefined,
        listTitle: t('f.removedFrom'),
        confirmLabel: t('common.delete'),
        danger: true,
      });
      if (!ok) return;
      try {
        for (const r of rows) await rest('DELETE', `${API}${def.path}/${r.id}`);
        notifications.show({ message: t('f.deleted'), color: 'green' });
      } catch (e) {
        notifications.show({ message: errText(t, e), color: 'red' });
      }
      void invalidate(qc);
    };

    const applyColor = async () => {
      if (!bulkColor) return;
      try {
        await rest('PATCH', `${API}${def.path}?ids=${bulkColor.ids.join(',')}`, { color: bulkColor.color });
      } catch (e) {
        notifications.show({ message: errText(t, e), color: 'red' });
      }
      setBulkColor(null);
      void invalidate(qc);
    };

    return (
      <Stack>
        <Group justify="space-between">
          <div>{extra}</div>
          {!def.noCreate && canEdit && (
            <Button leftSection={<IconPlus size={16} />} onClick={() => ed.open(def.kind, null)}>
              {t('f.new', { what: t(def.one) })}
            </Button>
          )}
        </Group>
        <KtDataTable
          rows={filter ? (list.data ?? []).filter(filter) : (list.data ?? [])}
          loading={list.isLoading}
          id={(r) => r.id}
          columns={cols}
          onOpen={(r) => ed.open(def.kind, r.id)}
          openLabel={canEdit ? t('common.edit') : t('common.open')}
          actions={def.noDelete || !canEdit ? undefined : [{ label: t('common.delete'), color: 'red', onClick: (r) => void remove([r]) }]}
          onBulkEdit={canEdit ? (rows) => setBulkColor({ ids: rows.map((r) => r.id), color: '' }) : undefined}
          onBulkDelete={canEdit && !def.noDelete ? (rows) => void remove(rows) : undefined}
        />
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
