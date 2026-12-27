import { DndContext, DragOverlay, PointerSensor, TouchSensor, useDraggable, useDroppable, useSensor, useSensors, type CollisionDetection } from '@dnd-kit/core';
import { ActionIcon, Alert, Badge, Button, Group, Menu, Paper, SegmentedControl, Stack, Text, TextInput } from '@mantine/core';
import { IconAccessPoint, IconArrowDown, IconArrowUp, IconBluetooth, IconBluetoothConnected, IconBrackets, IconChevronDown, IconGripVertical, IconPlug, IconPlus, IconSearch, IconWifi, IconWifiOff, IconX } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan, useCapabilities } from '../../api/hooks';
import { info, Info } from '../../help/help';
import { KtFieldset } from '../../kit/KtFieldset';
import { useProblem } from '../../kit/KtFormState';
import { KtTextInput } from '../../kit/KtInput';
import { asBlock, at, change, fits, insert, isBlock, isWifi, itemsOf, KINDS, leaves, MAX_DEPTH, met, move, named, nameOf, remove, sentence, step, type Kind, type Op, type Path, type Trigger } from '../../lib/triggers';
import { rules } from '../../lib/validate';
import type { FormProps } from '../define';
import { NearbyPicker } from './nearby';
import classes from './triggers.module.css';

const ICONS: Record<Kind, typeof IconWifi> = { bluetooth_connected: IconBluetoothConnected, bluetooth_seen: IconBluetooth, wifi: IconWifi, wifi_seen: IconAccessPoint, charging: IconPlug, no_internet: IconWifiOff };

/** Says when a policy with these triggers applies: Connected to Bluetooth "Car" AND charging. */
export function useTriggerText() {
  const { t } = useTranslation();
  const word = (x: Trigger) => {
    const kind = t(`trg.kind.${x.kind}`);
    if (!named(x.kind)) return kind;
    return `${kind} ${x.name || x.address ? t('common.quoted', { text: x.name || x.address }) : t('trg.notChosen')}`;
  };
  return (x: Trigger) => sentence(x, word, { all: t('trg.and'), any: t('trg.or') });
}

/** The place nearest to the finger or mouse, whatever is dragged. */
const nearest: CollisionDetection = ({ droppableContainers, droppableRects, pointerCoordinates: p }) => {
  if (!p) return [];
  const off = (v: number, from: number, to: number) => Math.max(from - v, 0, v - to);
  return droppableContainers.flatMap((c) => {
    const r = droppableRects.get(c.id);
    return r ? [{ id: c.id, data: { droppableContainer: c, value: Math.hypot(off(p.x, r.left, r.right), off(p.y, r.top, r.bottom)) } }] : [];
  }).sort((a, b) => a.data.value - b.data.value);
};

const key = (p: Path) => p.join('.');
const path = (k: unknown): Path => String(k).split('.').map(Number);

interface Tree {
  root: Trigger;
  set: (t: Trigger) => void;
  ro: boolean;
  /** What is being dragged. */
  from?: Path;
}

/** Where an entry can be dropped: in front of what is at `p` now. */
function Gap({ tree, p, join }: { tree: Tree; p: Path; join?: Op }) {
  const { t } = useTranslation();
  const { setNodeRef, isOver } = useDroppable({ id: key(p), disabled: !tree.from || !fits(tree.root, tree.from, p) });
  return (
    <div ref={setNodeRef} className={classes.gap} data-over={isOver || undefined}>
      {join && <Badge size="sm" variant="light" color={join === 'any' ? 'orange' : undefined}>{t(join === 'any' ? 'trg.or' : 'trg.and')}</Badge>}
    </div>
  );
}

function Empty({ tree, p }: { tree: Tree; p: Path }) {
  const { t } = useTranslation();
  const { setNodeRef, isOver } = useDroppable({ id: key(p), disabled: !tree.from || !fits(tree.root, tree.from, p) });
  return <Text ref={setNodeRef} className={classes.empty} data-over={isOver || undefined} size="sm" c="dimmed">{t(p.length > 1 ? 'trg.dropHere' : 'trg.none')}</Text>;
}

function List({ tree, p }: { tree: Tree; p: Path }) {
  const block = at(tree.root, p)!;
  const items = itemsOf(block);
  if (!items.length) return <Empty tree={tree} p={[...p, 0]} />;
  return (
    <div role="list">
      {items.map((x, i) => (
        <div key={i} role="listitem">
          <Gap tree={tree} p={[...p, i]} join={i ? block.op : undefined} />
          <Entry tree={tree} p={[...p, i]} x={x} />
        </div>
      ))}
      <Gap tree={tree} p={[...p, items.length]} />
    </div>
  );
}

