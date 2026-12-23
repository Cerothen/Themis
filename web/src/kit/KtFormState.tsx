import { Tabs, VisuallyHidden } from '@mantine/core';
import { IconAlertCircle } from '@tabler/icons-react';
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { problemText, type Problem } from '../lib/problems';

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
  /** The fields on this tab, by their name in the form. */
  fields?: string[];
  /** For tabs that share a field: the part of the values this tab shows, and which paths are its. */
  part?: { of: (d: Values) => unknown; has: (path: string, d: Values) => boolean };
  content: () => ReactNode;
}

const pick = (tab: FormTab, d: Values) => JSON.stringify([(tab.fields ?? []).map((f) => d[f]), tab.part?.of(d)]);
export const tabHas = (tab: FormTab, path: string, d: Values) => (tab.fields ?? []).some((f) => path === f || path.startsWith(`${f}.`) || path.startsWith(`${f}[`)) || !!tab.part?.has(path, d);

/** The tabs of an editor: red with an error on them, coloured with changes not yet saved. */
export function KtFormTabs({ tabs, start }: { tabs: FormTab[]; start: string }) {
  const { t } = useTranslation();
  const s = useContext(Ctx);
  const [tab, setTab] = useState(start);
  const wrong = (x: FormTab) => s.problems.some((p) => tabHas(x, p.path, s.d));
  useEffect(() => {
    const now = tabs.find((x) => x.id === tab);
    if (!s.refused || (now && wrong(now))) return;
    const first = tabs.find(wrong);
    if (first) setTab(first.id);
    // Only when a save was refused: the person may look around with errors left.
  }, [s.refused]);
  const shown = tabs.some((x) => x.id === tab) ? tab : tabs[0]?.id;
  const tell = useContext(TabCtx);
  useEffect(() => { if (shown) tell(shown); }, [shown, tell]);
  return (
    <Tabs value={shown} onChange={(v) => v && setTab(v)} keepMounted={false}>
      <Tabs.List mb="md" style={{ overflowX: 'auto', overflowY: 'hidden', flexWrap: 'nowrap' }}>
        {tabs.map((x) => {
          const state = wrong(x) ? 'error' : pick(x, s.d) !== pick(x, s.start) ? 'changed' : undefined;
          return (
            <Tabs.Tab key={x.id} value={x.id} data-state={state} color={state === 'error' ? 'red' : undefined}
              rightSection={state === 'error' ? <IconAlertCircle size={14} /> : undefined}
              style={state && { color: state === 'error' ? 'var(--mantine-color-error)' : 'var(--mantine-primary-color-light-color)', fontWeight: 600, background: state === 'error' ? 'var(--mantine-color-red-light)' : 'var(--mantine-primary-color-light)' }}>
              {x.label}
              {state && <VisuallyHidden>{` (${t(state === 'error' ? 'editor.tabError' : 'editor.tabChanged')})`}</VisuallyHidden>}
            </Tabs.Tab>
          );
        })}
      </Tabs.List>
      {tabs.map((x) => <Tabs.Panel key={x.id} value={x.id}>{shown === x.id && x.content()}</Tabs.Panel>)}
    </Tabs>
  );
}
