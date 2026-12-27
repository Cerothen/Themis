import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { useMe } from '../api/hooks';

/** Dates, numbers and durations via Intl, in the user's language and time zone. */
export function useFormat() {
  const { i18n } = useTranslation();
  const me = useMe();
  const tz = me.data?.timezone || undefined;
  const lang = i18n.language;
  return useMemo(() => {
    const dt = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short', timeZone: tz });
    const d = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeZone: tz });
    const tm = new Intl.DateTimeFormat(lang, { timeStyle: 'short', timeZone: tz });
    const exact = new Intl.DateTimeFormat(lang, { timeStyle: 'medium', timeZone: tz });
    const dateExact = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'medium', timeZone: tz });
    const rel = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' });
    const num = new Intl.NumberFormat(lang);
    const parse = (v: string | Date | null | undefined) => (v ? new Date(v) : null);
    return {
      dateTime: (v?: string | Date | null) => (parse(v) ? dt.format(parse(v)!) : ''),
      date: (v?: string | Date | null) => (parse(v) ? d.format(parse(v)!) : ''),
      time: (v?: string | Date | null) => (parse(v) ? tm.format(parse(v)!) : ''),
      number: (n: number) => num.format(n),
      /** "3 minutes ago" / "in 2 hours". */
      relative: (v?: string | Date | null, now = Date.now()) => {
        const t = parse(v);
        if (!t) return '';
        const s = Math.round((t.getTime() - now) / 1000);
        const steps: [Intl.RelativeTimeFormatUnit, number][] = [['day', 86400], ['hour', 3600], ['minute', 60]];
        for (const [u, n] of steps) if (Math.abs(s) >= n) return rel.format(Math.round(s / n), u);
        return rel.format(s, 'second');
      },
      /** 5400 seconds -> "1 hr, 30 min". */
      duration: (seconds: number) => {
        const m = Math.round(seconds / 60);
        const h = Math.floor(m / 60);
        const f = new Intl.NumberFormat(lang, { style: 'unit', unit: 'hour', unitDisplay: 'narrow' });
        const g = new Intl.NumberFormat(lang, { style: 'unit', unit: 'minute', unitDisplay: 'narrow' });
        if (h === 0) return g.format(m);
        return m % 60 ? `${f.format(h)} ${g.format(m % 60)}` : f.format(h);
      },
      /** 125 seconds -> "2m 5s", for times that are exact. */
      exact: (seconds: number) => {
        const s = Math.round(seconds);
        const parts = ([['hour', Math.floor(s / 3600)], ['minute', Math.floor(s / 60) % 60], ['second', s % 60]] as const).filter(([u, n]) => n > 0 || (u === 'second' && s === 0));
        return parts.map(([unit, n]) => new Intl.NumberFormat(lang, { style: 'unit', unit, unitDisplay: 'narrow' }).format(n)).join(' ');
      },
      /** The time of day with seconds. */
      timeExact: (v?: string | Date | null) => (parse(v) ? exact.format(parse(v)!) : ''),
      dateTimeExact: (v?: string | Date | null) => (parse(v) ? dateExact.format(parse(v)!) : ''),
    };
  }, [lang, tz]);
}

/** Last N days as an ISO range for report filters. */
export function lastDays(n: number, now = new Date()): { from: string; to: string } {
  const to = new Date(now);
  const from = new Date(now.getTime() - n * 86400_000);
  return { from: from.toISOString(), to: to.toISOString() };
}
