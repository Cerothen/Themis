import { Progress } from '@mantine/core';

export interface BarPart { value: number; color: string }

/** A thin bar beside a number: its parts from the left, and what is missing to [full] stays empty. [label] says it in words. [frame] draws a line around it. */
export function KtBar({ parts, full, label, frame }: { parts: BarPart[]; full: number; label: string; frame?: string }) {
  if (full <= 0) return null;
  return (
    <Progress.Root size={8} role="img" aria-label={label} title={label} style={frame ? { border: `1.5px solid var(--mantine-color-${frame}-6)`, backgroundColor: 'transparent' } : undefined}>
      {parts.filter((p) => p.value > 0).map((p) => <Progress.Section key={p.color} withAria={false} value={Math.min(100, (100 * p.value) / full)} color={p.color} />)}
    </Progress.Root>
  );
}
