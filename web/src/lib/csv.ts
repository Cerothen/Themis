/** Rows of a report, as returned by the API. Nested values are left out. */
export type CsvRow = Record<string, unknown>;

// Cells a spreadsheet would run as a formula; children's URLs and app names can start with these.
const FORMULA = /^[=+\-@\t\r]/;

function cell(v: unknown): string {
  if (v === null || v === undefined) return '';
  let s = String(v);
  if (typeof v === 'string' && FORMULA.test(s)) s = "'" + s;
  return /[",\n\r]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
}

/** CSV text (RFC 4180, CRLF) with one column per plain field found in any row, in first-seen order. */
export function toCsv(rows: CsvRow[]): string {
  const cols: string[] = [];
  for (const r of rows) for (const [k, v] of Object.entries(r)) if ((v === null || typeof v !== 'object') && !cols.includes(k)) cols.push(k);
  const lines = [cols.map(cell).join(','), ...rows.map((r) => cols.map((c) => cell(r[c])).join(','))];
  return lines.join('\r\n') + '\r\n';
}

/** Saves rows as a .csv file in the browser. */
export function downloadCsv(name: string, rows: CsvRow[]) {
  const url = URL.createObjectURL(new Blob(['﻿' + toCsv(rows)], { type: 'text/csv;charset=utf-8' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = `${name}-${new Date().toLocaleDateString('en-CA')}.csv`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