function Ends({ tree, p }: { tree: Tree; p: Path }) {
  const { t } = useTranslation();
  if (tree.ro) return null;
  const up = step(tree.root, p, -1);
  const down = step(tree.root, p, 1);
  const go = (to?: Path) => to && tree.set(move(tree.root, p, to));
  return (
    <Group gap={4} wrap="nowrap" ml="auto">
      <ActionIcon variant="subtle" aria-label={t('links.up')} disabled={!up} onClick={() => go(up)}><IconArrowUp size={16} /></ActionIcon>
      <ActionIcon variant="subtle" aria-label={t('links.down')} disabled={!down} onClick={() => go(down)}><IconArrowDown size={16} /></ActionIcon>
      <ActionIcon variant="subtle" color="red" aria-label={t('links.remove')} onClick={() => tree.set(remove(tree.root, p))}><IconX size={16} /></ActionIcon>
    </Group>
  );
}

function OpSwitch({ op, onChange, ro }: { op: Op; onChange: (op: Op) => void; ro: boolean }) {
  const { t } = useTranslation();
  return <SegmentedControl size="xs" disabled={ro} aria-label={t('trg.combine')} value={op} onChange={(v) => onChange(v as Op)} data={[{ value: 'all', label: t('trg.all') }, { value: 'any', label: t('trg.any') }]} />;
}

/** The buttons that add to a block. */
function Adds({ tree, p }: { tree: Tree; p: Path }) {
  const { t } = useTranslation();
  if (tree.ro) return null;
  const add = (x: Trigger) => tree.set(insert(tree.root, [...p, itemsOf(at(tree.root, p)!).length], x));
  const other: Op = at(tree.root, p)!.op === 'all' ? 'any' : 'all';
  return (
    <Group gap="xs">
      <Menu position="bottom-start" withinPortal>
        <Menu.Target><Button size="compact-sm" variant="light" leftSection={<IconPlus size={14} />} rightSection={<IconChevronDown size={14} />}>{t('trg.add')}</Button></Menu.Target>
        <Menu.Dropdown>
          {KINDS.map((k) => { const Icon = ICONS[k]; return <Menu.Item key={k} leftSection={<Icon size={16} />} onClick={() => add({ kind: k })}>{t(`trg.kind.${k}`)}</Menu.Item>; })}
        </Menu.Dropdown>
      </Menu>
      {p.length + 1 < MAX_DEPTH && <Button size="compact-sm" variant="default" leftSection={<IconBrackets size={14} />} onClick={() => add({ op: other, items: [] })}>{t('trg.addBlock')}</Button>}
    </Group>
  );
}

function Entry({ tree, p, x }: { tree: Tree; p: Path; x: Trigger }) {
  const { t } = useTranslation();
  const problem = useProblem();
  const [finding, setFinding] = useState(false);
  const { setNodeRef, attributes, listeners, isDragging } = useDraggable({ id: key(p), disabled: tree.ro });
  const patch = (c: Partial<Trigger>) => tree.set(change(tree.root, p, (y) => ({ ...y, ...c })));
  const grip = !tree.ro && (
    <ActionIcon variant="subtle" color="gray" aria-label={t('links.drag')} style={{ touchAction: 'none', cursor: 'grab' }} {...attributes} {...listeners} tabIndex={-1}><IconGripVertical size={16} /></ActionIcon>
  );
  const error = problem(nameOf(p));
  if (isBlock(x)) {
    return (
      <div ref={setNodeRef} className={`${classes.block} ${isDragging ? classes.dragged : ''}`} data-op={x.op} role="group" aria-label={t(x.op === 'all' ? 'trg.all' : 'trg.any')}>
        <Group gap="xs" wrap="nowrap" mb={4}>
          {grip}
          <OpSwitch op={x.op!} ro={tree.ro} onChange={(op) => patch({ op })} />
          <Ends tree={tree} p={p} />
        </Group>
        <List tree={tree} p={p} />
        <Adds tree={tree} p={p} />
        {error && <Text size="xs" c="red" mt={4}>{error}</Text>}
      </div>
    );
  }
  const kind = x.kind!;
  const Icon = ICONS[kind];
  const wifi = isWifi(kind);
  return (
    <Paper ref={setNodeRef} withBorder p="xs" className={`${classes.row} ${isDragging ? classes.dragged : ''}`} style={{ borderColor: error ? 'var(--mantine-color-error)' : undefined }}>
      <Group gap="xs" wrap="nowrap">
        {grip}
        <Icon size={18} style={{ flexShrink: 0 }} />
        <Text size="sm" fw={500} style={{ minWidth: 0 }}>{t(`trg.kind.${kind}`)}</Text>
        <Ends tree={tree} p={p} />
      </Group>
      {named(kind) && (
        <Group gap="xs" mt="xs" align="flex-start" className="kt-row">
          {wifi
            ? <KtTextInput rule={rules.ssid} {...info('triggerWifi', t('trg.network'))} value={x.name ?? ''} onChange={(e) => patch({ name: e.currentTarget.value })} maxLength={64} disabled={tree.ro} error={problem(`${nameOf(p)}.name`)} />
            : <TextInput {...info('triggerDevice', t('trg.device'))} value={x.name ?? ''} onChange={(e) => patch({ name: e.currentTarget.value })} maxLength={64} disabled={tree.ro} error={problem(`${nameOf(p)}.name`)} />}
          <KtTextInput rule={rules.mac} {...info(wifi ? 'triggerRouter' : 'triggerAddress', t(wifi ? 'trg.router' : 'trg.address'))} value={x.address ?? ''} onChange={(e) => patch({ address: e.currentTarget.value })} maxLength={17} disabled={tree.ro} error={problem(`${nameOf(p)}.address`)} />
          {!tree.ro && <FindButton onClick={() => setFinding(true)} />}
        </Group>
      )}
      {error && <Text size="xs" c="red" mt={4}>{error}</Text>}
      {finding && <NearbyPicker kind={kind} onClose={() => setFinding(false)} onPick={(name, address) => { patch({ name, address }); setFinding(false); }} />}
    </Paper>
  );
}

