import { notifications } from '@mantine/notifications';
import { AppLimitsEditor } from './AppLimitsEditor';
import { TempWindowPanel } from '../TempWindows';
import { TimeBankPanel } from '../TimeBank';
import { CallRulesEditor } from '../Calls';
import { ChoresEditor } from './ChoresEditor';
import { DomainRulesEditor } from '../Dns';
import {
  Button,
  ColorInput,
  Divider,
  FileButton,
  Group,
  Modal,
  NumberInput,
  PasswordInput,
  Select,
  Stack,
  Tabs,
  Switch,
  Text,
  TextInput,
} from '@mantine/core';
import { autoColor, ChildAvatar, COLOR_SWATCHES, NameDot, colorOf } from '../../components/ChildBadge';
import { IconPlus } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useChildren } from '../../api/hooks';
import { KtTable } from '../../kit';
import { EarningEditor } from './EarningEditor';
import { ScheduleEditor } from './ScheduleEditor';
import { fail, PackagesEditor } from './shared';

type Child = Schemas['Child'];
const GRADES = ['', 'JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8'].map((g) => ({ value: g, label: g || 'Not set' }));

function useChildrenItem(id: string) {
  return useChildren().data?.items?.find((c) => c.id === id);
}

function ChildForm({ child, onDone, inline }: { child: Child | 'new' | null; onDone: () => void; inline?: boolean }) {
  const qc = useQueryClient();
  const live = useChildrenItem(child && child !== 'new' ? child.id : '');
  const [name, setName] = useState('');
  const [grade, setGrade] = useState('');
  const [birthYear, setBirthYear] = useState<number | ''>('');
  const [color, setColor] = useState('');
  const [credKind, setCredKind] = useState('none');
  const [secret, setSecret] = useState('');
  const [a11y, setA11y] = useState({ reducedMotion: false, colorblindMode: false, highContrast: false });
  useEffect(() => {
    const c = child && child !== 'new' ? child : null;
    setName(c?.name ?? '');
    setGrade(c?.grade ?? '');
    setBirthYear(c?.birthYear ?? '');
    setColor(c?.color ?? '');
    setCredKind(c?.credentialKind ?? 'none');
    setSecret('');
    setA11y({ reducedMotion: !!c?.reducedMotion, colorblindMode: !!c?.colorblindMode, highContrast: !!c?.highContrast });
  }, [child]);
  const prevKind = child && child !== 'new' ? (child.credentialKind ?? 'none') : 'none';
  const credChanged = credKind !== prevKind || secret !== '';

  async function save() {
    const body = {
      name,
      grade: grade as Child['grade'],
      birthYear: birthYear === '' ? undefined : birthYear,
      color,
      ...a11y,
    };
    try {
      const saved =
        child === 'new'
          ? await unwrap(api.POST('/api/v1/children', { body }))
          : await unwrap(
              api.PUT('/api/v1/children/{id}', {
                params: { path: { id: child!.id } },
                body,
              }),
            );
      if (credChanged) {
        await unwrap(
          api.PUT('/api/v1/children/{id}/credential', {
            params: { path: { id: saved.id } },
            body: {
              kind: credKind as 'none' | 'pin' | 'password',
              secret: credKind === 'none' ? undefined : secret,
            },
          }),
        );
      }
      await qc.invalidateQueries({ queryKey: ['children'] });
      if (inline) notifications.show({ color: 'green', message: `Saved ${saved.name}` });
      onDone();
    } catch (e) {
      fail(e);
    }
  }

  const form = (
    <Stack>
      {child && child !== 'new' && <AvatarPicker child={live ?? child} />}
      <TextInput label="Name" value={name} onChange={(e) => setName(e.currentTarget.value)} data-autofocus />
      <Select
        label="Grade"
        description="Sets the level of the earning questions"
        data={GRADES}
        value={grade}
        onChange={(v) => setGrade(v ?? '')}
        allowDeselect={false}
      />
      <ColorInput
        label="Colour"
        description="Shown as a dot next to their name. Empty picks one automatically."
        format="hex"
        swatches={COLOR_SWATCHES}
        swatchesPerRow={8}
        placeholder={child && child !== 'new' ? autoColor(child.id) : 'Automatic'}
        value={color}
        onChange={setColor}
      />
      <NumberInput label="Birth year (optional)" min={1990} max={2100} value={birthYear} onChange={(v) => setBirthYear(v === '' ? '' : Number(v))} />
      <Stack gap={4}>
        <Text size="sm" fw={500}>
          Accessibility in games
        </Text>
        <Text size="xs" c="dimmed">
          Passed to custom games that support it.
        </Text>
        <Switch
          label="Reduced motion (no shaking, flashing or strobing)"
          checked={a11y.reducedMotion}
          onChange={(e) => setA11y({ ...a11y, reducedMotion: e.currentTarget.checked })}
        />
        <Switch
          label="Colourblind mode (colours paired with shapes or labels)"
          checked={a11y.colorblindMode}
          onChange={(e) => setA11y({ ...a11y, colorblindMode: e.currentTarget.checked })}
        />
        <Switch label="High contrast" checked={a11y.highContrast} onChange={(e) => setA11y({ ...a11y, highContrast: e.currentTarget.checked })} />
      </Stack>
      <Select
        label="On shared tablets, enters"
        description="Used when a tablet asks who is using it"
        allowDeselect={false}
        value={credKind}
        onChange={(v) => setCredKind(v ?? 'none')}
        data={[
          { value: 'none', label: 'Nothing, just taps their name' },
          { value: 'pin', label: 'A PIN' },
          { value: 'password', label: 'A password' },
        ]}
      />
      {credKind !== 'none' && (
        <PasswordInput
          label={credKind === 'pin' ? 'PIN (4 to 12 digits)' : 'Password'}
          placeholder={credKind === prevKind ? 'Leave empty to keep the current one' : ''}
          value={secret}
          onChange={(e) => setSecret(e.currentTarget.value)}
          inputMode={credKind === 'pin' ? 'numeric' : undefined}
        />
      )}
      <Group justify="flex-end">
        <Button onClick={save} disabled={!name.trim() || (credKind !== 'none' && credKind !== prevKind && !secret)}>
          Save
        </Button>
      </Group>
    </Stack>
  );
  if (inline) return form;
  return (
    <Modal opened={child != null} onClose={onDone} title={child === 'new' ? 'Add a child' : 'Edit child'}>
      {form}
    </Modal>
  );
}

