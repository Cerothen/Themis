import { Badge, Button, Group, Modal, PasswordInput, Select, Stack, TextInput } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useGuardians } from '../api/hooks';
import { KtTable } from '../kit';

type Guardian = Schemas['Guardian'];
type Role = 'admin' | 'approver' | 'viewer';

export function GuardiansTable() {
  const { data } = useGuardians();
  const qc = useQueryClient();
  const [opened, { open, close }] = useDisclosure(false);
  const [form, setForm] = useState({ username: '', displayName: '', password: '', role: 'approver' as Role });

  async function create() {
    try {
      await unwrap(api.POST('/api/v1/guardians', { body: form }));
      notifications.show({ message: `Created ${form.username}`, color: 'green' });
      close();
      setForm({ username: '', displayName: '', password: '', role: 'approver' });
      await qc.invalidateQueries({ queryKey: ['guardians'] });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  async function setRole(g: Guardian, role: string | null) {
    if (!role) return;
    try {
      await unwrap(api.PATCH('/api/v1/guardians/{id}', { params: { path: { id: g.id } }, body: { role: role as Guardian['role'] } }));
      await qc.invalidateQueries({ queryKey: ['guardians'] });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  return (
    <Stack>
      <Group justify="flex-end">
        <Button size="xs" onClick={open}>
          Add account
        </Button>
      </Group>
      <KtTable<Guardian>
        rows={data?.items ?? []}
        rowKey={(g) => g.id}
        columns={[
          { key: 'name', header: 'Name', render: (g) => g.displayName },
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
          <PasswordInput label="Password" description="At least 10 characters" value={form.password} onChange={(e) => setForm({ ...form, password: e.currentTarget.value })} />
          <Select label="Role" data={['admin', 'approver', 'viewer']} value={form.role} onChange={(v) => setForm({ ...form, role: (v ?? 'viewer') as Role })} allowDeselect={false} />
          <Button onClick={create}>Create</Button>
        </Stack>
      </Modal>
    </Stack>
  );
}
