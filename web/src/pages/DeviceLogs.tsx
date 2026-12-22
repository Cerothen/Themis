import { Badge, Box, Button, Group, Select, Stack, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation } from '@tanstack/react-query';
import { useVirtualizer } from '@tanstack/react-virtual';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { copyText } from '../lib/clipboard';
import { saveText } from '../lib/download';
import { useFormat } from '../lib/format';
import { LEVELS, append, empty, filterLog, levelOf, type LogState } from '../lib/deviceLog';

const LINE = 18;
const COLORS: Record<string, string> = { E: 'red', W: 'orange', D: 'dimmed' };

/** The app log of a device on a debug build: live, with everything the device kept before. */
export function DeviceLogsPanel({ id, name }: { id: string; name: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const [log, setLog] = useState<LogState>(empty);
  const [receiving, setReceiving] = useState(false);
  const [at, setAt] = useState<string>();
  const [error, setError] = useState('');
  const [find, setFind] = useState('');
  const [level, setLevel] = useState('D');
  const [follow, setFollow] = useState(true);
  const box = useRef<HTMLDivElement>(null);

  const ask = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id } }, body: { kind: 'start_logs' } })),
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const { mutate } = ask;
  useEffect(() => { mutate(); }, [id, mutate]);

  // One request after the other: each asks for what is newer than the last line held.
  useEffect(() => {
    let stop = false;
    let timer: ReturnType<typeof setTimeout>;
    let have = empty;
    const next = async () => {
      try {
        const p = await unwrap(api.GET('/api/v1/devices/{id}/logs', { params: { path: { id }, query: { epoch: have.epoch, after: have.next } } }));
        if (stop) return;
        const now = append(have, { epoch: p.epoch, next: p.next, lines: p.lines ?? [] });
        if (now !== have) { have = now; setLog(now); }
        setReceiving(p.receiving);
        setAt(p.at);
        setError('');
      } catch (e) {
        if (stop) return;
        setReceiving(false);
        setError(errorText(e));
      }
      timer = setTimeout(() => void next(), 1000);
    };
    void next();
    return () => { stop = true; clearTimeout(timer); };
  }, [id]);

  const shown = useMemo(() => filterLog(log.lines, level, find), [log.lines, level, find]);
  const rows = useVirtualizer({ count: shown.length, getScrollElement: () => box.current, estimateSize: () => LINE, overscan: 30 });
  useEffect(() => { if (follow && box.current) box.current.scrollTop = box.current.scrollHeight; }, [follow, shown]);

  const all = () => log.lines.map((l) => l.text).join('\n');
  const copy = async () => {
    const ok = await copyText(all());
    notifications.show(ok ? { message: t('dev.logs.copied', { count: log.lines.length }), color: 'green' } : { message: t('dev.logs.copyFailed'), color: 'red' });
  };
  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <Group gap="xs">
          <Badge color={receiving ? 'green' : 'gray'}>{receiving ? t('dev.logs.live') : t('dev.logs.waiting')}</Badge>
          <Text size="xs" c="dimmed">{t('dev.logs.lines', { count: log.lines.length })}{!receiving && at ? ` · ${fmt.relative(at)}` : ''}</Text>
          {!receiving && <Button size="compact-xs" variant="subtle" loading={ask.isPending} onClick={() => mutate()}>{t('dev.logs.ask')}</Button>}
        </Group>
        <Group gap="xs">
          <Button size="xs" onClick={() => void copy()} disabled={!log.lines.length}>{t('dev.logs.copyAll')}</Button>
          <Button size="xs" variant="default" onClick={() => saveText(`${name || id}.log`, all())} disabled={!log.lines.length}>{t('dev.logs.download')}</Button>
        </Group>
      </Group>
      {error && <Text size="sm" c="red">{error}</Text>}
      <Group gap="xs" wrap="nowrap">
        <TextInput flex={1} size="xs" aria-label={t('dev.logs.find')} placeholder={t('dev.logs.find')} value={find} onChange={(e) => setFind(e.currentTarget.value)} />
        <Select size="xs" w={170} aria-label={t('dev.logs.level')} allowDeselect={false} value={level} onChange={(v) => v && setLevel(v)}
          data={LEVELS.map((l) => ({ value: l, label: t(`dev.logs.level_${l}`) }))} />
      </Group>
      <Box
        ref={box} role="log" aria-label={t('dev.tab.logs')} tabIndex={0} h="55vh"
        onScroll={(e) => { const b = e.currentTarget; setFollow(b.scrollHeight - b.scrollTop - b.clientHeight < 2 * LINE); }}
        style={{ overflow: 'auto', fontFamily: 'monospace', fontSize: 12, border: '1px solid var(--mantine-color-default-border)', borderRadius: 4 }}
      >
        <div style={{ height: rows.getTotalSize(), position: 'relative', minWidth: 'max-content' }}>
          {rows.getVirtualItems().map((v) => {
            const l = shown[v.index];
            return <Text key={v.key} component="div" inherit c={COLORS[levelOf(l)]} px="xs" style={{ position: 'absolute', top: v.start, height: LINE, lineHeight: `${LINE}px`, whiteSpace: 'pre' }}>{l.text}</Text>;
          })}
        </div>
      </Box>
      {!follow && <Group justify="center"><Button size="xs" variant="light" onClick={() => setFollow(true)}>{t('dev.logs.newest')}</Button></Group>}
      <Text size="xs" c="dimmed">{t('dev.logs.hint')}</Text>
    </Stack>
  );
}
