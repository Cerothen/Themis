import { ActionIcon, Badge, Button, Menu, Modal, Select, Stack, Text, TextInput } from '@mantine/core';
import { IconDots, IconPlus } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useAppGroups, useChildren } from '../../api/hooks';
import { KtTable } from '../../kit';
import { fail, PackagesEditor } from './shared';

type AppGroup = Schemas['AppGroup'];

function GroupForm({ group, onDone }: { group: AppGroup | 'new' | null; onDone: () => void }) {
  const qc = useQueryClient();
  const children = useChildren();
  const [name, setName] = useState('');
  const [childId, setChildId] = useState('');
  useEffect(() => {
    const g = group && group !== 'new' ? group : null;
    setName(g?.name ?? '');
    setChildId(g?.childId ?? '');
  }, [group]);
  if (!group) return null;
  const initial = group === 'new' ? [] : (group.packages ?? []);
  return (
    <Modal opened onClose={onDone} title={group === 'new' ? 'New app group' : 'Edit app group'} size="lg">
      <Stack>
        <TextInput label="Name" placeholder="Games" value={name} onChange={(e) => setName(e.currentTarget.value)} />
        <Select
          label="For"
          allowDeselect={false}
          value={childId}
          onChange={(v) => setChildId(v ?? '')}
          data={[{ value: '', label: 'Every child' }, ...(children.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }))]}
        />
        <PackagesEditor
          initial={initial}
          saveLabel="Save group"
          onSave={async (packages) => {
            if (!name.trim()) throw new Error('Give the group a name');
            const body = { name, childId: childId || undefined, packages };
            if (group === 'new') await unwrap(api.POST('/api/v1/app-groups', { body }));
            else await unwrap(api.PUT('/api/v1/app-groups/{id}', { params: { path: { id: group.id } }, body }));
            await qc.invalidateQueries({ queryKey: ['app-groups'] });
            onDone();
          }}
        />
      </Stack>
    </Modal>
  );
}

/** App groups, used to limit only some apps (for example games). */
export function AppGroupsTable() {
  const qc = useQueryClient();
  const { data } = useAppGroups();
  const children = useChildren();
  const [editing, setEditing] = useState<AppGroup | 'new' | null>(null);
  const childName = (id?: string) => (id ? (children.data?.items?.find((c) => c.id === id)?.name ?? '?') : 'Every child');

  async function remove(g: AppGroup) {
    if (!confirm(`Delete the group "${g.name}"?`)) return;
    try {
      await unwrap(api.DELETE('/api/v1/app-groups/{id}', { params: { path: { id: g.id } } }));
      await qc.invalidateQueries({ queryKey: ['app-groups'] });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Stack>
      <Text size="sm">A schedule window can count only one group, so for example games are limited while homework apps are not.</Text>
      <KtTable<AppGroup>
        rows={data?.items ?? []}
        rowKey={(g) => g.id}
        empty="No app groups yet."
        columns={[
          {
            key: 'name',
            header: 'Group',
            render: (g) => (
              <Text size="sm" fw={500}>
                {g.name}
              </Text>
            ),
          },
          { key: 'for', header: 'For', render: (g) => childName(g.childId) },
          { key: 'apps', header: 'Apps', render: (g) => <Badge variant="light">{g.packages?.length ?? 0}</Badge> },
          {
            key: 'actions',
            header: '',
            width: 60,
            render: (g) => (
              <Menu position="bottom-end">
                <Menu.Target>
                  <ActionIcon variant="subtle" aria-label="Actions">
                    <IconDots size={18} />
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  <Menu.Item onClick={() => setEditing(g)}>Edit</Menu.Item>
                  <Menu.Item color="red" onClick={() => remove(g)}>
                    Delete
                  </Menu.Item>
                </Menu.Dropdown>
              </Menu>
            ),
          },
        ]}
      />
      <Button leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} w="fit-content">
        New group
      </Button>
      <GroupForm group={editing} onDone={() => setEditing(null)} />
    </Stack>
  );
}

/** Apps no child is ever blocked from (school, phone, messaging with parents). */
export function AlwaysAllowedEveryone() {
  const [initial, setInitial] = useState<string[] | null>(null);
  useEffect(() => {
    unwrap(api.GET('/api/v1/always-allowed'))
      .then((r) => setInitial(r.packages ?? []))
      .catch(fail);
  }, []);
  if (!initial) return null;
  return (
    <Stack gap="xs">
      <Text size="sm">Never blocked and never counted, for every child. The launcher, phone and this app are always allowed already.</Text>
      <PackagesEditor initial={initial} onSave={async (packages) => void (await unwrap(api.PUT('/api/v1/always-allowed', { body: { packages } })))} />
    </Stack>
  );
}

/** Apps no child may ever use, whatever the schedule. */
export function AlwaysBlockedEveryone() {
  const [initial, setInitial] = useState<string[] | null>(null);
  useEffect(() => {
    unwrap(api.GET('/api/v1/always-blocked'))
      .then((r) => setInitial(r.packages ?? []))
      .catch(fail);
  }, []);
  if (!initial) return null;
  return (
    <Stack gap="xs">
      <Text size="sm">
        Never allowed, for every child, even inside a window with time left. Wins over always allowed. The launcher, phone and this app can't be
        blocked.
      </Text>
      <PackagesEditor initial={initial} onSave={async (packages) => void (await unwrap(api.PUT('/api/v1/always-blocked', { body: { packages } })))} />
    </Stack>
  );
}
