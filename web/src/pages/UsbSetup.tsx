import { Alert, Button, Code, FileInput, Group, List, Radio, Stack, Text } from '@mantine/core';
import { Adb, AdbDaemonTransport } from '@yume-chan/adb';
import AdbWebCredentialStore from '@yume-chan/adb-credential-web';
import { AdbDaemonWebUsbDeviceManager } from '@yume-chan/adb-daemon-webusb';
import { PackageManager } from '@yume-chan/android-bin';
import { ReadableStream } from '@yume-chan/stream-extra';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { minAndroid } from '../kit/support';
import { api } from '../api/client';
import { fill, guide, looksFailed, pairOverCable, preflight, setupCommands, sh, type Preflight } from '../lib/adbSetup';

type Phase = 'idle' | 'busy' | 'checked' | 'done';
type Line = { text: string; color?: string };

const pkg = guide.defaultPackage;

/**
 * Sets up a device as Device Owner over USB from the browser (WebUSB, Chromium only): checks
 * accounts and users, installs the app, runs the shared setup commands and verifies the result.
 */
export function UsbSetup() {
  const { t } = useTranslation();
  const manager = AdbDaemonWebUsbDeviceManager.BROWSER;
  const adb = useRef<Adb | null>(null);
  const [phase, setPhase] = useState<Phase>('idle');
  const [log, setLog] = useState<Line[]>([]);
  const [pre, setPre] = useState<Preflight | null>(null);
  const [source, setSource] = useState<'server' | 'file' | 'skip'>('server');
  const [file, setFile] = useState<File | null>(null);
  const say = (text: string, color?: string) => setLog((l) => [...l, { text, color }]);

  useEffect(() => {
    return () => void adb.current?.close();
  }, []);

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
    const p = await preflight(adb.current!, pkg);
    setPre(p);
    say(t('usb.connected', { model: p.model, version: minAndroid(p.sdk) }), 'green');
    if (p.installed && source !== 'server') setSource('skip');
    setPhase('checked');
  }

  const blockers = pre ? [...(pre.accounts.length ? ['accounts'] : []), ...(pre.users > 1 ? ['users'] : [])] : [];

  async function install(a: Adb) {
    let bytes: Uint8Array;
    if (source === 'server') {
      say(t('usb.downloading'));
      const res = await api.POST('/api/v1/enrollments/app', { body: { os: 'android' }, parseAs: 'arrayBuffer' });
      if (!res.response.ok || !res.data) throw new Error(t(res.response.status === 404 ? 'usb.noPackage' : 'errors.unknown'));
      bytes = new Uint8Array(res.data as unknown as ArrayBuffer);
    } else if (source === 'file' && file) {
      bytes = new Uint8Array(await file.arrayBuffer());
    } else {
      return;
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
      for (const c of setupCommands(pkg).filter((c) => !(extrasOnly && c.id === 'device_owner'))) {
        say(`${c.label}…`);
        const out = await sh(a, c.command);
        if (looksFailed(out)) {
          if (c.required) throw new Error(out.includes('already some accounts') ? `${out.split('\n')[0]} ${t('usb.accountsStale')}` : out);
          skipped.push(c.label);
          say(t('usb.skipped', { why: out }), 'yellow');
        }
      }
      const owner = await sh(a, fill(guide.checks.owner, pkg));
      if (!owner.includes(pkg)) throw new Error(t('usb.notOwner'));
      await sh(a, fill(guide.launch, pkg));
      if (pre!.sdk >= guide.pairing.minSdk) {
        say(t('usb.pairing'));
        const why = await pairOverCable((c) => sh(a, c), pkg).catch((e) => (e as Error).message);
        if (why === '') say(t('usb.paired'), 'green');
        else say(t('usb.notPaired', { why: why === 'no_wifi' ? t('usb.noWifi') : why }), 'yellow');
      }
      say(t('usb.done'), 'green');
      if (skipped.length > 0)
        say(t('usb.notOn', { list: skipped.join('; ') }), 'yellow');
      setPhase('done');
    } catch (e) {
      say(t('usb.stopped', { why: (e as Error).message }), 'red');
      setPhase('checked');
    }
  }

  const ready = pre && !pre.ownerSet && blockers.length === 0 && (source !== 'file' || file) && (source !== 'skip' || pre.installed);

  return (
    <Stack>
      <Text size="sm">
        {t('usb.intro')}
      </Text>
      <Group>
        <Button onClick={connect} loading={phase === 'busy' && !pre}>
          {t(pre ? 'usb.another' : 'usb.connect')}
        </Button>
        {pre && phase !== 'busy' && (
          <Button variant="default" onClick={() => check().catch((e) => say((e as Error).message, 'red'))}>
            {t('usb.check')}
          </Button>
        )}
      </Group>

      {pre && (
        <Stack gap="xs">
          {pre.ownerSet && <Alert color="green">{t('usb.already')}</Alert>}
          {pre.ownerSet && (
            <Button onClick={() => run(true)} disabled={phase === 'busy'} loading={phase === 'busy'} w="fit-content">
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
              {t('usb.accountsHint')}
            </Alert>
          )}
          {pre.users > 1 && (
            <Alert color="red">
              {t('usb.users', { count: pre.users })}
            </Alert>
          )}
          {!pre.ownerSet && (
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
          {source === 'file' && !pre.ownerSet && <FileInput accept=".apk" placeholder={t('usb.choose')} value={file} onChange={setFile} />}
          {!pre.ownerSet && (
            <Button onClick={() => run()} disabled={!ready || phase === 'busy'} loading={phase === 'busy'} w="fit-content">
              {t('usb.setup')}
            </Button>
          )}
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
