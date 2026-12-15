import { Button } from '@mantine/core';
import { IconDownload } from '@tabler/icons-react';
import { downloadCsv, type CsvRow } from '../lib/csv';

/** Downloads what a report shows as a CSV file. */
export function CsvButton({ name, rows, label = 'CSV' }: { name: string; rows: CsvRow[]; label?: string }) {
  return (
    <Button size="xs" variant="default" leftSection={<IconDownload size={14} />} disabled={rows.length === 0} onClick={() => downloadCsv(name, rows)}>
      {label}
    </Button>
  );
}
