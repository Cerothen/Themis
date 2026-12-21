import { closestCenter, DndContext, KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors, type DragEndEvent } from '@dnd-kit/core';
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { ActionIcon, Badge, Group, Menu, NumberInput, Paper, SegmentedControl, Text } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconChevronDown, IconGripVertical, IconPlus, IconX } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { KtColorDot } from './KtColorBadge';

export interface LinkItem {
  /** Id of the linked thing. */
  key: string;
  label: string;
  color?: string;
  action?: string;
  limitMinutes?: number;
}

export interface LinkOption {
  value: string;
  label: string;
  color?: string;
}

/**
 * An ordered list of linked items: drag (mouse, touch or keyboard) or use the arrows,
 * a position badge shows the order, and first match wins. Optional per-item action
 * (Allow / Deny / Limit) and a "Link ▾" menu with "Create new...".
 */
export function KtOrderedLinks({
  items,
  onChange,
  options,
  actions,
  onCreateNew,
  onOpen,
  disabled,
}: {
  items: LinkItem[];
  onChange: (next: LinkItem[]) => void;
  /** Things that can still be linked (already linked ones are hidden). */
  options: LinkOption[];
  actions?: { value: string; label: string }[];
  onCreateNew?: () => void;
  onOpen?: (key: string) => void;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const move = (from: number, to: number) => to >= 0 && to < items.length && onChange(arrayMove(items, from, to));
  const patch = (i: number, p: Partial<LinkItem>) => onChange(items.map((x, j) => (j === i ? { ...x, ...p } : x)));
  const onDragEnd = (e: DragEndEvent) => {
    if (!e.over || e.active.id === e.over.id) return;
    move(items.findIndex((x) => x.key === e.active.id), items.findIndex((x) => x.key === e.over!.id));
  };
  const free = options.filter((o) => !items.some((x) => x.key === o.value));
  return (
    <div>
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
        <SortableContext items={items.map((x) => x.key)} strategy={verticalListSortingStrategy} disabled={disabled}>
          {items.map((it, i) => (
            <Row key={it.key} it={it} index={i} last={i === items.length - 1} actions={actions} disabled={disabled}
              onUp={() => move(i, i - 1)} onDown={() => move(i, i + 1)} onRemove={() => onChange(items.filter((_, j) => j !== i))}
              onPatch={(p) => patch(i, p)} onOpen={onOpen ? () => onOpen(it.key) : undefined} />
          ))}
        </SortableContext>
      </DndContext>
      {items.length === 0 && (
        <Text size="sm" c="dimmed" mb="xs">
          {t('links.empty')}
        </Text>
      )}
      {!disabled && (
        <Menu position="bottom-start" withinPortal>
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
            {free.map((o) => (
              <Menu.Item key={o.value} leftSection={<KtColorDot color={o.color} />} onClick={() => onChange([...items, { key: o.value, label: o.label, color: o.color, action: actions?.[0]?.value }])}>
                {o.label}
              </Menu.Item>
            ))}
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
      )}
    </div>
  );
}

function Row({ it, index, last, actions, disabled, onUp, onDown, onRemove, onPatch, onOpen }: {
  it: LinkItem; index: number; last: boolean; actions?: { value: string; label: string }[]; disabled?: boolean;
  onUp: () => void; onDown: () => void; onRemove: () => void; onPatch: (p: Partial<LinkItem>) => void; onOpen?: () => void;
}) {
  const { t } = useTranslation();
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: it.key, disabled });
  return (
    <Paper ref={setNodeRef} withBorder p="xs" mb={6} style={{ transform: CSS.Transform.toString(transform), transition, opacity: isDragging ? 0.6 : 1 }}>
      <Group wrap="nowrap" gap="xs">
        <ActionIcon variant="subtle" color="gray" aria-label={t('links.drag')} style={{ touchAction: 'none', cursor: disabled ? 'default' : 'grab' }} disabled={disabled} {...attributes} {...listeners}>
          <IconGripVertical size={16} />
        </ActionIcon>
        <Badge variant="light" circle>
          {index + 1}
        </Badge>
        <KtColorDot color={it.color} />
        <Text size="sm" style={{ flex: 1, minWidth: 0, cursor: onOpen ? 'pointer' : undefined }} truncate onClick={onOpen}>
          {it.label}
        </Text>
        {actions && (
          <SegmentedControl size="xs" disabled={disabled} value={it.action ?? actions[0].value} data={actions} onChange={(v) => onPatch({ action: v, limitMinutes: v === 'limit' ? it.limitMinutes || 30 : it.limitMinutes })} />
        )}
        {it.action === 'limit' && (
          <NumberInput size="xs" w={90} min={1} max={1440} suffix=" min" disabled={disabled} value={it.limitMinutes ?? 30} allowDecimal={false} onChange={(v) => typeof v === 'number' && onPatch({ limitMinutes: v })} aria-label={t('links.limit')} />
        )}
        {!disabled && (
          <>
            <ActionIcon variant="subtle" aria-label={t('links.up')} disabled={index === 0} onClick={onUp}>
              <IconArrowUp size={16} />
            </ActionIcon>
            <ActionIcon variant="subtle" aria-label={t('links.down')} disabled={last} onClick={onDown}>
              <IconArrowDown size={16} />
            </ActionIcon>
            <ActionIcon variant="subtle" color="red" aria-label={t('links.remove')} onClick={onRemove}>
              <IconX size={16} />
            </ActionIcon>
          </>
        )}
      </Group>
    </Paper>
  );
}
