import { Alert, Button, Code, FileInput, Group, List, Radio, Select, Stack, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { Adb, AdbDaemonTransport } from '@yume-chan/adb';
import AdbWebCredentialStore from '@yume-chan/adb-credential-web';
import { AdbDaemonWebUsbDeviceManager } from '@yume-chan/adb-daemon-webusb';
import { PackageManager } from '@yume-chan/android-bin';
import { ReadableStream } from '@yume-chan/stream-extra';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { minAndroid } from '../kit/support';
import { api, unwrap } from '../api/client';
import { useConfirm } from '../kit/KtConfirm';
import { askForRoot, fill, guide, isOwner, looksFailed, pairOverCable, preflight, removeCopies, setupCommands, sh, type AndroidUser, type Preflight } from '../lib/adbSetup';
import { useAppId } from '../lib/appId';

type Phase = 'idle' | 'busy' | 'checked' | 'done';
type Line = { text: string; color?: string };

/** The choice to add the device as one the server doesn't know yet. */
const NEW = 'new';

/**
 * Sets up a device as Device Owner over USB from the browser (WebUSB, Chromium only): checks
 * accounts and users, installs the app, runs the shared setup commands and verifies the result.
 * A device that has the app under another name is moved: the old one lets go and is removed, and the
 * new one takes over its record. With `device` it is that record from the start.
 */
export function UsbSetup({ device }: { device?: { id: string; name: string } }) {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const pkg = useAppId().data?.packageName;
  const known = useQuery({ queryKey: ['devices', 'android', 'usb'], enabled: !device, queryFn: () => unwrap(api.GET('/api/v1/devices', { params: { query: { os: 'android' } } })) });
  const manager = AdbDaemonWebUsbDeviceManager.BROWSER;
  const adb = useRef<Adb | null>(null);
  const [phase, setPhase] = useState<Phase>('idle');
  const [log, setLog] = useState<Line[]>([]);
  const [pre, setPre] = useState<Preflight | null>(null);
  const [source, setSource] = useState<'server' | 'file' | 'skip'>('server');
  const [file, setFile] = useState<File | null>(null);
  const [record, setRecord] = useState<string | null>(null);
  const [rootLeft, setRootLeft] = useState(false);
  const say = (text: string, color?: string) => setLog((l) => [...l, { text, color }]);

  useEffect(() => {
    return () => void adb.current?.close();
  }, []);

  const devices = (known.data ?? []).filter((d) => !d.parentId);

  if (!manager) {
    return (
      <Alert color="yellow">{t('usb.unsupported')}</Alert>
    );
  }

  async function connect() {
    setPhase('busy');
    setLog([]);
    try {
      const device = await manager!.requestDevice();
      if (!device) return setPhase('idle');
      say(t('usb.connecting', { name: device.name }));
      let connection;
      try {
        connection = await device.connect();
      } catch (e) {
        throw new Error(`${(e as Error).message}. ${t('usb.adbBusy')}`, { cause: e });
      }
      say(t('usb.approve'));
      const transport = await AdbDaemonTransport.authenticate({
        serial: device.serial,
        connection,
        credentialStore: new AdbWebCredentialStore('Device setup'),
      });
      adb.current = new Adb(transport);
      await check();
    } catch (e) {
      say((e as Error).message, 'red');
      setPhase('idle');
    }
  }

  async function check() {
    const p = await preflight(adb.current!, pkg!);
    setPre(p);
    setRootLeft(false);
    if (p.copies.length) {
      const same = devices.filter((d) => d.model === p.model);
      setRecord((v) => v ?? (same.length === 1 ? same[0].id : null));
    }
    say(t('usb.connected', { model: p.model, version: minAndroid(p.sdk) }), 'green');
    if (p.installed && source !== 'server') setSource('skip');
    setPhase('checked');
  }

  // With a record of its own, also this server's app is taken off first, whatever state it is in.
  const old = pre ? [...pre.copies, ...(device && pre.installed ? [pkg!] : [])] : [];
  const again = device?.id ?? (record && record !== NEW ? record : undefined);
  const moving = !!device || old.length > 0;
  const setUp = !!pre?.ownerSet && !device;
  const blocked = !!pre && (pre.accounts.length > 0 || pre.extraUsers.length > 0);

  async function removeUsers(users: AndroidUser[]) {
    if (!(await confirm({ title: t('usb.removeUsers'), body: t('usb.removeUsersBody'), list: users.map((u) => ({ id: u.id, label: u.name })), listTitle: t('usb.usersList'), confirmLabel: t('usb.removeUsers'), danger: true }))) return;
    setPhase('busy');
    try {
      for (const u of users) {
        const out = await sh(adb.current!, guide.remove.user.replace('{{user}}', u.id));
        if (looksFailed(out)) say(`${u.name}: ${out}`, 'red');
      }
      await check();
    } catch (e) {
      say((e as Error).message, 'red');
      setPhase('checked');
    }
  }

  async function root(a: Adb, name: string) {
    const manager = guide.root.managers.find((m) => m.name === name);
    say(t(manager && !manager.asks ? 'usb.rootList' : 'usb.rootAsk', { manager: name || t('usb.rootManager') }));
    const why = await askForRoot((c) => sh(a, c), pkg!).catch((e) => (e as Error).message);
    setRootLeft(!!why);
    if (why) say(t('usb.rootNo', { why }), 'yellow');
    else say(t('usb.rootYes'), 'green');
  }

  /** The app of this server with a code in it, for a new device or for the record it had. */
  async function download() {
    say(t('usb.downloading'));
    const res = await api.POST('/api/v1/enrollments/app', { body: { os: 'android', deviceId: again }, parseAs: 'arrayBuffer' });
    if (!res.response.ok || !res.data) throw new Error(t(res.response.status === 404 ? 'usb.noPackage' : 'errors.unknown'));
    return new Uint8Array(res.data as unknown as ArrayBuffer);
  }

  async function install(a: Adb) {
    let bytes: Uint8Array;
    // First of all, so that nothing is taken off a device that then gets nothing.
    if (moving || source === 'server') bytes = await download();
    else if (source === 'file' && file) bytes = new Uint8Array(await file.arrayBuffer());
    else return;
    if (old.length) {
      say(t('usb.lettingGo'));
      const release = again ? () => unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: again } }, body: { kind: 'offboard', payload: { keepRecord: true } } })) : undefined;
      if (await removeCopies((c) => sh(a, c), old, release)) throw new Error(t('usb.stillInControl'));
      say(t('usb.oldGone'), 'green');
    }
    say(t('usb.installing', { size: Math.round(bytes.length / 1e6) }));
    const stream = new ReadableStream<Uint8Array>({
      start(c) {
        c.enqueue(bytes);
        c.close();
      },
    });
    await new PackageManager(a).installStream(bytes.length, stream);
    say(t('usb.installed'), 'green');
  }

  /** Full setup; with extrasOnly (the app is already device owner) only the other grants run. */
  async function run(extrasOnly = false) {
    const a = adb.current!;
    setPhase('busy');
    try {
      if (!extrasOnly) await install(a);
      const skipped: string[] = [];
      for (const c of setupCommands(pkg!).filter((c) => !(extrasOnly && c.id === 'device_owner'))) {
        say(`${c.label}…`);
        const out = await sh(a, c.command);
        if (looksFailed(out)) {
          if (c.required) throw new Error(out.includes('already some accounts') ? `${out.split('\n')[0]} ${t('usb.accountsStale')}` : out);
          skipped.push(c.label);
          say(t('usb.skipped', { why: out }), 'yellow');
        }
      }
      const owner = await sh(a, fill(guide.checks.owner, pkg!));
      if (!isOwner(owner, pkg!)) throw new Error(t('usb.notOwner'));
      await sh(a, fill(guide.launch, pkg!));
      if (pre!.sdk >= guide.pairing.minSdk) {
        say(t('usb.pairing'));
        const why = await pairOverCable((c) => sh(a, c), pkg!).catch((e) => (e as Error).message);
        if (why === '') say(t('usb.paired'), 'green');
        else say(t('usb.notPaired', { why: why === 'no_wifi' ? t('usb.noWifi') : why }), 'yellow');
      }
      if (pre!.root !== null) await root(a, pre!.root);
      say(t('usb.done'), 'green');
      if (skipped.length > 0)
        say(t('usb.notOn', { list: skipped.join('; ') }), 'yellow');
      setPhase('done');
    } catch (e) {
      say(t('usb.stopped', { why: (e as Error).message }), 'red');
      setPhase('checked');
    }
  }

  const ready = pre && !setUp && !blocked && (moving ? !!device || !!record : (source !== 'file' || file) && (source !== 'skip' || pre.installed));
  const busy = phase === 'busy';

  return (
    <Stack>
      <Text size="sm">
        {device ? t('usb.introAgain', { name: device.name }) : t('usb.intro')}
      </Text>
      <Group>
        <Button onClick={connect} disabled={!pkg} loading={busy && !pre}>
          {t(pre ? 'usb.another' : 'usb.connect')}
        </Button>
        {pre && !busy && (
          <Button variant="default" onClick={() => check().catch((e) => say((e as Error).message, 'red'))}>
            {t('usb.check')}
          </Button>
        )}
      </Group>

      {pre && (
        <Stack gap="xs">
          {setUp && <Alert color="green">{t('usb.already')}</Alert>}
          {setUp && (
            <Button onClick={() => run(true)} disabled={busy} loading={busy} w="fit-content">
              {t('usb.extras')}
            </Button>
          )}
          {pre.accounts.length > 0 && (
            <Alert color="red" title={t('usb.accounts')}>
              <List size="sm">
                {pre.accounts.map((a) => (
                  <List.Item key={a}>{a}</List.Item>
                ))}
              </List>
              <Text size="sm">{t('usb.accountsHint')}</Text>
              <Button mt="xs" size="compact-sm" variant="light" disabled={busy} onClick={() => sh(adb.current!, guide.remove.accounts).catch((e) => say((e as Error).message, 'red'))}>{t('usb.openAccounts')}</Button>
            </Alert>
          )}
          {pre.extraUsers.length > 0 && (
            <Alert color="red" title={t('usb.users')}>
              <List size="sm">{pre.extraUsers.map((u) => <List.Item key={u.id}>{u.name}</List.Item>)}</List>
              <Text size="sm">{t('usb.usersHint')}</Text>
              <Button mt="xs" size="compact-sm" color="red" variant="light" disabled={busy} onClick={() => void removeUsers(pre.extraUsers)}>{t('usb.removeUsers')}</Button>
            </Alert>
          )}
          {blocked && old.length > 0 && <Text size="sm" c="dimmed">{t('usb.rulesBlock')}</Text>}
          {old.length > 0 && <Alert color="blue" title={t('usb.old')}>{t('usb.oldText')}</Alert>}
          {!device && moving && !setUp && (
            <Select
              label={t('usb.which')} description={t('usb.whichHint')} placeholder={t('usb.whichChoose')} value={record} onChange={setRecord} allowDeselect={false} searchable
              data={[{ value: NEW, label: t('usb.whichNew') }, ...devices.map((d) => ({ value: d.id, label: `${d.name} (${d.manufacturer} ${d.model})` }))]}
            />
          )}
          {!setUp && !moving && (
            <Radio.Group label={t('usb.app')} value={source} onChange={(v) => setSource(v as typeof source)}>
              <Stack gap={4} mt={4}>
                <Radio
                  value="server"
                  label={t('usb.fromServer')}
                />
                <Radio value="file" label={t('usb.fromFile')} />
                <Radio value="skip" label={t('usb.skip')} disabled={!pre.installed} />
              </Stack>
            </Radio.Group>
          )}
          {source === 'file' && !setUp && !moving && <FileInput accept=".apk" placeholder={t('usb.choose')} value={file} onChange={setFile} />}
          {!setUp && phase !== 'done' && (
            <Button onClick={() => run()} disabled={!ready || busy} loading={busy} w="fit-content">
              {t(old.length > 0 ? 'usb.move' : 'usb.setup')}
            </Button>
          )}
          {rootLeft && !busy && <Button variant="light" w="fit-content" onClick={() => void root(adb.current!, pre.root ?? '')}>{t('usb.rootAgain')}</Button>}
        </Stack>
      )}

      {log.length > 0 && (
        <Code block>
          {log.map((l, i) => (
            <Text key={i} size="xs" c={l.color} component="div">
              {l.text}
            </Text>
          ))}
        </Code>
      )}
    </Stack>
  );
}
