import { Tabs, VisuallyHidden } from '@mantine/core';
import { IconAlertCircle } from '@tabler/icons-react';
import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { problemText, type Problem } from '../lib/problems';
import classes from './KtFormTabs.module.css';
import { EDITOR_MAX_WIDTH, EDITOR_WIDE, EDITOR_WIDTH, useEditorLevel } from './KtEditorStack';

type Values = Record<string, unknown>;

export interface FormState {
  d: Values;
  /** The values the form opened with. */
  start: Values;
  problems: Problem[];
  /** Counts refused saves, so the form can turn to the first problem each time. */
  refused: number;
}

const Ctx = createContext<FormState>({ d: {}, start: {}, problems: [], refused: 0 });
export const KtFormState = Ctx.Provider;

/** The error text for a field's path, if there is one. A field of a list row: items[2].name. */
export function useProblem() {
  const { problems } = useContext(Ctx);
  return (path: string): string | undefined => {
    const p = problems.find((x) => x.path === path);
    return p && problemText(p.code);
  };
}

/** Told which tab of an editor is open, for the help about it. */
const TabCtx = createContext<(tab: string) => void>(() => {});
export const EditorTab = TabCtx.Provider;

export interface FormTab {
  id: string;
  /** Already translated. */
  label: string;
  /** Tabs with the same group share one main tab with this name; alone in it, a tab stands there itself. */
  group?: string;
  /** Already translated: the name inside the group, where it differs. */
  short?: string;
  /** The fields on this tab, by their name in the form. */
  fields?: string[];
  /** For tabs that share a field: the part of the values this tab shows, and which paths are its. */
  part?: { of: (d: Values) => unknown; has: (path: string, d: Values) => boolean };
  /** Uses all the width a window with many tabs has; forms stay as narrow as in other windows. */
  wide?: boolean;
  /** Not the tab a saved item is opened with, although it comes first. */
  aside?: boolean;
  content: () => ReactNode;
}

const pick = (tab: FormTab, d: Values) => JSON.stringify([(tab.fields ?? []).map((f) => d[f]), tab.part?.of(d)]);
export const tabHas = (tab: FormTab, path: string, d: Values) => (tab.fields ?? []).some((f) => path === f || path.startsWith(`${f}.`) || path.startsWith(`${f}[`)) || !!tab.part?.has(path, d);

/** What the window needs beside its tabs: the paddings of KtEditorShell. */
const AROUND = 64;
/** What the frame of grouped tabs takes from the width: its paddings and borders. */
const FRAME = 34;

/** Widens the window when its tabs would otherwise have to be scrolled, or when one of them holds something wide. */
function useRoomForTabs(wide: boolean, framed: boolean) {
  const list = useRef<HTMLDivElement>(null);
  const lvl = useEditorLevel();
  const setWidth = lvl?.setWidth;
  useLayoutEffect(() => {
    const el = list.current;
    if (!el || !setWidth) return;
    const fit = () => {
      const need = Math.ceil([...el.children].reduce((n, x) => n + x.getBoundingClientRect().width, 0)) + AROUND;
      const width = Math.min(Math.max(need, wide ? EDITOR_WIDE : framed ? EDITOR_WIDTH + FRAME : 0), EDITOR_MAX_WIDTH);
      setWidth(width > EDITOR_WIDTH ? width : undefined);
    };
    fit();
    // Labels change width with their marks and with the language.
    const seen = new ResizeObserver(fit);
    for (const x of el.children) seen.observe(x);
    return () => seen.disconnect();
  });
  return list;
}

type State = 'error' | 'changed' | undefined;

/** One tab of an editor: red with an error on it, coloured with changes not yet saved. */
function StateTab({ value, state, children }: { value: string; state: State; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Tabs.Tab value={value} data-state={state} color={state === 'error' ? 'red' : undefined}
      rightSection={state === 'error' ? <IconAlertCircle size={14} /> : undefined}
      style={state && { color: state === 'error' ? 'var(--mantine-color-error)' : 'var(--mantine-primary-color-light-color)', fontWeight: 600, background: state === 'error' ? 'var(--mantine-color-red-light)' : 'var(--mantine-primary-color-light)' }}>
      {children}
      {state && <VisuallyHidden>{` (${t(state === 'error' ? 'editor.tabError' : 'editor.tabChanged')})`}</VisuallyHidden>}
    </Tabs.Tab>
  );
}