/** Upload or remove a child's profile picture. The server crops the middle square to 256 x 256. */
function AvatarPicker({ child }: { child: Child }) {
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  async function upload(f: File | null) {
    if (!f) return;
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/children/${encodeURIComponent(child.id)}/avatar`, {
        method: 'PUT',
        headers: { 'Content-Type': f.type || 'application/octet-stream' },
        body: f,
        credentials: 'same-origin',
      });
      if (!res.ok) throw new Error((await res.json().catch(() => null))?.detail ?? `Upload failed (${res.status})`);
      await qc.invalidateQueries({ queryKey: ['children'] });
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }
  async function remove() {
    try {
      await unwrap(api.DELETE('/api/v1/children/{id}/avatar', { params: { path: { id: child.id } } }));
      await qc.invalidateQueries({ queryKey: ['children'] });
    } catch (e) {
      fail(e);
    }
  }
  return (
    <Group gap="sm">
      <ChildAvatar child={child} size={56} />
      <FileButton onChange={upload} accept="image/png,image/jpeg,image/gif,image/webp">
        {(props) => (
          <Button {...props} size="xs" variant="default" loading={busy}>
            {child.avatar ? 'Change picture' : 'Add a picture'}
          </Button>
        )}
      </FileButton>
      {child.avatar && (
        <Button size="xs" variant="subtle" color="red" onClick={remove}>
          Remove
        </Button>
      )}
      <Text size="xs" c="dimmed" w="100%">
        Shown on the tablets' "Who's using this tablet?" screen.
      </Text>
    </Group>
  );
}

/** One child's always-allowed or always-blocked apps. */
function ChildPackages({ child, list }: { child: Child; list: 'always-allowed' | 'always-blocked' }) {
  const [pkgs, setPkgs] = useState<string[] | null>(null);
  const path = list === 'always-allowed' ? '/api/v1/children/{id}/always-allowed' : '/api/v1/children/{id}/always-blocked';
  useEffect(() => {
    setPkgs(null);
    unwrap(api.GET(path, { params: { path: { id: child.id } } }))
      .then((r) => setPkgs(r.packages ?? []))
      .catch(fail);
  }, [child.id, path]);
  return (
    <>
      <Text size="sm" mb="xs">
        {list === 'always-allowed'
          ? `Apps ${child.name} can always use, even outside windows or when time is up. They don't count towards limits.`
          : `Apps ${child.name} can never use, even inside a window with time left. This wins over always allowed; the launcher, phone and this app can't be blocked.`}
      </Text>
      {pkgs && (
        <PackagesEditor
          initial={pkgs}
          onSave={async (packages) => {
            await unwrap(api.PUT(path, { params: { path: { id: child.id } }, body: { packages } }));
          }}
        />
      )}
    </>
  );
}

