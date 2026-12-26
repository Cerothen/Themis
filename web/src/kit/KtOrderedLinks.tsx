import { closestCenter, DndContext, KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors, type DragEndEvent } from '@dnd-kit/core';
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { ActionIcon, Badge, Button, Group, Menu, NumberInput, Paper, SegmentedControl, Text, TextInput } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconChevronDown, IconGripVertical, IconPlus, IconX } from '@tabler/icons-react';
import { Fragment, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { KtColorDot } from './KtColorBadge';

export const byName = (a: string, b: string) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' });

export interface LinkItem {
  /** Id of the linked thing. */
  key: string;
  label: string;
  color?: string;
  action?: string;
  limitMinutes?: number;
  /** A few words that tell items apart, such as the operating system. */
  hint?: string;
  /** Something to notice about it, beside the name. */
  mark?: ReactNode;
  /** A line under the name. */
  below?: string;
  error?: string;
}

export interface LinkOption {
  value: string;
  label: string;
  color?: string;
  hint?: string;
}

/** A part of a list with a title of its own; one "Link" menu adds to all of them. */
export interface LinkSection {
  title: string;
  /** Below the title. */
  hint?: string;
  /** The order means nothing in this part. */
  sorted?: boolean;
  has: (key: string) => boolean;
}

/**
 * An ordered list of linked items: drag (mouse, touch or keyboard) or use the arrows,
 * a position badge shows the order, and first match wins. Optional per-item action
 * (Allow / Deny / Limit) and a "Link ▾" menu with "Create new...". With `sorted` the order means
 * nothing: the list is alphabetical and has no drag handles, numbers or arrows. `bulk` adds a
 * button for each set of options to link at once, and one that unlinks everything.
 * `sections` splits the list into parts, each with its own order.
 */
export function KtOrderedLinks({
  items,
  onChange,
  options,
  actions,
  onCreateNew,
  onOpen,
  disabled,
  sorted,
  bulk,
  sections,
  extra,
}: {
  items: LinkItem[];
  onChange: (next: LinkItem[]) => void;
  /** Things that can still be linked (already linked ones are hidden). */
  options: LinkOption[];
  actions?: { value: string; label: string }[];
  onCreateNew?: () => void;
  onOpen?: (key: string) => void;
  disabled?: boolean;
  sorted?: boolean;
  bulk?: { label: string; options: LinkOption[] }[];
  sections?: LinkSection[];
  /** More fields in a row, before its buttons. */
  extra?: (key: string) => ReactNode;
}) {
  const { t } = useTranslation();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const linked = (o: LinkOption): LinkItem => ({ key: o.value, label: o.label, color: o.color, hint: o.hint, action: actions?.[0]?.value });
  const parts = sections ?? [{ title: '', sorted, has: () => true }];
  // Moving inside a part leaves the others as they are; the parts are saved one after the other.
  const move = (s: LinkSection, from: number, to: number) => onChange(parts.flatMap((x) => {
    const own = items.filter((i) => x.has(i.key));
    return x === s && to >= 0 && to < own.length ? arrayMove(own, from, to) : own;
  }));
  const patch = (i: number, p: Partial<LinkItem>) => onChange(items.map((x, j) => (j === i ? { ...x, ...p } : x)));
  const onDragEnd = (s: LinkSection) => (e: DragEndEvent) => {
    if (!e.over || e.active.id === e.over.id) return;
    const own = items.filter((x) => s.has(x.key));
    move(s, own.findIndex((x) => x.key === e.active.id), own.findIndex((x) => x.key === e.over!.id));
  };
  const [find, setFind] = useState('');
  const free = options.filter((o) => !items.some((x) => x.key === o.value)).sort((a, b) => byName(a.label, b.label));
  const found = free.filter((o) => o.label.toLowerCase().includes(find.trim().toLowerCase()));
  return (
    <div>
      {!disabled && (
        <Group gap="xs" mb="xs">
          <Menu position="bottom-start" withinPortal onClose={() => setFind('')}>
            <Menu.Target>
              <ActionIcon.Group>
                <ActionIcon variant="default" size="lg" aria-label={t('links.link')} w="auto" px="sm">
                  <IconPlus size={16} />
                  <Text size="sm" ml={6}>
                    {t('links.link')}
                  </Text>
                  <IconChevronDown size={14} />
                </ActionIcon>
              </ActionIcon.Group>
            </Menu.Target>
            <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>
              {free.length > 8 && <TextInput size="xs" m={4} placeholder={t('links.find')} aria-label={t('links.find')} value={find} onChange={(e) => setFind(e.currentTarget.value)} />}
              {parts.map((s) => {
                const here = found.filter((o) => s.has(o.value));
                return (
                  <Fragment key={s.title}>
                    {s.title && here.length > 0 && <Menu.Label>{s.title}</Menu.Label>}
                    {here.map((o) => (
                      <Menu.Item key={o.value} leftSection={<KtColorDot color={o.color} />} rightSection={o.hint && !sections && <Text size="xs" c="dimmed">{o.hint}</Text>} onClick={() => onChange([...items, linked(o)])}>
                        {o.label}
                      </Menu.Item>
                    ))}
                  </Fragment>
                );
              })}
              {free.length === 0 && <Menu.Label>{t('links.nothingToLink')}</Menu.Label>}
              {onCreateNew && (
                <>
                  <Menu.Divider />
                  <Menu.Item leftSection={<IconPlus size={14} />} onClick={onCreateNew}>
                    {t('links.createNew')}
                  </Menu.Item>
                </>
              )}
            </Menu.Dropdown>
          </Menu>
          {bulk && (
            <>
              {bulk.map((b) => {
                const more = b.options.filter((o) => !items.some((x) => x.key === o.value));
                return <Button key={b.label} size="compact-sm" variant="light" disabled={more.length === 0} onClick={() => onChange([...items, ...more.map(linked)])}>{b.label}</Button>;
              })}
              <Button size="compact-sm" variant="light" color="red" disabled={items.length === 0} onClick={() => onChange([])}>{t('links.removeAll')}</Button>
            </>
          )}
        </Group>
      )}
      {parts.map((s) => {
        const own = items.filter((x) => s.has(x.key));
        const shown = s.sorted ? [...own].sort((a, b) => byName(a.label, b.label)) : own;
        return (
          <div key={s.title} role={s.title ? 'group' : undefined} aria-label={s.title || undefined}>
            {s.title && <Text size="sm" fw={600} mt="sm">{s.title}</Text>}
            {s.hint && <Text size="xs" c="dimmed" mb="xs">{s.hint}</Text>}
            <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd(s)}>
              <SortableContext items={shown.map((x) => x.key)} strategy={verticalListSortingStrategy} disabled={disabled || s.sorted}>
                {shown.map((it, i) => (
                  <Row key={it.key} it={sections ? { ...it, hint: undefined } : it} index={i} last={i === own.length - 1} actions={actions} disabled={disabled} sorted={s.sorted} extra={extra?.(it.key)}
                    onUp={() => move(s, i, i - 1)} onDown={() => move(s, i, i + 1)} onRemove={() => onChange(items.filter((x) => x.key !== it.key))}
                    onPatch={(p) => patch(items.indexOf(it), p)} onOpen={onOpen ? () => onOpen(it.key) : undefined} />
                ))}
              </SortableContext>
            </DndContext>
            {own.length === 0 && (
              <Text size="sm" c="dimmed" mb="xs">
                {t('links.empty')}
              </Text>
            )}
          </div>
        );
      })}
    </div>
  );
}

