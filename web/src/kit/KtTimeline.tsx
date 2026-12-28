import { ActionIcon, Avatar, Group, Stack, Text, Tooltip, useMantineColorScheme } from '@mantine/core';
import { useElementSize } from '@mantine/hooks';
import { IconChevronLeft, IconChevronRight, IconZoomIn, IconZoomOut, IconZoomReset } from '@tabler/icons-react';
import { select } from 'd3-selection';
import { zoom, zoomIdentity, type ZoomBehavior } from 'd3-zoom';
import { useEffect, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { textOn } from '../lib/color';
import { useFormat } from '../lib/format';
import { countedTimes, overlap, sessions, ticks, type Session, type Span, type View } from '../lib/timeline';
import classes from './KtTimeline.module.css';

/** A stretch of a bar; the tooltip has the lines below its name. */
export interface Piece { start: number; end: number; name: string; color: string; lines?: string[] }
/** spans are the apps; screen is when the screen was on; every one of bars is a row of its own. */
export interface Lane { key: string; name: string; spans: Span[]; screen: View[]; bars: { key: string; pieces: Piece[] }[] }

/** Colours that stay apart for colour-blind people too, in a fixed order. More apps share the grey. */
const COLORS = {
  light: ['#257de0', '#f47230', '#00b894', '#f2a600', '#ee7fac', '#008a17', '#6a4ce2'],
  dark: ['#338ced', '#e76624', '#00a888', '#d28e05', '#e24d8b', '#0aac23', '#9887ef'],
};
const OTHER = { light: '#8a8a8a', dark: '#7d7d7d' };

/** The closest look: half a minute across the whole width. */
const CLOSEST = 30_000;

/** Which app was in front when: one bar for each lane, and under it the time that was counted, when the screen was on, and more bars. */
export function KtTimeline({ lanes, legend, range, view, onView, label, tz }: { lanes: Lane[]; legend: { name: string; color: string }[]; range: View; view: View; onView: (v: View) => void; label: (pkg: string) => string; tz: string }) {
  const { t, i18n } = useTranslation();
  const fmt = useFormat();
  const { ref, width } = useElementSize();
  const scheme = useMantineColorScheme().colorScheme === 'light' ? 'light' : 'dark';
  const plot = useRef<HTMLDivElement>(null);
  const zoomer = useRef<ZoomBehavior<HTMLDivElement, unknown>>(null);
  const [from, to] = range;
  /** The effect below is telling d3 about the view, which is no news here. */
  const setting = useRef(false);
  const change = useRef(onView);
  change.current = onView;

  // The most used apps of the whole range have a colour of their own, so zooming never changes it.
  const colors = useMemo(() => {
    const sum = new Map<string, number>();
    for (const l of lanes) for (const s of l.spans) sum.set(s.package, (sum.get(s.package) ?? 0) + s.end - s.start);
    const most = [...sum].sort((a, b) => b[1] - a[1]).map(([p]) => p);
    return new Map(most.slice(0, COLORS[scheme].length).map((p, i) => [p, COLORS[scheme][i]]));
  }, [lanes, scheme]);
  const others = useMemo(() => lanes.some((l) => l.spans.some((s) => !colors.has(s.package))), [lanes, colors]);
  const drawn = useMemo(() => lanes.map((l) => ({ ...l, sessions: sessions(l.spans), counted: countedTimes(l.spans) })), [lanes]);

  useEffect(() => {
    if (!plot.current || !width) return;
    const z = zoom<HTMLDivElement, unknown>()
      .scaleExtent([1, Math.max(1, (to - from) / CLOSEST)])
      .extent([[0, 0], [width, 1]])
      .translateExtent([[0, 0], [width, 1]])
      // The wheel alone goes on scrolling the page.
      .filter((e: MouseEvent & { type: string }) => (e.type === 'wheel' ? e.ctrlKey || e.metaKey : !e.button && e.type !== 'dblclick'))
      .on('zoom', (e: { transform: { x: number; k: number } }) => {
        if (setting.current) return;
        const per = (to - from) / (width * e.transform.k);
        const start = from - e.transform.x * per;
        change.current([start, start + width * per]);
      });
    zoomer.current = z;
    const el = select(plot.current);
    el.call(z);
    return () => { el.on('.zoom', null); };
  }, [from, to, width]);

  // The view can also change by the buttons, a click on an app, or a new width.
  useEffect(() => {
    if (!plot.current || !zoomer.current || !width) return;
    const k = (to - from) / (view[1] - view[0]);
    setting.current = true;
    select(plot.current).call(zoomer.current.transform, zoomIdentity.translate((-(view[0] - from) / (to - from)) * width * k, 0).scale(k));
    setting.current = false;
  }, [from, to, width, view]);

  const show = (a: number, b: number) => {
    const size = Math.min(to - from, Math.max(CLOSEST, b - a));
    const start = Math.min(to - size, Math.max(from, (a + b) / 2 - size / 2));
    onView([start, start + size]);
  };
  const size = view[1] - view[0];
  const x = (at: number) => ((at - view[0]) / size) * width;
  const box = (a: number, b: number) => { const l = Math.max(0, x(a)); return { left: l, width: Math.max(1, Math.min(width, x(b)) - l) }; };

  const marks = ticks(view, Math.max(2, Math.floor(width / 85)), tz);
  const clock = useMemo(() => {
    const make = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(i18n.language, { timeZone: tz, ...o });
    return { day: make({ weekday: 'short', day: 'numeric', month: 'short' }), minute: make({ hour: 'numeric', minute: '2-digit' }), second: make({ hour: 'numeric', minute: '2-digit', second: '2-digit' }) };
  }, [i18n.language, tz]);
  const tick = (at: number) => (marks.step >= 86400_000 ? clock.day : marks.step < 60_000 ? clock.second : clock.minute).format(at);
  const whole = size >= to - from;

  const app = (s: Session, lane: Lane) => {
    const pos = box(s.start, s.end);
    const color = colors.get(s.package) ?? OTHER[scheme];
    const name = label(s.package);
    const text = `${clock.second.format(s.start)} – ${clock.second.format(s.end)}`;
    return (
      <Tooltip.Floating key={s.start} multiline label={(
        <Group gap="xs" wrap="nowrap">
          <Avatar src={`/api/v1/apps/${encodeURIComponent(s.package)}/icon`} alt="" size={28} radius="sm">{name[0]}</Avatar>
          <div>
            <Text size="sm" fw={700}>{fmt.exact((s.end - s.start) / 1000)}</Text>
            <Text size="sm">{name}</Text>
            <Text size="xs">{text}</Text>
            <Text size="xs">{t('rep.countedFor', { time: fmt.exact(s.countedMs / 1000) })}</Text>
          </div>
        </Group>
      )}>
        <button type="button" tabIndex={-1} className={classes.app} aria-label={`${lane.name}: ${name}, ${text}`} onClick={() => show(s.start - (s.end - s.start) * 0.25, s.end + (s.end - s.start) * 0.25)}
          style={{ ...pos, width: pos.width > 4 ? pos.width - 1 : pos.width, background: color, color: textOn(color) }}>
          {pos.width > 36 && <span>{name}</span>}
        </button>
      </Tooltip.Floating>
    );
  };

  const times = (a: number, b: number) => `${clock.second.format(a)} – ${clock.second.format(b)}`;
  const line = (name: string, className: string, list: View[]) => (
    <div className={`${classes.thin} ${className}`}>
      {list.filter((c) => overlap(c, view)).map((c) => (
        <Tooltip.Floating key={c[0]} multiline label={<><Text size="sm" fw={700}>{name}</Text><Text size="xs">{fmt.exact((c[1] - c[0]) / 1000)}</Text><Text size="xs">{times(c[0], c[1])}</Text></>}>
          <div style={box(c[0], c[1])} />
        </Tooltip.Floating>
      ))}
    </div>
  );
  const piece = (p: Piece) => {
    const pos = box(p.start, p.end);
    const text = [times(p.start, p.end), ...(p.lines ?? [])];
    return (
      <Tooltip.Floating key={p.start} multiline maw={340} label={<><Text size="sm" fw={700}>{p.name}</Text>{text.map((l) => <Text key={l} size="xs">{l}</Text>)}</>}>
        <div role="img" aria-label={[p.name, ...text].join(', ')} style={{ ...pos, width: pos.width > 4 ? pos.width - 1 : pos.width, background: p.color, color: textOn(p.color) }}>
          {pos.width > 36 && <span>{p.name}</span>}
        </div>
      </Tooltip.Floating>
    );
  };

  return (
    <Stack gap="xs">
      <Group justify="space-between" gap="xs">
        <Text size="sm" fw={600} aria-live="polite">{whole ? t('rep.wholeRange') : `${fmt.dateTime(new Date(view[0]))} – ${fmt.dateTime(new Date(view[1]))}`}</Text>
        <Group gap={4}>
          {([
            [t('rep.earlier'), IconChevronLeft, () => show(view[0] - size / 2, view[1] - size / 2), whole],
            [t('rep.later'), IconChevronRight, () => show(view[0] + size / 2, view[1] + size / 2), whole],
            [t('rep.zoomOut'), IconZoomOut, () => show(view[0] - size / 2, view[1] + size / 2), whole],
            [t('rep.zoomIn'), IconZoomIn, () => show(view[0] + size / 4, view[1] - size / 4), size <= CLOSEST],
            [t('rep.zoomReset'), IconZoomReset, () => onView(range), whole],
          ] as const).map(([name, Icon, run, off]) => (
            <Tooltip key={name} label={name}><ActionIcon variant="light" size="lg" aria-label={name} disabled={off} onClick={run}><Icon size={18} /></ActionIcon></Tooltip>
          ))}
        </Group>
      </Group>
      <div ref={ref}>
        <div ref={plot} className={classes.plot} data-zoomed={!whole || undefined}>
          {marks.at.map((at) => <div key={at} className={classes.line} style={{ left: x(at) }} />)}
          {width > 0 && drawn.map((l) => {
            let right = -1; // what is too narrow to be seen beside its neighbour is left out until one zooms in
            return (
              <div key={l.key} className={classes.lane}>
                <Text size="xs" fw={600} className={classes.name}>{l.name}</Text>
                <div className={classes.apps}>
                  {l.sessions.filter((s) => {
                    if (!overlap([s.start, s.end], view)) return false;
                    const r = x(s.end);
                    if (r - right < 0.75) return false;
                    right = r;
                    return true;
                  }).map((s) => app(s, l))}
                </div>
                {line(t('rep.countedTime'), classes.counted, l.counted)}
                {line(t('rep.screenOn'), classes.screen, l.screen)}
                {l.bars.map((b) => ({ ...b, pieces: b.pieces.filter((p) => overlap([p.start, p.end], view)) })).filter((b) => b.pieces.length)
                  .map((b) => <div key={b.key} className={classes.bar}>{b.pieces.map(piece)}</div>)}
              </div>
            );
          })}
          <div className={classes.axis}>
            {marks.at.filter((at) => x(at) > 24 && x(at) < width - 24).map((at) => <span key={at} style={{ left: x(at) }}>{tick(at)}</span>)}
          </div>
        </div>
      </div>
      <Group gap="md" className={classes.legend}>
        {[...colors].map(([p, c]) => <Group key={p} gap={6} wrap="nowrap"><i style={{ background: c }} /><Text size="xs">{label(p)}</Text></Group>)}
        {others && <Group gap={6} wrap="nowrap"><i style={{ background: OTHER[scheme] }} /><Text size="xs">{t('rep.otherApps')}</Text></Group>}
        <Group gap={6} wrap="nowrap"><i className={classes.countedKey} /><Text size="xs">{t('rep.countedTime')}</Text></Group>
        <Group gap={6} wrap="nowrap"><i className={classes.screenKey} /><Text size="xs">{t('rep.screenOn')}</Text></Group>
        {legend.map((l) => <Group key={l.name} gap={6} wrap="nowrap"><i style={{ background: l.color }} /><Text size="xs">{l.name}</Text></Group>)}
      </Group>
      <Text size="xs" c="dimmed">{t('rep.zoomHint')}</Text>
    </Stack>
  );
}
