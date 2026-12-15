import { ScrollArea, Table, Text } from '@mantine/core';
import type { ReactNode } from 'react';

export interface KtColumn<T> {
  key: string;
  header: string;
  render: (row: T) => ReactNode;
  width?: number | string;
}

/** Simple responsive table. Large interactive tables can switch to mantine-react-table later. */
export function KtTable<T>({
  rows,
  columns,
  rowKey,
  empty = 'Nothing here yet.',
}: {
  rows: T[];
  columns: KtColumn<T>[];
  rowKey: (row: T) => string;
  empty?: string;
}) {
  if (rows.length === 0) {
    return (
      <Text c="dimmed" size="sm">
        {empty}
      </Text>
    );
  }
  return (
    <ScrollArea type="auto">
      <Table striped highlightOnHover verticalSpacing="xs" miw={560}>
        <Table.Thead>
          <Table.Tr>
            {columns.map((c) => (
              <Table.Th key={c.key} style={{ width: c.width }}>
                {c.header}
              </Table.Th>
            ))}
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {rows.map((r) => (
            <Table.Tr key={rowKey(r)}>
              {columns.map((c) => (
                <Table.Td key={c.key}>{c.render(r)}</Table.Td>
              ))}
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </ScrollArea>
  );
}
