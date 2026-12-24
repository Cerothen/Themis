import { useTranslation } from 'react-i18next';

/** A part of a whole (0 to 1): its percentage, after a bar of that length. */
export function KtPercent({ part, bar = true }: { part: number; bar?: boolean }) {
  const { i18n } = useTranslation();
  const text = new Intl.NumberFormat(i18n.language, { style: 'percent', maximumFractionDigits: part < 0.1 ? 1 : 0 }).format(part);
  if (!bar) return text;
  return (
    <span style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 140 }}>
      <span aria-hidden style={{ flex: 1, height: 10, borderRadius: 3, background: 'var(--mantine-color-default-border)', overflow: 'hidden' }}>
        <span style={{ display: 'block', width: `${100 * part}%`, minWidth: part > 0 ? 2 : 0, height: '100%', background: 'var(--mantine-primary-color-filled)' }} />
      </span>
      <span style={{ minWidth: 44, textAlign: 'right', fontVariantNumeric: 'tabular-nums' }}>{text}</span>
    </span>
  );
}
