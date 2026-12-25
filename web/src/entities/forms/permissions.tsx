import { Badge, Group, SegmentedControl, Stack, Table, Text } from '@mantine/core';
import { IconDeviceTablet, IconServer, IconUser } from '@tabler/icons-react';
import { Fragment } from 'react';
import { useTranslation } from 'react-i18next';
import { usePermissions } from '../../api/hooks';
import type { Schemas } from '../../api/client';
import { useRegistryText } from '../../lib/registryText';
import type { FormProps } from '../define';
import type { Row } from './ui';

type Applies = Schemas['PolicyspecPermission']['applies'];
const MARKS: Record<Applies, { color: string; Icon: typeof IconUser }> = {
  child: { color: 'grape', Icon: IconUser },
  device: { color: 'blue', Icon: IconDeviceTablet },
  server: { color: 'gray', Icon: IconServer },
};

/** What a permission is about: the group's children, its devices, or neither. */
function AppliesTo({ to }: { to: Applies }) {
  const { t } = useTranslation();
  const { color, Icon } = MARKS[to];
  return <Badge variant="light" color={color} leftSection={<Icon size={12} />} miw="max-content">{t(`f.applies.${to}`)}</Badge>;
}

/** Every permission there is, each allowed, denied or left unset by the group. */
export function PermissionTable({ p }: { p: FormProps }) {
  const { t } = useTranslation();
  const word = useRegistryText();
  const perms = usePermissions().data ?? [];
  const rules = (p.d.rules as Row[] | null) ?? [];
  const effect = (id: string) => String(rules.find((r) => r.permission === id)?.effect ?? '');
  // In the order the server gives them back, so that a change and its undoing leave nothing to save.
  const set = (ids: string[], v: string) => p.set('rules', [...rules.filter((r) => !ids.includes(String(r.permission))), ...(v ? ids.map((permission) => ({ permission, effect: v })) : [])]
    .sort((a, b) => String(a.permission).localeCompare(String(b.permission), undefined, { numeric: true, sensitivity: 'base' })));
  const choice = (label: string, value: string, onChange: (v: string) => void) => (
    <SegmentedControl size="xs" aria-label={label} disabled={p.ro} value={value} onChange={onChange}
      color={value === 'allow' ? 'green' : value === 'deny' ? 'red' : undefined}
      data={[{ value: 'allow', label: t('f.allow') }, { value: 'deny', label: t('f.deny') }, { value: '', label: t('settings.unset') }]} />
  );
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">{t('f.rulesHint')}</Text>
      <Table verticalSpacing={6}>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>{t('f.permission')}</Table.Th>
            <Table.Th visibleFrom="sm">{t('f.appliesTo')}</Table.Th>
            <Table.Th />
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {[...new Set(perms.map((x) => x.group))].map((g) => {
            const mine = perms.filter((x) => x.group === g);
            const all = new Set(mine.map((x) => effect(x.id)));
            return (
              <Fragment key={g}>
                <Table.Tr bg="var(--mantine-color-default-hover)">
                  <Table.Th scope="rowgroup">{word(g)}</Table.Th>
                  <Table.Td visibleFrom="sm" />
                  <Table.Td>
                    <Group justify="flex-end">{choice(t('f.allOf', { what: word(g) }), all.size === 1 ? [...all][0] : 'mixed', (v) => set(mine.map((x) => x.id), v))}</Group>
                  </Table.Td>
                </Table.Tr>
                {mine.map((x) => (
                  <Table.Tr key={x.id}>
                    <Table.Td>
                      <Text size="sm">{word(x.name)}</Text>
                      <Group hiddenFrom="sm" mt={4}><AppliesTo to={x.applies} /></Group>
                    </Table.Td>
                    <Table.Td visibleFrom="sm"><AppliesTo to={x.applies} /></Table.Td>
                    <Table.Td><Group justify="flex-end">{choice(word(x.name), effect(x.id), (v) => set([x.id], v))}</Group></Table.Td>
                  </Table.Tr>
                ))}
              </Fragment>
            );
          })}
        </Table.Tbody>
      </Table>
    </Stack>
  );
}
