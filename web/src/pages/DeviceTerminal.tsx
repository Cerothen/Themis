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
export default function DeviceTerminal({ id }: { id: string }) {
  const { t } = useTranslation();
  const box = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<'opening' | 'open' | 'ended'>('opening');
  const [why, setWhy] = useState('');
  const [line, setLine] = useState(false);
  const [round, setRound] = useState(0);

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
    term.onData((d) => {
      if (!whole) return type(d);
      const { echo, send } = lines.type(d);
      term.write(echo);
      if (send) type(send);
    });
    term.onResize((s) => { size = s; void flush(); });
    const resize = new ResizeObserver(() => { if (box.current?.clientWidth) fit.fit(); });
    resize.observe(box.current!);

    const run = async () => {
      let end = '';
      try {
        const opened = await unwrap(api.POST('/api/v1/devices/{id}/terminal', { params: { path: { id } }, body: { cols: term.cols, rows: term.rows } }));
        if (left) { void api.DELETE('/api/v1/terminals/{id}', { params: { path: { id: opened.id } } }); return; }
        session = opened.id;
        void flush();
        let after = -1; // which is answered as soon as the shell is there
        let failures = 0;
        while (!left) {
          let o;
          try {
            o = await unwrap(api.GET('/api/v1/terminals/{id}/output', { params: { path: { id: session }, query: { after } } }));
            failures = 0;
          } catch (e) {
            if ((e instanceof ApiError && e.status === 404) || ++failures > 5) throw e;
            await new Promise((r) => setTimeout(r, failures * 1000));
            continue;
          }
          if (left) return;
          if (o.started) {
            whole = o.line;
            term.options.convertEol = o.line;
            setLine(o.line);
            setState('open');
            after = o.next;
          }
          if (o.data) term.write(fromBase64(o.data));
          if (o.ended) { end = o.why ?? ''; break; }
        }
      } catch (e) {
        end = errorText(e);
      }
      if (left) return;
      session = '';
      setWhy(end);
      setState('ended');
    };
    void run();
    return () => {
      left = true;
      resize.disconnect();
      term.dispose();
      if (session) void api.DELETE('/api/v1/terminals/{id}', { params: { path: { id: session } } });
    };
  }, [id, round]);

  const known = ['no_answer', 'lost', 'left', 'closed'];
  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <Text size="xs" c="dimmed">{state === 'opening' ? t('files.waiting') : t('term.told')}</Text>
        {state === 'ended' && <Button size="compact-sm" onClick={() => { setState('opening'); setWhy(''); setRound(round + 1); }}>{t('term.again')}</Button>}
      </Group>
      {line && state === 'open' && <Alert color="yellow">{t('term.plain')}</Alert>}
      {state === 'ended' && <Alert color="blue">{!why ? t('term.ended') : known.includes(why) ? t(`term.why.${why as 'lost'}`) : why}</Alert>}
      <div ref={box} role="group" aria-label={t('dev.tab.terminal')} style={{ height: '55vh', background: '#101418', padding: 6, borderRadius: 4, overflow: 'hidden' }} />
    </Stack>
  );
}
