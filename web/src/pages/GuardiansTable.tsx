import { Badge, Button, ColorInput, Group, Modal, MultiSelect, PasswordInput, Select, Stack, Text, TextInput } from '@mantine/core';
import { COLOR_SWATCHES, NameDot, colorOf } from '../components/ChildBadge';
import { useDisclosure } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useChildren, useGuardians } from '../api/hooks';
import { KtTable } from '../kit';

type Guardian = Schemas['Guardian'];
type Role = 'admin' | 'approver' | 'viewer';

export function GuardiansTable() {
  const { data } = useGuardians();
  const children = useChildren().data?.items ?? [];
  const qc = useQueryClient();
  const [opened, { open, close }] = useDisclosure(false);
  const [form, setForm] = useState({
    username: '',
    displayName: '',
    password: '',
    role: 'approver' as Role,
  });

  async function create() {
    try {
      await unwrap(api.POST('/api/v1/guardians', { body: form }));
      notifications.show({
        message: `Created ${form.username}`,
        color: 'green',
      });
      close();
      setForm({
        username: '',
        displayName: '',
        password: '',
        role: 'approver',
      });
      await qc.invalidateQueries({ queryKey: ['guardians'] });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  async function setRole(g: Guardian, role: string | null) {
    if (!role) return;
    try {
      await unwrap(
        api.PATCH('/api/v1/guardians/{id}', {
          params: { path: { id: g.id } },
          body: { role: role as Guardian['role'] },
        }),
      );
      await qc.invalidateQueries({ queryKey: ['guardians'] });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  async function patch(g: Guardian, body: { color?: string }) {
    try {
      await unwrap(
        api.PATCH('/api/v1/guardians/{id}', {
          params: { path: { id: g.id } },
          body,
        }),
      );
      await qc.invalidateQueries({ queryKey: ['guardians'] });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  async function setChildren(g: Guardian, childIds: string[]) {
    try {
      await unwrap(
        api.PUT('/api/v1/guardians/{id}/children', {
          params: { path: { id: g.id } },
          body: { childIds },
        }),
      );
      await qc.invalidateQueries({ queryKey: ['guardians'] });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  return (
    <Stack>
      <Text size="sm" c="dimmed">
        Admins see everything. Approvers and viewers see only the children they look after, and those children's tablets, schedules and reports.
      </Text>
      <Group justify="flex-end">
        <Button size="xs" onClick={open}>
          Add account
        </Button>
      </Group>
      <KtTable<Guardian>
        rows={data?.items ?? []}
        rowKey={(g) => g.id}
        columns={[
          {
            key: 'name',
            header: 'Name',
            render: (g) => <NameDot name={g.displayName} color={colorOf(g)} />,
          },
          {
            key: 'color',
            header: 'Colour',
            render: (g) => (
              <ColorInput
                size="xs"
                w={120}
                format="hex"
                swatches={COLOR_SWATCHES}
                swatchesPerRow={8}
                value={g.color}
                placeholder="Automatic"
                onChangeEnd={(color) => patch(g, { color })}
              />
            ),
          },
          {
            key: 'children',
            header: 'Looks after',
            render: (g) =>
              g.role === 'admin' ? (
                <Text size="xs" c="dimmed">
                  Every child (admin)
                </Text>
              ) : (
                <MultiSelect
                  size="xs"
                  w={220}
                  placeholder={(g.childIds ?? []).length ? undefined : 'No one yet'}
                  data={children.map((c) => ({ value: c.id, label: c.name }))}
                  value={g.childIds ?? []}
                  onChange={(v) => setChildren(g, v)}
                />
              ),
          },
          { key: 'email', header: 'Email', render: (g) => g.email || '—' },
          {
            key: 'providers',
            header: 'Sign-in',
            render: (g) => (
              <Group gap={4}>
                {(g.providers ?? []).map((p) => (
                  <Badge key={p} size="xs" variant="light">
                    {p}
                  </Badge>
                ))}
              </Group>
            ),
          },
          {
            key: 'role',
            header: 'Role',
            render: (g) => (
              <Select
                size="xs"
                w={130}
                data={['admin', 'approver', 'viewer', 'none']}
                value={g.role}
                onChange={(v) => setRole(g, v)}
                allowDeselect={false}
              />
            ),
          },
        ]}
      />
      <Modal opened={opened} onClose={close} title="Add a built-in account">
        <Stack>
          <TextInput label="Username" value={form.username} onChange={(e) => setForm({ ...form, username: e.currentTarget.value })} />
          <TextInput label="Display name" value={form.displayName} onChange={(e) => setForm({ ...form, displayName: e.currentTarget.value })} />
          <PasswordInput
            label="Password"
            description="At least 10 characters"
            value={form.password}
            onChange={(e) => setForm({ ...form, password: e.currentTarget.value })}
          />
          <Select
            label="Role"
            data={['admin', 'approver', 'viewer']}
            value={form.role}
            onChange={(v) => setForm({ ...form, role: (v ?? 'viewer') as Role })}
            allowDeselect={false}
          />
          <Button onClick={create}>Create</Button>
        </Stack>
      </Modal>
    </Stack>
  );
}
