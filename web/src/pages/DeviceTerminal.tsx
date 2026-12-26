import { Alert, Button, Group, Stack, Text } from '@mantine/core';
import { FitAddon } from '@xterm/addon-fit';
import { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { ApiError, errorText } from '../api/errors';
import { LineEditor, fromBase64, toBase64 } from '../lib/terminal';

/** A shell on the device. Leaving the page, or closing the tab in the browser, ends it. */
export default function DeviceTerminal({ id, os }: { id: string; os: string }) {
  const { t } = useTranslation();
  const box = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<'opening' | 'open' | 'ended'>('opening');
  const [why, setWhy] = useState('');
  const [rights, setRights] = useState('');
  const [round, setRound] = useState(0);
  const [raising, setRaising] = useState(false);
  const [refused, setRefused] = useState('');
  const elevate = useRef<() => Promise<void>>(undefined);

  useEffect(() => {
    const term = new Terminal({ cursorBlink: true, fontSize: 13, scrollback: 5000, screenReaderMode: true, theme: { background: '#101418' } });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(box.current!);
    fit.fit();
    term.focus();
    let left = false;
    let session = '';
    let typed = new Uint8Array();
    let size: { cols: number; rows: number } | undefined;
    let sending = false;
    const lines = new LineEditor();
    let whole = false;

    // One request after the other keeps the order; what is typed meanwhile goes together in the next.
    const flush = async () => {
      if (sending || !session) return;
      sending = true;
      try {
        while (!left && (typed.length || size)) {
          const body = { data: typed.length ? toBase64(typed) : undefined, size };
          typed = new Uint8Array();
          size = undefined;
          await unwrap(api.POST('/api/v1/terminals/{id}/input', { params: { path: { id: session } }, body }));
        }
      } catch { /* the output says that it is over */ } finally {
        sending = false;
      }
    };
    const type = (text: string) => {
      const more = new TextEncoder().encode(text);
      const all = new Uint8Array(typed.length + more.length);
      all.set(typed);
      all.set(more, typed.length);
      typed = all;
      void flush();
    };
    // With text selected these copy it, as elsewhere; without, they go to the shell.
    term.attachCustomKeyEventHandler((e) => {
      const key = e.key.toLowerCase();
      if (!e.ctrlKey || e.altKey || e.metaKey) return true;
      if (key === 'v') return false; // the browser pastes
      if (!(key === 'c' || key === 'x' && !e.shiftKey) || !(term.hasSelection() || e.shiftKey)) return true;
      e.preventDefault();
      if (e.type === 'keydown' && term.hasSelection()) {
        void navigator.clipboard?.writeText(term.getSelection());
        term.clearSelection();
      }
      return false;
    });
    term.onData((d) => {
      if (!whole) return type(d);
      const { echo, send } = lines.type(d);
      term.write(echo);
      if (send) type(send);
    });
    term.onResize((s) => { size = s; void flush(); });
    const resize = new ResizeObserver(() => { if (box.current?.clientWidth) fit.fit(); });
    resize.observe(box.current!);

    const open = (elevate: boolean) =>
      unwrap(api.POST('/api/v1/devices/{id}/terminal', { params: { path: { id } }, body: { cols: term.cols, rows: term.rows, elevate } })).then((o) => o.id);
    const output = (of: string, after: number) =>
      unwrap(api.GET('/api/v1/terminals/{id}/output', { params: { path: { id: of }, query: { after } } }));
    const close = (which: string) => { void api.DELETE('/api/v1/terminals/{id}', { params: { path: { id: which } } }); };

    /** Shows one session until it ends, the page is left or another one takes its place. */
    const follow = async (mine: string) => {
      session = mine;
      const over = () => left || session !== mine;
      let end = '';
      try {
        void flush();
        let after = -1; // which is answered as soon as the shell is there
        let failures = 0;
        while (!over()) {
          let o;
          try {
            o = await output(mine, after);
            failures = 0;
          } catch (e) {
            if (over()) return;
            if ((e instanceof ApiError && e.status === 404) || ++failures > 5) throw e;
            await new Promise((r) => setTimeout(r, failures * 1000));
            continue;
          }
          if (over()) return;
          if (o.started) {
            whole = o.line;
            term.options.convertEol = o.line;
            setRights(o.rights ?? (o.line ? 'app' : ''));
            setState('open');
            after = o.next;
          }
          if (o.data) term.write(fromBase64(o.data));
          if (o.ended) { end = o.why ?? ''; break; }
        }
      } catch (e) {
        end = errorText(e);
      }
      if (over()) return;
      session = '';
      setWhy(end);
      setState('ended');
    };

    // The shell with more rights is a session of its own. The one in use stays until that is there.
    elevate.current = async () => {
      setRaising(true);
      setRefused('');
      let next = '', no = '';
      try {
        next = await open(true);
        let o;
        do o = await output(next, -1); while (!left && !o.started && !o.ended);
        if (o.ended) no = o.why || 'lost';
        else if (o.line) no = 'adb_old_app'; // which doesn't know the wish and opened a plain one
      } catch (e) {
        no = errorText(e);
      }
      if (left || no) {
        if (next) close(next);
        if (left) return;
        setRefused(no);
      } else {
        const old = session;
        typed = new Uint8Array();
        size = { cols: term.cols, rows: term.rows };
        term.reset();
        void follow(next);
        if (old) close(old);
        term.focus();
      }
      setRaising(false);
    };

    const run = async () => {
      let first;
      try {
        first = await open(false);
      } catch (e) {
        if (left) return;
        setWhy(errorText(e));
        setState('ended');
        return;
      }
      if (left) close(first);
      else await follow(first);
    };
    void run();
    return () => {
      left = true;
      resize.disconnect();
      term.dispose();
      if (session) close(session);
    };
  }, [id, round]);

  const known = ['no_answer', 'lost', 'left', 'closed', 'adb_android', 'adb_unpaired', 'adb_no_wifi', 'adb_network', 'adb_refused', 'adb_timeout', 'adb_old_app'];
  const reason = (r: string) => (known.includes(r) ? t(`term.why.${r as 'lost'}`) : r);
  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <Text size="xs" c="dimmed">{state === 'opening' ? t('files.waiting') : t('term.told')}</Text>
        {state === 'ended' && <Button size="compact-sm" onClick={() => { setState('opening'); setWhy(''); setRefused(''); setRound(round + 1); }}>{t('term.again')}</Button>}
      </Group>
      {rights === 'root' && state === 'open' && <Alert color="red" p="xs">{t('term.root')}</Alert>}
      {rights === 'app' && state === 'open' && os === 'android' && (
        <Alert color="yellow">
          <Group justify="space-between" wrap="nowrap" align="flex-start">
            <Stack gap={4}>
              <Text size="sm">{t('term.plain')}</Text>
              {refused && <Text size="sm" fw={600} role="status">{t('term.notElevated', { why: reason(refused) })}</Text>}
            </Stack>
            <Button size="compact-sm" loading={raising} onClick={() => void elevate.current?.()} style={{ flexShrink: 0 }}>{t('term.elevate')}</Button>
          </Group>
        </Alert>
      )}
      {state === 'ended' && <Alert color="blue">{why ? reason(why) : t('term.ended')}</Alert>}
      <div ref={box} role="group" aria-label={t('dev.tab.terminal')} style={{ height: '55vh', background: '#101418', padding: 6, borderRadius: 4, overflow: 'hidden' }} />
    </Stack>
  );
}