function Row({ it, index, last, actions, disabled, sorted, extra, onUp, onDown, onRemove, onPatch, onOpen }: {
  it: LinkItem; index: number; last: boolean; actions?: { value: string; label: string }[]; disabled?: boolean; sorted?: boolean; extra?: ReactNode;
  onUp: () => void; onDown: () => void; onRemove: () => void; onPatch: (p: Partial<LinkItem>) => void; onOpen?: () => void;
}) {
  const { t } = useTranslation();
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: it.key, disabled });
  return (
    <Paper ref={setNodeRef} withBorder p="xs" mb={6} style={{ borderColor: it.error ? 'var(--mantine-color-error)' : undefined, transform: CSS.Transform.toString(transform), transition, opacity: isDragging ? 0.6 : 1 }}>
      <Group wrap={extra || actions ? 'wrap' : 'nowrap'} gap="xs">
        {!sorted && <><ActionIcon variant="subtle" color="gray" aria-label={t('links.drag')} style={{ touchAction: 'none', cursor: disabled ? 'default' : 'grab' }} disabled={disabled} {...attributes} {...listeners}>
          <IconGripVertical size={16} />
        </ActionIcon>
        <Badge variant="light" circle>
          {index + 1}
        </Badge></>}
        <KtColorDot color={it.color} />
        <Text size="sm" style={{ flex: '1 1 120px', minWidth: 0, cursor: onOpen ? 'pointer' : undefined }} truncate onClick={onOpen}>
          {it.label}
        </Text>
        {it.mark}
        {it.hint && <Badge size="sm" variant="light" color="gray" tt="none">{it.hint}</Badge>}
        {extra}
        {actions && (
          <SegmentedControl size="xs" disabled={disabled} value={it.action ?? actions[0].value} data={actions} onChange={(v) => onPatch({ action: v, limitMinutes: v === 'limit' ? it.limitMinutes || 30 : 0 })} />
        )}
        {it.action === 'limit' && (
          <NumberInput size="xs" w={90} min={1} max={1440} suffix=" min" disabled={disabled} value={it.limitMinutes ?? 30} allowDecimal={false} onChange={(v) => typeof v === 'number' && onPatch({ limitMinutes: v })} aria-label={t('links.limit')} />
        )}
        {!disabled && (
          <Group gap="xs" wrap="nowrap" ml="auto">
            {!sorted && <><ActionIcon variant="subtle" aria-label={t('links.up')} disabled={index === 0} onClick={onUp}>
              <IconArrowUp size={16} />
            </ActionIcon>
            <ActionIcon variant="subtle" aria-label={t('links.down')} disabled={last} onClick={onDown}>
              <IconArrowDown size={16} />
            </ActionIcon></>}
            <ActionIcon variant="subtle" color="red" aria-label={t('links.remove')} onClick={onRemove}>
              <IconX size={16} />
            </ActionIcon>
          </Group>
        )}
      </Group>
      {it.below && <Text size="xs" c="dimmed" ml={36}>{it.below}</Text>}
      {it.error && <Text size="xs" c="red" mt={4}>{it.error}</Text>}
    </Paper>
  );
}
