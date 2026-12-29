import { Breadcrumbs, Modal, Anchor, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import type { Wanted } from '../lib/findOption';
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react';

/** A child, its policy, the schedule, the earning, its game group and a game: nothing nests deeper by itself. */
export const MAX_EDITOR_DEPTH = 8;
/** Pixels: the usual width, that of a window with a wide tab, and how far many tabs may stretch one. Mantine keeps a margin on smaller screens. */
export const EDITOR_WIDTH = 780;
export const EDITOR_WIDE = 1040;
export const EDITOR_MAX_WIDTH = 1440;

export interface EditorProps {
  /** null: a new item. */
  id: string | null;
  onClose: () => void;
  /** Called after a save, e.g. so a parent editor can link the new item. */
  onSaved?: (id: string) => void;
  /** What a new item starts with, such as the system of the list it is made for. */
  initial?: Record<string, unknown>;
}

interface Registered {
  /** Entity kind, e.g. child, policy. */
  Component: ComponentType<EditorProps>;
}

const registry = new Map<string, Registered>();
/** One editor per entity kind, registered where the entity is declared. */
export function registerEditor(kind: string, Component: ComponentType<EditorProps>) {
  registry.set(kind, { Component });
}

interface Level {
  kind: string;
  id: string | null;
  title: string;
  onSaved?: (id: string) => void;
  initial?: Record<string, unknown>;
  /** Pixels, where the usual width is too little. */
  width?: number;
  /** The option it was opened for. */
  wanted?: Wanted;
}

interface Api {
  open: (kind: string, id: string | null, onSaved?: (id: string) => void, initial?: Record<string, unknown>, wanted?: Wanted) => void;
  depth: number;
}

const Ctx = createContext<Api>({ open: () => {}, depth: 0 });
interface LevelApi {
  setTitle: (t: string) => void;
  /** Makes the window wider than usual; undefined for the usual width. */
  setWidth: (px?: number) => void;
  /** Asked before the level closes in any way (button, Escape, browser back); false keeps it open. */
  setGuard: (g: (() => Promise<boolean>) | null) => void;
  close: () => void;
  depth: number;
  wanted?: Wanted;
  titles: string[];
}
const LevelCtx = createContext<LevelApi | null>(null);

export const useEditor = () => useContext(Ctx);
export const useEditorLevel = () => useContext(LevelCtx);

/** Provides useEditor().open(kind, id); shows editors in a stack of modals (full-screen below sm). */
export function KtEditorStack({ children }: { children: ReactNode }) {
  const [levels, setLevels] = useState<Level[]>([]);
  const full = useMediaQuery('(max-width: 48em)');
  const ref = useRef(levels);
  ref.current = levels;

  const open = useCallback((kind: string, id: string | null, onSaved?: (id: string) => void, initial?: Record<string, unknown>, wanted?: Wanted) => {
    if (ref.current.length >= MAX_EDITOR_DEPTH || !registry.has(kind)) return;
    history.pushState({ editor: ref.current.length + 1 }, '');
    setLevels((l) => [...l, { kind, id, title: '', onSaved, initial, wanted }]);
  }, []);
  const patch = (i: number, p: Partial<Level>) => setLevels((ls) => (!ls[i] || Object.entries(p).every(([k, v]) => ls[i][k as keyof Level] === v) ? ls : ls.map((x, j) => (j === i ? { ...x, ...p } : x))));
  const pop = useCallback(() => setLevels((l) => l.slice(0, -1)), []);
  const guards = useRef(new Map<number, () => Promise<boolean>>());
  const allowed = useRef(false);
  const asking = useRef(false);
  // Closing goes through history so the browser stack stays in step.
  const close = useCallback(() => {
    if (history.state?.editor) {
      allowed.current = true;
      history.back();
    } else pop();
  }, [pop]);
  const tryClose = useCallback(async () => {
    if (asking.current) return;
    asking.current = true;
    const ok = (await guards.current.get(ref.current.length - 1)?.()) ?? true;
    asking.current = false;
    if (ok) close();
  }, [close]);

  useEffect(() => {
    const onPop = () => {
      const keep = history.state?.editor ?? 0;
      const top = ref.current.length;
      const guard = guards.current.get(top - 1);
      if (!allowed.current && top > keep && guard) {
        // The browser's back button: stay on the editor and ask first.
        history.pushState({ editor: top }, '');
        void tryClose();
        return;
      }
      allowed.current = false;
      setLevels((l) => (l.length > keep ? l.slice(0, keep) : l));
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, [tryClose]);

  const api = useMemo(() => ({ open, depth: levels.length }), [open, levels.length]);
  const titles = levels.map((l) => l.title);

  return (
    <Ctx.Provider value={api}>
      {children}
      <Modal.Stack>
        {levels.map((l, i) => {
          const E = registry.get(l.kind)!.Component;
          const top = i === levels.length - 1;
          return (
            <Modal
              key={`${i}-${l.kind}-${l.id ?? 'new'}`}
              opened
              onClose={() => void tryClose()}
              fullScreen={full}
              size={l.width ?? EDITOR_WIDTH}
              padding={0}
              withCloseButton={false}
              closeOnClickOutside={false}
              closeOnEscape={top}
              trapFocus={top}
              zIndex={300 + i * 10}
              styles={{ body: { display: 'flex', flexDirection: 'column', height: full ? '100dvh' : '80vh' } }}
            >
              <LevelCtx.Provider
                value={{ depth: i, titles, wanted: l.wanted, close: () => void tryClose(), setGuard: (g) => void (g ? guards.current.set(i, g) : guards.current.delete(i)), setTitle: (t) => patch(i, { title: t }), setWidth: (px) => patch(i, { width: px }) }}
              >
                <E id={l.id} onClose={close} onSaved={l.onSaved} initial={l.initial} />
              </LevelCtx.Provider>
            </Modal>
          );
        })}
      </Modal.Stack>
    </Ctx.Provider>
  );
}

/** Breadcrumb of the open editors, shown in each editor header when stacked. */
export function EditorCrumbs({ titles }: { titles: string[] }) {
  if (titles.length < 2) return null;
  return (
    <Breadcrumbs separatorMargin={4}>
      {titles.map((t, i) => (i < titles.length - 1 ? <Anchor key={i} component="span" size="xs" c="dimmed">{t || '…'}</Anchor> : <Text key={i} size="xs">{t || '…'}</Text>))}
    </Breadcrumbs>
  );
}
