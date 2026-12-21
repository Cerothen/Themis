import { Breadcrumbs, Modal, Anchor, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react';

export const MAX_EDITOR_DEPTH = 3;

export interface EditorProps {
  /** null: a new item. */
  id: string | null;
  onClose: () => void;
  /** Called after a save, e.g. so a parent editor can link the new item. */
  onSaved?: (id: string) => void;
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
}

interface Api {
  open: (kind: string, id: string | null, onSaved?: (id: string) => void) => void;
  depth: number;
}

const Ctx = createContext<Api>({ open: () => {}, depth: 0 });
const LevelCtx = createContext<{ setTitle: (t: string) => void; close: () => void; depth: number; titles: string[] } | null>(null);

export const useEditor = () => useContext(Ctx);
export const useEditorLevel = () => useContext(LevelCtx);

/** Provides useEditor().open(kind, id); shows editors in a stack of up to three modals (full-screen below sm). */
export function KtEditorStack({ children }: { children: ReactNode }) {
  const [levels, setLevels] = useState<Level[]>([]);
  const full = useMediaQuery('(max-width: 48em)');
  const ref = useRef(levels);
  ref.current = levels;

  const open = useCallback((kind: string, id: string | null, onSaved?: (id: string) => void) => {
    if (ref.current.length >= MAX_EDITOR_DEPTH || !registry.has(kind)) return;
    history.pushState({ editor: ref.current.length + 1 }, '');
    setLevels((l) => [...l, { kind, id, title: '', onSaved }]);
  }, []);
  const pop = useCallback(() => setLevels((l) => l.slice(0, -1)), []);
  // Close buttons go through history so the browser stack stays in step.
  const close = useCallback(() => {
    if (history.state?.editor) history.back();
    else pop();
  }, [pop]);

  useEffect(() => {
    const onPop = () => setLevels((l) => (l.length > (history.state?.editor ?? 0) ? l.slice(0, history.state?.editor ?? 0) : l));
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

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
              onClose={close}
              fullScreen={full}
              size="xl"
              padding={0}
              withCloseButton={false}
              closeOnClickOutside={false}
              closeOnEscape={top}
              trapFocus={top}
              zIndex={300 + i * 10}
              styles={{ body: { display: 'flex', flexDirection: 'column', height: full ? '100dvh' : '80vh' } }}
            >
              <LevelCtx.Provider
                value={{ depth: i, titles, close, setTitle: (t) => setLevels((ls) => (ls[i]?.title === t || !ls[i] ? ls : ls.map((x, j) => (j === i ? { ...x, title: t } : x)))) }}
              >
                <E id={l.id} onClose={close} onSaved={l.onSaved} />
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