function ChildManage({ child, onRemove }: { child: Child; onRemove: () => void }) {
  const live = useChildrenItem(child.id) ?? child;
  return (
    <Tabs defaultValue="schedules" keepMounted={false}>
      <Tabs.List mb="md">
        <Tabs.Tab value="profile">Profile</Tabs.Tab>
        <Tabs.Tab value="schedules">Schedules</Tabs.Tab>
        <Tabs.Tab value="allowed">Always allowed</Tabs.Tab>
        <Tabs.Tab value="blocked">Always blocked</Tabs.Tab>
        <Tabs.Tab value="limits">App limits</Tabs.Tab>
        <Tabs.Tab value="websites">Websites</Tabs.Tab>
        <Tabs.Tab value="earning">Earning</Tabs.Tab>
        <Tabs.Tab value="chores">Chores</Tabs.Tab>
        <Tabs.Tab value="calls">Calls</Tabs.Tab>
        <Tabs.Tab value="temp">Temporary window</Tabs.Tab>
        <Tabs.Tab value="bank">Time bank</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="profile">
        <Stack>
          <ChildForm child={live} onDone={() => {}} inline />
          <Divider label="Remove" labelPosition="left" color="red" />
          <Group justify="space-between">
            <Text size="sm" c="dimmed">
              Deletes {live.name}'s schedules, rules and time history. Tablets assigned to them go back to asking who is using them.
            </Text>
            <Button color="red" variant="light" onClick={onRemove}>
              Remove {live.name}
            </Button>
          </Group>
        </Stack>
      </Tabs.Panel>
      <Tabs.Panel value="bank">
        <TimeBankPanel childId={child.id} />
      </Tabs.Panel>
      <Tabs.Panel value="calls">
        <CallRulesEditor childId={child.id} />
      </Tabs.Panel>
      <Tabs.Panel value="temp">
        <TempWindowPanel childId={child.id} />
      </Tabs.Panel>
      <Tabs.Panel value="chores">
        <ChoresEditor childId={child.id} childName={child.name} />
      </Tabs.Panel>
      <Tabs.Panel value="earning">
        <EarningEditor childId={child.id} grade={child.grade} />
      </Tabs.Panel>
      <Tabs.Panel value="schedules">
        <ScheduleEditor childId={child.id} />
      </Tabs.Panel>
      <Tabs.Panel value="allowed">
        <ChildPackages child={child} list="always-allowed" />
      </Tabs.Panel>
      <Tabs.Panel value="blocked">
        <ChildPackages child={child} list="always-blocked" />
      </Tabs.Panel>
      <Tabs.Panel value="limits">
        <AppLimitsEditor childId={child.id} childName={child.name} />
      </Tabs.Panel>
      <Tabs.Panel value="websites">
        <DomainRulesEditor childId={child.id} />
      </Tabs.Panel>
    </Tabs>
  );
}

/** Children, each with a Manage popup for their profile, rules and removal. */
export function ChildrenPage() {
  const qc = useQueryClient();
  const { data } = useChildren();
  const [adding, setAdding] = useState(false);
  const [rulesFor, setRulesFor] = useState<Child | null>(null);

  async function remove(c: Child) {
    if (!confirm(`Remove ${c.name}? Their schedules and time history are deleted too.`)) return;
    try {
      await unwrap(api.DELETE('/api/v1/children/{id}', { params: { path: { id: c.id } } }));
      setRulesFor(null);
      await qc.invalidateQueries({ queryKey: ['children'] });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Stack>
      <KtTable<Child>
        rows={data?.items ?? []}
        rowKey={(c) => c.id}
        empty="No children yet."
        columns={[
          {
            key: 'name',
            header: 'Name',
            render: (c) => (
              <Group gap="sm" wrap="nowrap" style={{ cursor: 'pointer' }} onClick={() => setRulesFor(c)}>
                <ChildAvatar child={c} size={32} />
                <NameDot name={c.name} color={colorOf(c)} />
              </Group>
            ),
          },
          { key: 'grade', header: 'Grade', render: (c) => c.grade || '—' },
          {
            key: 'actions',
            header: '',
            width: 120,
            render: (c) => (
              <Group justify="flex-end" wrap="nowrap">
                <Button size="xs" variant="light" onClick={() => setRulesFor(c)}>
                  Manage
                </Button>
              </Group>
            ),
          },
        ]}
      />
      <Button leftSection={<IconPlus size={16} />} onClick={() => setAdding(true)} w="fit-content">
        Add a child
      </Button>
      <ChildForm child={adding ? 'new' : null} onDone={() => setAdding(false)} />
      <Modal opened={rulesFor != null} onClose={() => setRulesFor(null)} size="xl" title={rulesFor ? `Manage ${rulesFor.name}` : ''}>
        {rulesFor && <ChildManage child={rulesFor} onRemove={() => remove(rulesFor)} />}
      </Modal>
    </Stack>
  );
}