function FindButton({ onClick }: { onClick: () => void }) {
  const { t } = useTranslation();
  const can = useCan();
  if (!can('devices.command')) return null;
  return <Button variant="default" mt={{ base: 0, xs: 25 }} style={{ flexGrow: 0 }} leftSection={<IconSearch size={14} />} onClick={onClick}>{t('trg.find')}</Button>;
}

/** Where each kind of trigger in use works, from the capability matrix. */
function WorksOn({ kinds, os }: { kinds: Kind[]; os?: string }) {
  const { t } = useTranslation();
  const features = useCapabilities().data?.features;
  const systems = (['android', 'windows', 'ios', 'macos'] as const).filter((s) => !os || s === os);
  if (!features || !kinds.length) return null;
  return (
    <KtFieldset legend={<Group gap={2} wrap="nowrap" component="span">{t('trg.works')}<Info id="triggerSystems" /></Group>}>
      <Stack gap="xs">
        {kinds.map((k) => {
          const f = features.find((x) => x.id === `trigger.${k}`);
          return (
            <Group key={k} gap={6}>
              <Text size="sm" style={{ flex: '1 1 200px' }}>{t(`trg.kind.${k}`)}</Text>
              {systems.map((s) => {
                const support = s === 'android' ? (f?.android.mechanisms?.length ? 'full' : 'none') : f?.[s]?.support ?? 'none';
                const color = support === 'full' ? 'green' : support === 'partial' ? 'yellow' : 'gray';
                return <Badge key={s} size="sm" variant="light" color={color} tt="none">{t(`os.${s}`)}{support !== 'full' && ` · ${t(`settings.support.${support}`)}`}</Badge>;
              })}
            </Group>
          );
        })}
      </Stack>
    </KtFieldset>
  );
}

/** When a policy applies: always, or only while what is listed here is met. */
export function TriggerEditor({ p }: { p: FormProps }) {
  const { t } = useTranslation();
  const problem = useProblem();
  const say = useTriggerText();
  const [from, setFrom] = useState<Path>();
  // What was there comes back when the person only looked at "Always".
  const [kept, setKept] = useState<Trigger>({ op: 'any', items: [] });
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
  );
  const value = p.d.triggers as Trigger | null | undefined;
  const root = asBlock(value ?? kept);
  const set = (x: Trigger) => p.set('triggers', x);
  const tree: Tree = { root, set, ro: p.ro, from };
  const used = leaves(root);
  const moving = from && at(root, from);
  return (
    <Stack>
      <SegmentedControl style={{ alignSelf: 'flex-start' }} disabled={p.ro} aria-label={t('trg.when')} value={value ? 'only' : 'always'}
        onChange={(v) => { if (v === 'always') setKept(root); p.set('triggers', v === 'always' ? undefined : root); }}
        data={[{ value: 'always', label: t('trg.always') }, { value: 'only', label: t('trg.only') }]} />
      <Text size="sm" c="dimmed">{t(value ? 'trg.onlyHint' : 'trg.alwaysHint')}</Text>
      {value && (
        <>
          <Group gap="xs"><OpSwitch op={root.op!} ro={p.ro} onChange={(op) => set({ ...root, op })} /><Adds tree={tree} p={[]} /></Group>
          <DndContext sensors={sensors} collisionDetection={nearest} onDragStart={(e) => setFrom(path(e.active.id))} onDragCancel={() => setFrom(undefined)}
            onDragEnd={(e) => { if (e.over) set(move(root, path(e.active.id), path(e.over.id))); setFrom(undefined); }}>
            <div><List tree={tree} p={[]} /></div>
            <DragOverlay dropAnimation={null}>{moving && <Paper withBorder shadow="md" p="xs"><Text size="sm" truncate>{say(moving) || t('trg.addBlock')}</Text></Paper>}</DragOverlay>
          </DndContext>
          {problem('triggers') && <Text size="sm" c="red">{problem('triggers')}</Text>}
          {used.length > 0 && <Text size="sm"><b>{t('trg.applies')}</b> {say(root)}</Text>}
          {met(root, (x) => x.kind === 'no_internet') && <Alert color="orange" variant="light">{t('trg.offlineAlone')}</Alert>}
          <WorksOn kinds={KINDS.filter((k) => used.some((x) => x.kind === k))} os={p.d.kind === 'device' ? String(p.d.os ?? 'android') : undefined} />
          <KtFieldset legend={t('trg.checking')}><Text size="sm">{t('trg.checkingHint')}</Text></KtFieldset>
        </>
      )}
    </Stack>
  );
}
