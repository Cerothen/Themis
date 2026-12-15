import { ActionIcon, Button, Drawer, Group, Menu, Modal, NumberInput, Select, Stack, Tabs, Text, TextInput } from '@mantine/core';
import { IconDots, IconPlus } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useChildren } from '../../api/hooks';
import { KtTable } from '../../kit';
import { ScheduleEditor } from './ScheduleEditor';
import { fail, PackagesEditor } from './shared';

type Child = Schemas['Child'];
const GRADES = ['', 'JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8'].map((g) => ({ value: g, label: g || 'Not set' }));

function ChildForm({ child, onDone }: { child: Child | 'new' | null; onDone: () => void }) {
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [grade, setGrade] = useState('');
  const [birthYear, setBirthYear] = useState<number | ''>('');
  useEffect(() => {
    const c = child && child !== 'new' ? child : null;
    setName(c?.name ?? '');
    setGrade(c?.grade ?? '');
    setBirthYear(c?.birthYear ?? '');
  }, [child]);

  async function save() {
    const body = { name, grade: grade as Child['grade'], birthYear: birthYear === '' ? undefined : birthYear };
    try {
      if (child === 'new') await unwrap(api.POST('/api/v1/children', { body }));
      else await unwrap(api.PUT('/api/v1/children/{id}', { params: { path: { id: child!.id } }, body }));
      await qc.invalidateQueries({ queryKey: ['children'] });
      onDone();
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Modal opened={child != null} onClose={onDone} title={child === 'new' ? 'Add a child' : 'Edit child'}>
      <Stack>
        <TextInput label="Name" value={name} onChange={(e) => setName(e.currentTarget.value)} data-autofocus />
        <Select label="Grade" description="Sets the level of the earning questions" data={GRADES} value={grade} onChange={(v) => setGrade(v ?? '')} allowDeselect={false} />
        <NumberInput label="Birth year (optional)" min={1990} max={2100} value={birthYear} onChange={(v) => setBirthYear(v === '' ? '' : Number(v))} />
        <Group justify="flex-end">
          <Button onClick={save} disabled={!name.trim()}>
            Save
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

function ChildRules({ child }: { child: Child }) {
  const [allowed, setAllowed] = useState<string[] | null>(null);
  useEffect(() => {
    setAllowed(null);
    unwrap(api.GET('/api/v1/children/{id}/always-allowed', { params: { path: { id: child.id } } }))
      .then((r) => setAllowed(r.packages ?? []))
      .catch(fail);
  }, [child.id]);
  return (
    <Tabs defaultValue="schedules">
      <Tabs.List mb="md">
        <Tabs.Tab value="schedules">Schedules</Tabs.Tab>
        <Tabs.Tab value="allowed">Always allowed</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="schedules">
        <ScheduleEditor childId={child.id} />
      </Tabs.Panel>
      <Tabs.Panel value="allowed">
        <Text size="sm" mb="xs">
          Apps {child.name} can always use, even outside windows or when time is up. They don't count towards limits.
        </Text>
        {allowed && (
          <PackagesEditor
            initial={allowed}
            onSave={async (packages) => {
              await unwrap(api.PUT('/api/v1/children/{id}/always-allowed', { params: { path: { id: child.id } }, body: { packages } }));
            }}
          />
        )}
      </Tabs.Panel>
    </Tabs>
  );
}

/** Children with their schedules and always-allowed apps. */
export function ChildrenPage() {
  const qc = useQueryClient();
  const { data } = useChildren();
  const [editing, setEditing] = useState<Child | 'new' | null>(null);
  const [rulesFor, setRulesFor] = useState<Child | null>(null);

  async function remove(c: Child) {
    if (!confirm(`Remove ${c.name}? Their schedules and time history are deleted too.`)) return;
    try {
      await unwrap(api.DELETE('/api/v1/children/{id}', { params: { path: { id: c.id } } }));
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
              <Text size="sm" fw={500} style={{ cursor: 'pointer' }} onClick={() => setRulesFor(c)}>
                {c.name}
              </Text>
            ),
          },
          { key: 'grade', header: 'Grade', render: (c) => c.grade || '—' },
          {
            key: 'actions',
            header: '',
            width: 200,
            render: (c) => (
              <Group gap={4} justify="flex-end" wrap="nowrap">
                <Button size="xs" variant="light" onClick={() => setRulesFor(c)}>
                  Schedules
                </Button>
                <Menu position="bottom-end">
                  <Menu.Target>
                    <ActionIcon variant="subtle" aria-label="Actions">
                      <IconDots size={18} />
                    </ActionIcon>
                  </Menu.Target>
                  <Menu.Dropdown>
                    <Menu.Item onClick={() => setEditing(c)}>Edit</Menu.Item>
                    <Menu.Item color="red" onClick={() => remove(c)}>
                      Remove
                    </Menu.Item>
                  </Menu.Dropdown>
                </Menu>
              </Group>
            ),
          },
        ]}
      />
      <Button leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} w="fit-content">
        Add a child
      </Button>
      <ChildForm child={editing} onDone={() => setEditing(null)} />
      <Drawer opened={rulesFor != null} onClose={() => setRulesFor(null)} position="right" size="xl" title={rulesFor ? `Rules for ${rulesFor.name}` : ''}>
        {rulesFor && <ChildRules child={rulesFor} />}
      </Drawer>
    </Stack>
  );
}
