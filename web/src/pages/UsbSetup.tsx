import { Alert, Button, Code, FileInput, Group, List, Radio, Stack, Text } from '@mantine/core';
import { Adb, AdbDaemonTransport } from '@yume-chan/adb';
import AdbWebCredentialStore from '@yume-chan/adb-credential-web';
import { AdbDaemonWebUsbDeviceManager } from '@yume-chan/adb-daemon-webusb';
import { PackageManager } from '@yume-chan/android-bin';
import { ReadableStream } from '@yume-chan/stream-extra';
import { useEffect, useRef, useState } from 'react';
import { api, unwrap } from '../api/client';
import { fill, guide, looksFailed, preflight, setupCommands, sh, type Preflight } from './adbSetup';

type Phase = 'idle' | 'busy' | 'checked' | 'done';
type Line = { text: string; color?: string };

const pkg = guide.defaultPackage;

/**
 * Sets up a tablet as Device Owner over USB from the browser (WebUSB, Chromium only): checks
 * accounts and users, installs the app, runs the shared setup commands and verifies the result.
 */
export function UsbSetup() {
  const manager = AdbDaemonWebUsbDeviceManager.BROWSER;
  const adb = useRef<Adb | null>(null);
  const [phase, setPhase] = useState<Phase>('idle');
  const [log, setLog] = useState<Line[]>([]);
  const [pre, setPre] = useState<Preflight | null>(null);
  const [serverApk, setServerApk] = useState(false);
  const [source, setSource] = useState<'server' | 'file' | 'skip'>('file');
  const [file, setFile] = useState<File | null>(null);
  const say = (text: string, color?: string) => setLog((l) => [...l, { text, color }]);

  useEffect(() => {
    unwrap(api.GET('/api/v1/downloads/apk'))
      .then((s) => {
        setServerApk(s.available);
        if (s.available) setSource('server');
      })
      .catch(() => {});
    return () => void adb.current?.close();
  }, []);

  if (!manager) {
    return (
      <Alert color="yellow">
        This browser can't use USB devices. Use Chrome or Edge on a computer (or Chrome on Android), or run the commands below from a computer with
        adb.
      </Alert>
    );
  }

  async function connect() {
    setPhase('busy');
    setLog([]);
    try {
      const device = await manager!.requestDevice();
      if (!device) return setPhase('idle');
      say(`Connecting to ${device.name}…`);
      let connection;
      try {
        connection = await device.connect();
      } catch (e) {
        throw new Error(`${(e as Error).message}. If adb is running on this computer, run "adb kill-server" and try again.`);
      }
      say('Approve "Allow USB debugging" on the tablet if it asks.');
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
    say(`Connected: ${p.model}, Android API ${p.sdk}.`, 'green');
    if (p.installed && source !== 'server') setSource('skip');
    setPhase('checked');
  }

  const blockers = pre ? [...(pre.accounts.length ? ['accounts'] : []), ...(pre.users > 1 ? ['users'] : [])] : [];

  async function install(a: Adb) {
    let bytes: Uint8Array;
    if (source === 'server') {
      say('Downloading the preconfigured app from this server…');
      const res = await api.POST('/api/v1/downloads/apk/stamped', { body: {}, parseAs: 'arrayBuffer' });
      if (!res.response.ok || !res.data) throw new Error(`Download failed (${res.response.status})`);
      bytes = new Uint8Array(res.data as ArrayBuffer);
    } else if (source === 'file' && file) {
      bytes = new Uint8Array(await file.arrayBuffer());
    } else {
      return;
    }
    say(`Installing the app (${Math.round(bytes.length / 1e6)} MB)…`);
    const stream = new ReadableStream<Uint8Array>({
      start(c) {
        c.enqueue(bytes);
        c.close();
      },
    });
    await new PackageManager(a).installStream(bytes.length, stream);
    say('App installed.', 'green');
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
          if (c.required) throw new Error(out);
          skipped.push(c.label);
          say(`Skipped: ${out}`, 'yellow');
        }
      }
      const owner = await sh(a, fill(guide.checks.owner, pkg));
      if (!owner.includes(pkg)) throw new Error('The tablet does not report the app as device owner.');
      await sh(a, fill(guide.launch, pkg));
      say('Done. The app has full control and is open on the tablet. You can add accounts back now.', 'green');
      if (skipped.length > 0)
        say(
          `Not turned on (this device or Android version refused; the app's Admin mode has a button for each it supports): ${skipped.join('; ')}`,
          'yellow',
        );
      setPhase('done');
    } catch (e) {
      say(`Stopped: ${(e as Error).message}`, 'red');
      setPhase('checked');
    }
  }

  const ready = pre && !pre.ownerSet && blockers.length === 0 && (source !== 'file' || file) && (source !== 'skip' || pre.installed);

  return (
    <Stack>
      <Text size="sm">
        Plug the tablet into this computer with USB debugging on (Settings &gt; Developer options), then connect. Works on Android 8 and newer.
      </Text>
      <Group>
        <Button onClick={connect} loading={phase === 'busy' && !pre}>
          {pre ? 'Connect another tablet' : 'Connect tablet'}
        </Button>
        {pre && phase !== 'busy' && (
          <Button variant="default" onClick={() => check().catch((e) => say((e as Error).message, 'red'))}>
            Check again
          </Button>
        )}
      </Group>

      {pre && (
        <Stack gap="xs">
          {pre.ownerSet && <Alert color="green">The app is already the device owner on this tablet.</Alert>}
          {pre.ownerSet && (
            <Button onClick={() => run(true)} disabled={phase === 'busy'} loading={phase === 'busy'} w="fit-content">
              Turn on everything else (accessibility, call screening, permissions, background running)
            </Button>
          )}
          {pre.accounts.length > 0 && (
            <Alert color="red" title="Remove these accounts first">
              <List size="sm">
                {pre.accounts.map((a) => (
                  <List.Item key={a}>{a}</List.Item>
                ))}
              </List>
              Settings &gt; Accounts (or Passwords &amp; accounts). You can add them back after setup.
            </Alert>
          )}
          {pre.users > 1 && (
            <Alert color="red">
              This tablet has {pre.users} users or a work profile. Remove the extra ones first (Settings &gt; System &gt; Multiple users).
            </Alert>
          )}
          {!pre.ownerSet && (
            <Radio.Group label="App to install" value={source} onChange={(v) => setSource(v as typeof source)}>
              <Stack gap={4} mt={4}>
                <Radio
                  value="server"
                  label="Preconfigured for this server"
                  disabled={!serverApk}
                  description={serverApk ? undefined : 'No release APK on the server yet'}
                />
                <Radio value="file" label="An APK file from this computer" />
                <Radio value="skip" label="Already installed" disabled={!pre.installed} />
              </Stack>
            </Radio.Group>
          )}
          {source === 'file' && !pre.ownerSet && <FileInput accept=".apk" placeholder="Choose the APK" value={file} onChange={setFile} />}
          {!pre.ownerSet && (
            <Button onClick={() => run()} disabled={!ready || phase === 'busy'} loading={phase === 'busy'} w="fit-content">
              Set up full control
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

/** The same commands for running by hand from a computer. */
export function ManualCommands() {
  return (
    <Stack gap={4}>
      <Text size="sm">With the tablet connected to a computer that has adb (Android platform tools):</Text>
      <Code block>
        {setupCommands()
          .map((c) => `adb shell ${c.command}`)
          .join('\n')}
      </Code>
    </Stack>
  );
}