/** Tabs of one group behind one main tab, in the place of the first of them. */
interface MainTab { id: string; label: string; tabs: FormTab[] }
function mainTabs(tabs: FormTab[]): MainTab[] {
  const out: MainTab[] = [];
  for (const x of tabs) {
    const same = x.group && out.find((m) => m.tabs[0]?.group === x.group);
    if (same) same.tabs.push(x);
    else out.push({ id: x.id, label: x.label, tabs: [x] });
  }
  return out.map((m) => (m.tabs.length > 1 ? { ...m, id: `group:${m.id}`, label: m.tabs[0]?.group ?? m.label } : m));
}

/** The tabs of an editor. Grouped ones look like folders, with a second row inside the open one. */
export function KtFormTabs({ tabs, start }: { tabs: FormTab[]; start: string }) {
  const s = useContext(Ctx);
  const wanted = useEditorLevel()?.wanted?.tab;
  const [tab, setTab] = useState(wanted ?? start);
  const main = mainTabs(tabs);
  const framed = main.some((m) => m.tabs.length > 1);
  const list = useRoomForTabs(tabs.some((x) => x.wide), framed);
  const wrong = (x: FormTab) => s.problems.some((p) => tabHas(x, p.path, s.d));
  const stateOf = (some: FormTab[]): State => (some.some(wrong) ? 'error' : some.some((x) => pick(x, s.d) !== pick(x, s.start)) ? 'changed' : undefined);
  useEffect(() => {
    const now = tabs.find((x) => x.id === tab);
    if (!s.refused || (now && wrong(now))) return;
    const first = tabs.find(wrong);
    if (first) setTab(first.id);
    // Only when a save was refused: the person may look around with errors left.
  }, [s.refused]);
  const shown = tabs.find((x) => x.id === tab) ?? tabs[0];
  const id = shown?.id;
  const tell = useContext(TabCtx);
  useEffect(() => { if (id) tell(id); }, [id, tell]);
  // On a phone the rows scroll: the open tab is never half hidden.
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => { box.current?.querySelectorAll('[role=tab][data-active]').forEach((x) => x.scrollIntoView({ block: 'nearest', inline: 'nearest' })); }, [id]);
  /** The tab last open in each group, to come back to. */
  const last = useRef(new Map<string, string>());
  const open = main.find((m) => m.tabs.some((x) => x.id === id));
  if (!shown || !open) return null;
  const go = (to: string | null) => {
    const m = main.find((x) => x.id === to);
    const next = m && (m.tabs.find(wrong)?.id ?? last.current.get(m.id) ?? m.tabs[0]?.id);
    if (next) setTab(next);
  };
  const inGroup = (to: string | null) => {
    if (!to) return;
    last.current.set(open.id, to);
    setTab(to);
  };
  const content = <div key={shown.id} style={{ maxWidth: shown.wide ? undefined : EDITOR_WIDTH - AROUND }}>{shown.content()}</div>;
  return (
    <Tabs ref={box} value={open.id} onChange={go} keepMounted={false} variant={framed ? 'outline' : 'default'}>
      <Tabs.List ref={list} className={classes.row} mb={framed ? 0 : 'md'}>
        {main.map((m) => <StateTab key={m.id} value={m.id} state={stateOf(m.tabs)}>{m.label}</StateTab>)}
      </Tabs.List>
      {main.map((m) => (
        <Tabs.Panel key={m.id} value={m.id} className={framed ? classes.frame : undefined}>
          {m !== open ? null : m.tabs.length === 1 ? content : (
            <Tabs value={shown.id} onChange={inGroup} keepMounted={false} variant="default">
              <Tabs.List className={classes.row} mb="md" data-inner>
                {m.tabs.map((x) => <StateTab key={x.id} value={x.id} state={stateOf([x])}>{x.short ?? x.label}</StateTab>)}
              </Tabs.List>
              {m.tabs.map((x) => <Tabs.Panel key={x.id} value={x.id}>{x === shown && content}</Tabs.Panel>)}
            </Tabs>
          )}
        </Tabs.Panel>
      ))}
    </Tabs>
  );
}
