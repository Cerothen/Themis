import { Group } from '@mantine/core';
import { useTranslation } from 'react-i18next';

export interface Share { label: string; count: number; color: string }

/** How a whole is divided: one bar, each part in its colour with its percentage on it. */
export function KtShares({ parts }: { parts: Share[] }) {
  const { i18n } = useTranslation();
  const all = parts.reduce((n, p) => n + p.count, 0);
  if (!all) return null;
  const percent = (n: number) => new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: 0 }).format(n / all);
  const seen = parts.filter((p) => p.count > 0);
  return (
    <Group role="img" aria-label={seen.map((p) => `${p.label} ${percent(p.count)}`).join(', ')} gap={0} wrap="nowrap" style={{ width: '100%', minWidth: 180, height: 18, borderRadius: 4, overflow: 'hidden' }}>
      {seen.map((p) => (
        // Small parts stay wide enough for their number.
        <span key={p.label} title={`${p.label}: ${p.count} (${percent(p.count)})`} style={{ flex: `${p.count} 1 0`, minWidth: 34, height: '100%', background: p.color, color: 'white', fontSize: 11, fontWeight: 600, lineHeight: '18px', textAlign: 'center' }}>{percent(p.count)}</span>
      ))}
    </Group>
  );
}
