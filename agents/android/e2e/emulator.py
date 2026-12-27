#!/usr/bin/env python3
"""Runs the real app on an Android emulator against a real server: setup, blocking, staying alive,
live view, calls, logs and removal. Everything runs for real except the maker's own changes to
Android, which only a real device has.

Needs: a booted emulator (adb sees exactly one device), the server binary, a debug APK, and the
Android SDK (ANDROID_HOME). It starts its own server with sample data and removes the app at the end.

  emulator.py --server dist/themis --apk app/build/outputs/apk/debug/app-debug.apk [--only step,step]
"""
import argparse, base64, calendar, glob, http.cookiejar, json, os, re, shutil, signal, socket, ssl, struct, subprocess, sys, tempfile, time, zipfile
import urllib.error, urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
CLS = "io.github.cerothen.themis.agent"
PKG = ""  # what the server of this run calls the app
GAME = "com.example.game"
SETTINGS = "com.android.settings"
PUSH = "com.example.push"
PORT = int(os.environ.get("THEMIS_E2E_PORT", 18991))  # with ANDROID_SERIAL, for runs side by side
SDK = os.environ.get("ANDROID_HOME", "/opt/android-sdk")
GUIDE = json.load(open(HERE + "/../../../shared/guides/device-owner.json"))
results = []


def check(name, ok, detail=""):
    results.append((name, bool(ok)))
    print(f"{'ok  ' if ok else 'FAIL'} {name}{f' ({detail})' if detail else ''}", flush=True)
    return ok


def wait(want, seconds=30, every=0.5):
    """Polls until want() is true; the value it ended with."""
    end = time.time() + seconds
    while True:
        v = want()
        if v or time.time() > end:
            return v
        time.sleep(every)


# --- device -----------------------------------------------------------------------------------
def adb(*args, timeout=120):
    r = subprocess.run([f"{SDK}/platform-tools/adb", *args], capture_output=True, text=True, timeout=timeout, errors="replace")
    return (r.stdout + r.stderr).strip()


def sh(command, timeout=120):
    return adb("shell", command, timeout=timeout)


def nodes():
    sh("rm -f /sdcard/ui.xml; uiautomator dump /sdcard/ui.xml >/dev/null 2>&1")
    return re.findall(r"<node [^>]*?>", sh("cat /sdcard/ui.xml"))


def texts():
    return [m for n in nodes() for m in re.findall(r' (?:text|content-desc)="([^"]+)"', n)]


def tap(label):
    for n in nodes():
        if f'text="{label}"' in n or f'content-desc="{label}"' in n:
            x1, y1, x2, y2 = map(int, re.findall(r"\d+", re.search(r'bounds="([^"]+)"', n)[1]))
            sh(f"input tap {(x1 + x2) // 2} {(y1 + y2) // 2}")
            return True
    return False


def app_log():
    return sh(f"run-as {PKG} cat files/debug.log")


def pid():
    return sh(f"pidof {PKG}").split(" ")[0]


def suspended(app=GAME):
    """None while Android gives no answer, as it does for a while after a start."""
    m = re.search(r"User 0:.*suspended=(\w+)", sh(f"dumpsys -t 60 package {app}"))
    return m[1] == "true" if m else None


def front():
    m = re.search(r"ResumedActivity[:=].*? (\S+)/", sh("dumpsys activity activities"))
    return m[1] if m else ""


def awake():
    """With the screen off the app may close its connection, and orders wait for the next check-in."""
    sh("input keyevent 224; wm dismiss-keyguard")


def open_game(host=None, app=GAME):
    sh(f"am force-stop {app}; am start -W -n {app}/com.example.game.Main" + (f" --es host {host}" if host else ""))


def play():
    """Opens the game once the rules allow it, so that it is really the app in front."""
    state = lambda: (re.findall(r"AgentService: (child .*)", app_log()) or [""])[-1]
    wait(lambda: "window temp/" in state() and ", open" in state(), 60)
    open_game()
    return check("the game is in front", wait(lambda: f"app {GAME}" in state(), 40), state())


def booted():
    return wait(lambda: sh("getprop sys.boot_completed") == "1" and sh("pm path android").startswith("package:") and "Device" in sh("dumpsys device_policy"), 600, 2)


def copies():
    """The app under whatever name a server gave it."""
    return sorted(set(re.findall(rf"([\w.]+)/{re.escape(CLS)}\.AdminReceiver", sh(GUIDE["checks"]["copies"]))))


def reset():
    """Takes an earlier run's app off, Device Owner included. Needs an emulator image that allows root."""
    for user in re.findall(r"UserInfo\{(\d+):", sh("pm list users"))[1:]:
        sh(f"am switch-user 0; pm remove-user --set-ephemeral-if-in-use {user}")
    if not copies():
        return
    print("-- removing the app of an earlier run", flush=True)
    adb("root")
    adb("wait-for-device")
    sh("stop; sleep 8; rm -f /data/system/device_owner_2.xml /data/system/device_policies.xml /data/system/device_policy_state.xml; "
       # Android 14 keeps what a device owner forbade in the main user's own file too.
       "cd /data/system/users; if which abx2xml; then abx2xml 0.xml - | grep -v '<device_policy' > /data/local/tmp/0.xml && rm -f 0.xml 0.xml.reservecopy && xml2abx /data/local/tmp/0.xml 0.xml; cp 0.xml 0.xml.reservecopy; "
       "chown system:system 0.xml 0.xml.reservecopy; chmod 600 0.xml 0.xml.reservecopy; "
       # And the home screens it set, of every app.
       "cd /data/system/users/0; f=package-restrictions.xml; abx2xml $f - | sed '/<persistent-preferred-activities>/,/<.persistent-preferred-activities>/d' > /data/local/tmp/p.xml && [ -s /data/local/tmp/p.xml ] && "
       "rm -f package-restrictions* && xml2abx /data/local/tmp/p.xml $f && chown system:system $f && chmod 660 $f && restorecon $f; fi; sync; setprop sys.boot_completed 0; start")
    time.sleep(5)
    booted()
    for app in copies():
        adb("uninstall", app)


# --- server -----------------------------------------------------------------------------------
def jpeg_size(b):
    """Width and height of a JPEG picture."""
    at = 2
    while at < len(b):
        kind, n = b[at + 1], int.from_bytes(b[at + 2:at + 4], "big")
        if 0xC0 <= kind <= 0xC3:
            return int.from_bytes(b[at + 7:at + 9], "big"), int.from_bytes(b[at + 5:at + 7], "big")
        at += 2 + n


class Server:
    base = f"https://127.0.0.1:{PORT}"

    def __init__(self, binary):
        with socket.socket() as busy:
            if busy.connect_ex(("127.0.0.1", PORT)) == 0:
                sys.exit(f"Port {PORT} is taken, probably by the server of an interrupted run. Stop that first.")
        self.binary, self.dir, self.proc = binary, tempfile.mkdtemp(prefix="themis-e2e-"), None
        subprocess.run([binary, "demo", "--data-dir", self.dir + "/data"], check=True, capture_output=True)
        self.start()
        self.http = urllib.request.build_opener(urllib.request.HTTPSHandler(context=ssl._create_unverified_context()), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.call("POST", "/auth/login", {"username": "demo", "password": "demo-demo-demo"})

    def start(self):
        # 10.0.2.2 is this computer as seen from the emulator. Self-signed: devices pin the authority.
        env = {**os.environ, "THEMIS_LISTEN_ADDRESS": f"127.0.0.1:{PORT}", "THEMIS_LISTEN_TLS": "self-signed", "THEMIS_PUBLIC_URL": f"https://10.0.2.2:{PORT}"}
        self.proc = subprocess.Popen([self.binary, "serve", "--data-dir", self.dir + "/data"], env=env, stdout=open(self.dir + "/log", "a"), stderr=subprocess.STDOUT)
        time.sleep(2)

    def stop(self):
        self.proc.send_signal(signal.SIGTERM)
        self.proc.wait(15)

    def close(self):
        self.stop()
        shutil.rmtree(self.dir)

    def raw(self, method, path, body=None, kind="application/json"):
        data = body if isinstance(body, bytes) else json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.base + "/api/v1" + path, data=data, method=method,
                                     headers={"Content-Type": kind, "Host": f"10.0.2.2:{PORT}", "Origin": f"https://10.0.2.2:{PORT}"})
        try:
            with self.http.open(req, timeout=60) as r:
                return r.status, r.read()
        except urllib.error.HTTPError as e:
            return e.code, e.read()

    def call(self, method, path, body=None, kind="application/json"):
        status, out = self.raw(method, path, body, kind)
        if status >= 300:
            raise RuntimeError(f"{method} {path}: {status} {out[:300]}")
        return json.loads(out) if out[:1] in (b"{", b"[") else out

    def items(self, path):
        r = self.call("GET", path)
        return r if isinstance(r, list) else r["items"]

    def edit(self, kind, id, path, body):
        """Changes something the way the web app does: under an edit lock."""
        self.call("POST", "/locks", {"kind": kind, "id": id})
        try:
            return self.call("PUT", path, body)
        finally:
            self.call("DELETE", f"/locks/{kind}/{id}")

    def watch(self, path):
        """A small WebSocket client: gives a function that sends an object, and one that reads the next binary message."""
        jar = next(h for h in self.http.handlers if isinstance(h, urllib.request.HTTPCookieProcessor)).cookiejar
        trust = ssl.create_default_context()
        trust.check_hostname, trust.verify_mode = False, ssl.CERT_NONE  # this run's own server
        ws = trust.wrap_socket(socket.create_connection(("127.0.0.1", PORT), 30))
        cookies = "; ".join(f"{c.name}={c.value}" for c in jar)
        ws.sendall((f"GET /api/v1{path} HTTP/1.1\r\nHost: 10.0.2.2:{PORT}\r\nOrigin: https://10.0.2.2:{PORT}\r\nCookie: {cookies}\r\nConnection: Upgrade\r\n"
                    f"Upgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\n\r\n").encode())
        f = ws.makefile("rb")
        if b" 101 " not in f.readline():
            raise RuntimeError(f"{path}: no WebSocket")
        while f.readline() != b"\r\n":
            pass

        def frame(kind, b):
            ws.sendall(bytes([0x80 | kind, 0x80 | 126]) + len(b).to_bytes(2, "big") + bytes(4) + b)  # masked with zeros

        def read():
            whole, end = b"", time.time() + 60
            while True:
                if time.time() > end:
                    raise RuntimeError(f"{path}: nothing came for a minute")
                a, n = f.read(2)
                n = int.from_bytes(f.read(2), "big") if n == 126 else int.from_bytes(f.read(8), "big") if n == 127 else n
                b = f.read(n)
                if a & 15 == 9:
                    frame(10, b)
                elif a & 15 in (0, 2):
                    whole += b
                    if a & 0x80:
                        return whole
        return lambda o: frame(1, json.dumps(o).encode()), read

    def command(self, device, kind, payload=None, seconds=60):
        c = self.call("POST", f"/devices/{device}/commands", {"kind": kind, "payload": payload or {}})
        done = lambda: (lambda x: x if x["status"] in ("done", "failed") else None)(self.call("GET", f"/devices/{device}/commands/{c['id']}"))
        return wait(done, seconds, 1) or {"status": "no answer"}


# --- steps ------------------------------------------------------------------------------------
class Run:
    def __init__(self, a):
        self.a, self.s = a, Server(a.server)
        self.kid = self.s.items("/children")[0]["id"]
        self.named()
        self.dev = None

    def lasting(self):
        """What the app's notifications that can't be dismissed say; there must never be more than one."""
        mine = [n for n in sh("dumpsys notification --noredact").split("NotificationRecord(") if f"pkg={PKG} " in n[:200]]
        return [m[1] if (m := re.search(r"android\.text=\S* ?\(?(.*?)\)?\n", n)) else "" for n in mine if re.search(r"flags=\S*(ONGOING_EVENT|FOREGROUND_SERVICE)|flags=0x[0-9a-f]*[2367abef]\b", n)]

    def window(self, mode, minutes=60, earning=False, lasts=3600):
        iso = lambda t: time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))
        w = self.s.call("POST", f"/children/{self.kid}/temp-windows", {"mode": mode, "limitMinutes": minutes if mode == "time_limited" else 0, "earningAllowed": earning,
                        "allowBank": False, "startsAt": iso(time.time() - 5), "endsAt": iso(time.time() + lasts)})
        return lambda: self.s.call("DELETE", f"/children/{self.kid}/temp-windows/{w['id']}")

    def policy(self, name, settings, items=()):
        """The one policy of the child, replacing what was linked before."""
        p = self.s.call("POST", "/policies", {"name": name, "kind": "child", "settings": settings, "items": list(items)})
        self.s.edit("child", self.kid, f"/children/{self.kid}/policies", {"policyIds": [p["id"]]})

    def named(self):
        global PKG
        PKG = self.s.call("GET", "/app-id")["packageName"]

    def upload(self, apk):
        """Puts an app on the server and makes it the one devices get."""
        mark = "e2e"
        body = (f'--{mark}\r\nContent-Disposition: form-data; name="os"\r\n\r\nandroid\r\n--{mark}\r\nContent-Disposition: form-data; name="file"; filename="a.apk"\r\n'
                "Content-Type: application/vnd.android.package-archive\r\n\r\n").encode() + open(apk, "rb").read() + f"\r\n--{mark}--\r\n".encode()
        a = self.s.call("POST", "/agents", body, f"multipart/form-data; boundary={mark}")
        if not a["isDefault"]:
            self.s.call("PUT", f"/agents/{a['id']}/default")
        return a["version"]

    def newer(self, by):
        """Uploads the same app as a version that is newer by some minutes."""
        old = next(a for a in self.s.items("/agents") if a["os"] == "android")["version"]
        out = self.s.dir + "/newer.apk"
        with zipfile.ZipFile(self.a.apk) as z, zipfile.ZipFile(out, "w") as w:
            for i in z.infolist():
                b = z.read(i)
                if i.filename == "AndroidManifest.xml":
                    # A version code and name of the same length, so nothing else moves.
                    known = b.index(struct.pack("<HH", 0x0180, 8)) + 8
                    at = next(n for n in range(200) if b[known + 4 * n:known + 4 * n + 4] == struct.pack("<I", 0x0101021B))
                    at = b.index(struct.pack("<II", at, 0xFFFFFFFF) + b"\x08\0\0\x10") + 12
                    b = b[:at] + struct.pack("<I", struct.unpack("<I", b[at:at + 4])[0] + by) + b[at + 4:]
                    name = re.search(rb"d(?:\0\d){2}\0\.(?:\0\d){2}\0\.(?:\0\d){6}", b)[0].decode("latin-1").replace("\0", "")
                    new = name[:-2] + f"{(int(name[-2:]) + by) % 100:02d}"
                    b = b.replace(name.encode("utf-16-le"), new.encode("utf-16-le"))
                w.writestr(i, b)
        got = self.upload(out)
        assert got != old, got
        return got

    def install(self, ticket, owner=True):
        s = self.s
        apk = s.dir + "/app.apk"
        with open(apk, "wb") as f:
            f.write(s.call("POST", "/enrollments/app", ticket))
        out = adb("install", "-r", "-t", apk)
        check("install the preconfigured app", "Success" in out, "" if "Success" in out else out[-300:])
        failed = []
        for c in GUIDE["commands"]:
            if not owner and c["id"] == "device_owner":
                continue
            for _ in range(6):
                out = sh(c["command"].replace("{{package}}", PKG))
                # A refused try takes the admin off again, which lasts a while too.
                if not re.search("already some accounts|is being removed", out):
                    break
                # Android 14 counts accounts in the background and says this until it has; have it count again.
                adb("root")
                adb("wait-for-device")
                sh("am broadcast -a android.accounts.LOGIN_ACCOUNTS_CHANGED")
                time.sleep(15)
            if c["required"] and re.search(r"(?i)exception|error|not allowed", out):
                failed.append(c["id"] + ": " + out[:200])
        check("setup commands", not failed, "; ".join(failed))
        wait(lambda: " 0% packet loss" in sh("ping -c1 -W2 10.0.2.2"), 180, 3)  # the network comes up well after the start

    def connect(self, there):
        sh(f"am start -n {PKG}/{CLS}.MainActivity")
        new = None
        for _ in range(3):  # a busy emulator loses a tap now and then
            wait(lambda: tap("Connect") or tap("Wait") and None or sh("input swipe 20 500 20 100 1000") and None, 60)  # below the fold on a small screen
            new = wait(there, 30, 1)
            if new:
                break
        return new

    def enroll(self, owner=True):
        """A preconfigured APK, installed over ADB, promoted with the commands of the shared guide."""
        s = self.s
        sh("settings put global hide_error_dialogs 1")  # a slow emulator covers the app with "not responding"
        if not s.items("/agents"):
            self.upload(self.a.apk)
        self.install({"os": "android", "preset": {}}, owner)
        before = {d["id"] for d in s.items("/devices")}
        new = self.connect(lambda: [d["id"] for d in s.items("/devices") if d["id"] not in before])
        if not check("the app reads its settings and connects over a self-signed certificate", new, "" if new else "; ".join(texts()[:3])):
            sys.exit(1)
        self.dev = new[0]
        s.edit("device", self.dev, f"/devices/{self.dev}/assignment", {"loginMode": "default_child", "defaultChildId": self.kid, "childIds": [self.kid]})
        want = "device_owner" if owner else "accessibility"
        st = wait(lambda: (lambda d: d if d["controlTier"] == want and d["online"] else None)(self.status()), 60, 1)
        check(f"control level {want}, live connection", st)
        check("the server knows it is a debug build", self.status()["debugBuild"])
        self.policy("Open", {"time.outside_windows": "unlimited"})

    def status(self):
        return self.s.call("GET", f"/devices/{self.dev}/status")

    def blocking(self):
        check("apps open without limits", wait(lambda: not suspended()))
        end = self.window("no_access")
        t = time.time()
        check("a no-access window blocks the app", wait(suspended, 30), f"{time.time() - t:.1f} s")
        open_game()
        check("a blocked app does not open", front() != GAME, front())
        end()
        t = time.time()
        check("ending the window opens it again", wait(lambda: not suspended(), 30), f"{time.time() - t:.1f} s")
        open_game()
        check("an allowed app opens", wait(lambda: front() == GAME, 10), front())

    def time_limit(self):
        end = self.window("time_limited", 1)
        open_game()
        t = time.time()
        check("a used-up minute blocks the app", wait(suspended, 110, 2), f"{time.time() - t:.0f} s")
        end()
        wait(lambda: not suspended())

    def app_times(self):
        """When apps were in front, and that a lit lock screen uses no time."""
        day = lambda n: time.strftime("%Y-%m-%d", time.gmtime(time.time() + n * 86400))
        def seen():
            self.s.command(self.dev, "sync")
            r = self.s.call("GET", f"/reports/app-times?childId={self.kid}&tz=UTC&from={day(-1)}&to={day(1)}")
            return [x for x in r["times"] if x["package"] == GAME and x["deviceId"] == self.dev]
        used = lambda: sum(calendar.timegm(time.strptime(x["end"][:19], "%Y-%m-%dT%H:%M:%S")) - calendar.timegm(time.strptime(x["start"][:19], "%Y-%m-%dT%H:%M:%S")) for x in seen() if x["counted"])
        self.policy("Open", {"time.outside_windows": "unlimited"})
        end = self.window("time_limited", 30)
        before = used()
        play()
        time.sleep(40)
        check("the report has the time in front, counted", wait(lambda: 25 <= used() - before <= 150, 60, 5), f"{used() - before} s")
        sh("cmd statusbar expand-notifications; sleep 6; cmd statusbar collapse")
        time.sleep(20)
        check("the app is in front again after the notifications", app_log().rstrip().rsplit("in front", 1)[-1].split("\n")[0].split(",")[0].endswith(GAME), app_log().rsplit("in front", 1)[-1][:80])
        if "deviceHasKeyguard=false" in sh("dumpsys window"):
            print("     (this image has no lock screen)")
            return end()
        sh("locksettings set-pin 1379")
        try:
            sh("input keyevent 223")
            time.sleep(6)
            off = None
            while off != (off := used()):  # until everything has been sent
                time.sleep(8)
            sh("svc power stayon true; input keyevent 224")
            time.sleep(45)
            check("the lock screen is lit", "mWakefulness=Awake" in sh("dumpsys power") and re.search(r"(isKeyguardShowing|mIsShowing|mKeyguardShowing|showing)=true", sh("dumpsys window; dumpsys activity activities")))
            lit = used() - off
            check("a lit lock screen uses no time", lit <= 1, f"{lit} s")
        finally:
            sh("locksettings clear --old 1379; svc power stayon false")
            awake()
            end()

    def left_alone(self):
        """A game nobody touches: the screen goes off after five minutes, and most of them are given back."""
        timeout = lambda: sh("settings get system screen_off_timeout").strip()
        before = timeout()
        self.policy("Untouched", {"time.outside_windows": "unlimited", "device.screen_timeout_seconds": 1800, "time.screen_off_untouched": "seconds", "time.untouched_seconds": 300})
        end = self.window("time_limited", 30)
        check("the policy sets the screen timeout", wait(lambda: timeout() == "1800000", 60), timeout())
        play()
        tap_game = lambda: (sh("input tap 200 400"), time.sleep(3), "not touched" not in (re.findall(r"AgentService: (child .*)", app_log()) or [""])[-1])[-1]
        time.sleep(80)
        check("a touch is noticed", wait(tap_game, 30))
        start = time.time()
        off = wait(lambda: "mWakefulness=Awake" not in sh("dumpsys power"), 420, 5)
        check("the screen goes off after five minutes without a touch", off and time.time() - start > 280, f"{time.time() - start:.0f} s")
        given = re.findall(r"left alone.*?(\d+) s", app_log())
        check("three quarters of the wait are given back", given and 200 <= int(given[-1]) <= 260, given)
        awake()
        play()
        sh("input tap 200 400")
        check("time goes on with the next touch", wait(lambda: app_log().rstrip().rsplit("\n", 1)[-1] and app_log().rfind(", counting") > app_log().rfind("left alone"), 60))
        end()
        self.policy("Open", {"time.outside_windows": "unlimited"})
        check("without the policy the timeout is as before", wait(lambda: timeout() == before, 60), timeout())

    def countdown(self):
        """The bar with the last minutes; uiautomator would stop the service that draws it."""
        bar = lambda: next((w for w in re.split(r"\n  Window #", sh("dumpsys window windows")) if PKG in w and re.search(r"ty=(ACCESSIBILITY_OVERLAY|2032)", w) and "(1x1)" not in w), None)  # the small one notices touches
        on = {"time.outside_windows": "unlimited", "time.countdown_minutes": 10}
        self.policy("Bar", on)
        end = self.window("time_limited", 8)
        open_game()
        check("a bar counts the last ten minutes down", wait(bar, 120, 2))
        time.sleep(20)
        check("and doesn't pass for the app in front", bar() and f"app {GAME}" in re.findall(r"AgentService: (child .*)", app_log())[-1])
        self.policy("No bar", {"time.outside_windows": "unlimited", "time.countdown": False})
        check("a policy switches it off", wait(lambda: not bar(), 90, 2))
        self.policy("Bar", on)
        check("and on again", wait(bar, 90, 2))
        end()
        check("it goes away when there is more time", wait(lambda: not bar(), 90, 2))
        self.policy("Open", {"time.outside_windows": "unlimited"})

    def volume(self):
        """Media is turned down to the limit, whatever turns it up. The emulator only has a speaker."""
        def at():
            m = re.search(r"- STREAM_MUSIC:.*?streamVolume:(\d+)", sh("dumpsys audio"), re.S)
            return int(m[1]) if m else None

        def up():
            """The volume key, as a child presses it: `cmd media_session volume` is refused on Android 14."""
            sh("input keyevent" + " 24" * 16)

        self.policy("Quiet", {"time.outside_windows": "unlimited", "device.volume_speaker_max": 40, "device.volume_headphones_max": 20})
        up()
        check("media is turned down to 40 % of its 15 steps", wait(lambda: at() == 6, 60), at())
        up()
        check("again when somebody turns it up", wait(lambda: at() == 6, 5, 0.2), at())
        for percent, want in ((20, 3), (90, 6), (0, 0)):
            self.s.command(self.dev, "set_volume", {"percent": percent}, 60)
            check(f"a parent sets {percent} % once", wait(lambda: at() == want, 10), at())
        self.policy("Open", {"time.outside_windows": "unlimited"})
        check("without a limit it stays loud", wait(lambda: (up(), time.sleep(2), at() == 15)[-1], 60), at())
        sh("input keyevent 223")  # the keys do nothing now, so the limit comes afterwards
        time.sleep(3)
        self.policy("Quiet", {"time.outside_windows": "unlimited", "device.volume_speaker_max": 40})
        check("a new limit holds with the screen off too", wait(lambda: at() == 6, 90), at())
        awake()
        self.policy("Open", {"time.outside_windows": "unlimited"})

    def extra_time(self):
        """Time given in a limited window goes on after the window, for as long as it was given."""
        self.policy("Closed", {"time.outside_windows": "no_access"})
        end, over = self.window("time_limited", 1, lasts=240), time.time() + 240
        wait(lambda: not suspended(), 60)
        open_game()
        check("the window's own minute runs out", wait(suspended, 110, 2))
        self.s.call("POST", f"/children/{self.kid}/time", {"seconds": 240, "target": "now"})
        check("time given opens the app", wait(lambda: not suspended(), 60, 2))
        while time.time() < over + 5:
            time.sleep(1)
        open_game()
        time.sleep(15)
        check("it stays open after the window", not suspended() and front() == GAME, front())
        check("and closes when the time is used up", wait(suspended, 260, 2), f"{time.time() - over:.0f} s after the window")
        end()
        self.policy("Open", {"time.outside_windows": "unlimited"})
        wait(lambda: not suspended())

    def lockdowns(self):
        def held(*names):
            """Android 14 lists them here only; the first "Effective restrictions" is the main user's."""
            m = re.search(r"Effective restrictions:\s+((?:no_\w+\s+)*)", sh("dumpsys user"))
            return bool(m) and set(names) <= set(m[1].split())
        check("the default lockdowns are on", wait(lambda: held("no_factory_reset", "no_safe_boot", "no_add_user"), 30))
        self.policy("Lockdowns", {"time.outside_windows": "unlimited", "android.block_accounts": True, "android.block_safe_boot": False})
        have = wait(lambda: held("no_modify_accounts") and not held("no_safe_boot"), 180)
        check("changed lockdowns reach Android", have, "" if have else re.sub(r"\s+", " ", sh("dumpsys user | grep -A12 'Effective restrictions' | head -14")))
        self.s.command(self.dev, "pause_restrictions", {"minutes": 5})
        check("a pause lifts them all", wait(lambda: not held("no_modify_accounts") and not held("no_factory_reset"), 60))
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "resume_restrictions"})
        check("and they are back after it", wait(lambda: held("no_modify_accounts", "no_factory_reset"), 60))
        self.policy("Open", {"time.outside_windows": "unlimited"})
        check("and are lifted again", wait(lambda: not held("no_modify_accounts"), 90))

    def enter(self, secret):
        wait(lambda: any("PIN" in x for x in texts()), 30, 1)
        # Android 9 can't read this page to the test; the field has the focus there, and Tab would leave it.
        tap("PIN") or int(sh("getprop ro.build.version.sdk")) <= 28 or sh("input keyevent 61")
        sh(f"input text {secret}; input keyevent 66")

    def sign_in(self):
        """A device policy that wants everybody to sign in: nothing but that page until then."""
        s = self.s
        s.edit("child", self.kid, f"/children/{self.kid}/credential", {"kind": "pin", "secret": "2580"})
        p = s.call("POST", "/policies", {"name": "Must sign in", "kind": "device", "os": "android", "settings": {"device.no_child_access": "must_sign_in"}, "items": []})
        s.edit("device", self.dev, f"/devices/{self.dev}/policies", {"policyIds": [p["id"]]})
        name = next(c["name"] for c in s.items("/children") if c["id"] == self.kid)
        # A parent has just set the app up, which keeps the device open until the screen goes off.
        wait(lambda: "must_sign_in" in sh(f"run-as {PKG} cat files/rules.json"), 60, 2)
        sh("input keyevent 223")
        time.sleep(5)
        awake()
        held = lambda: "mLockTaskModeState=LOCKED" in sh("dumpsys activity activities")
        check("the sign-in page comes up and holds the device", wait(lambda: held() and front() == PKG, 180, 2), front())
        sh("input keyevent 3")
        open_game()
        sh("cmd statusbar expand-settings")
        time.sleep(3)
        check("no Home, no app, no quick settings", front() == PKG and not any("Internet" in x or "Bluetooth" in x for x in texts()), front())

        enter = self.enter

        def right(what, before):
            m = wait(lambda: (lambda l: l[-1] if len(l) > before else None)(re.findall(what + r" right after (\d+) ms", app_log())), 60, 1)
            return int(m) if m else None

        wait(lambda: tap(name), 30, 1)
        enter("1111")
        check("a wrong PIN is refused", wait(lambda: "child sign-in wrong after" in app_log(), 40, 1) and held())
        enter("2580")
        first = right("child sign-in", 0)
        check("the right one opens the device", first is not None and wait(lambda: not held(), 30, 1), f"{first} ms")
        check("and the page closes", wait(lambda: front() and not any("not me" in x for x in texts()), 30, 1), front())
        sh("input keyevent 3")
        check("Home works again", wait(lambda: front() != PKG, 20, 1), front())
        sh("input keyevent 223")
        time.sleep(3)
        awake()
        check("the next unlock asks again", wait(lambda: held() and front() == PKG, 60, 2), front())
        wait(lambda: tap(name), 30, 1)
        enter("2580")
        again = right("child sign-in", 1)
        check("and knows the PIN at once", again is not None and again < first, f"{again} ms")
        sh("input keyevent 223")
        time.sleep(3)
        awake()
        wait(lambda: held() and front() == PKG, 60, 2)
        wait(lambda: tap("Admin"), 30, 1)
        enter(s.call("GET", f"/devices/{self.dev}/pin")["pin"])
        check("a parent opens it with the device PIN", wait(lambda: not held(), 60, 1))
        s.edit("device", self.dev, f"/devices/{self.dev}/policies", {"policyIds": []})
        time.sleep(5)

    def wifi_help(self):
        """Wi-Fi was turned off a day ago and the device was used since: it comes on until everything is synced."""
        sh("svc wifi disable; svc data disable")
        wait(lambda: "disabled" in sh("cmd wifi status"), 20, 1)
        clock = json.loads(sh(f"run-as {PKG} cat files/silent_clock.json"))
        clock["silentMs"] = 25 * 3600_000
        # Android starts the app again at once, and never force-stops a device owner.
        put = [f"echo '{json.dumps(c)}' | run-as {PKG} sh -c 'cat > files/{n}.json'" for n, c in (("silent_clock", clock), ("wifi_help", {"usedMs": 31 * 60_000, "lastSilent": 25 * 3600_000 - 1}))]
        adb("shell", "; ".join([*put, f"run-as {PKG} kill -9 $(pidof {PKG})"]))
        sh(f"am start -n {PKG}/{CLS}.MainActivity")
        check("Wi-Fi comes on after a day without contact", wait(lambda: "Wi-Fi on: no contact for 25 hours, accepted: true" in app_log() and "enabled" in sh("cmd wifi status").splitlines()[0], 60, 2))
        sh("svc data enable")  # the emulated Wi-Fi leads nowhere
        check("and goes off once everything is synced", wait(lambda: "Wi-Fi off again, accepted: true" in app_log(), 240, 3) and wait(lambda: "disabled" in sh("cmd wifi status").splitlines()[0], 20, 1))
        sh("svc wifi enable; svc data enable")
        check("then the device is back", wait(lambda: self.status()["online"], 120, 2))

    def radios(self):
        """Wi-Fi and Bluetooth stay on, or Bluetooth off, whatever somebody does in between."""
        sdk = int(sh("getprop ro.build.version.sdk"))

        def wifi():
            return sh("settings get global wifi_on") in ("1", "2")

        def bluetooth():
            return "enabled: true" in sh("dumpsys bluetooth_manager")  # the setting only says what comes back after the lock

        def limits():
            return set(re.findall(r"no_(?:change_wifi_state|airplane_mode|bluetooth)\b", sh("dumpsys user") + sh("dumpsys device_policy")))

        has = "android.hardware.bluetooth" in sh("pm list features")
        opened = app_log().count("socket open")
        sh("svc wifi disable")
        wait(lambda: not wifi(), 20, 1)
        wait(lambda: app_log().count("socket open") > opened, 25, 1)  # over mobile data; rules sent meanwhile come with the next check-in
        self.policy("Radios on", {"time.outside_windows": "unlimited", "wifi.keep_on": True, "hardware.bluetooth_power": "on"})
        check("Wi-Fi comes on by the policy", wait(wifi, 90, 1))
        time.sleep(3)
        sh("svc wifi disable")
        off = wait(lambda: not wifi(), 10, 0.2)
        if sdk >= 33:
            check("then it can't be turned off", not off)
        else:
            check("it was off for a moment", off)
            check("and is back within seconds", wait(wifi, 15, 0.5))
        check("the switches are locked where Android can", limits() == {"no_airplane_mode"} | ({"no_change_wifi_state"} if sdk >= 33 else set()), limits())
        if has:
            check("Bluetooth is on", wait(bluetooth, 60, 1))
            sh("svc bluetooth disable; cmd bluetooth_manager disable")
            check("it was off for a moment", wait(lambda: not bluetooth(), 20, 0.2))
            check("and is back within seconds", wait(bluetooth, 40, 0.5))
        self.policy("Bluetooth off", {"time.outside_windows": "unlimited", "hardware.bluetooth_power": "off"})
        check("then only Bluetooth is locked", wait(lambda: limits() == {"no_bluetooth"}, 60, 2), limits())
        if has:
            check("and off", wait(lambda: not bluetooth(), 60, 1))
        self.policy("Open", {"time.outside_windows": "unlimited"})
        check("without the policy nothing is locked", wait(lambda: not limits(), 60, 2), limits())
        sh("svc wifi disable")
        time.sleep(20)
        check("and Wi-Fi can stay off", not wifi())
        sh("svc wifi enable")

    def dns(self):
        # Another step may have used the filter before.
        on, off = app_log().count("DNS filter on"), app_log().count("DNS filter off")
        g = self.s.call("POST", "/domain-groups", {"name": "Blocked sites", "sourceUrl": "", "sourceFormat": "plain", "refreshHours": 24, "domains": [{"domain": "blocked.example"}]})
        self.policy("DNS", {"time.outside_windows": "unlimited", "web.network_mode": "dns_filter"}, [{"kind": "domain", "domainGroupId": g["id"], "action": "deny", "limitMinutes": 0}])
        check("the DNS filter starts without a tap", wait(lambda: app_log().count("DNS filter on") > on, 60, 2))
        sh("logcat -c")
        open_game("www.blocked.example")
        got = wait(lambda: re.search(r"blocked\.example=(\S+)", sh("logcat -d -s TESTDNS")), 40, 2)
        check("a blocked site gets no address", got and got[1] in ("0.0.0.0", "::", "none"), got and got[1])
        check("and the block is in the log", "blocked www.blocked.example" in app_log())
        self.policy("Open", {"time.outside_windows": "unlimited"})
        check("the filter stops again", wait(lambda: app_log().count("DNS filter off") > off, 60, 2))

    def push(self):
        """The app that wakes the device keeps running and connected, whatever the rules say."""
        with tempfile.TemporaryDirectory() as d:
            adb("install", "-r", build_app(d, "PushManifest.xml"))
        check("a push app is found and protected", wait(lambda: f"protected push app: {PUSH}" in app_log(), 60, 2))
        end = self.window("no_access")
        check("a no-access window blocks other apps", wait(suspended, 30))
        check("but not the push app", suspended(PUSH) is False)
        open_game(app=PUSH)
        check("the child is still sent home from it", wait(lambda: front() != PUSH, 20), front())
        end()
        wait(lambda: not suspended())
        status, _ = self.s.raw("POST", f"/devices/{self.dev}/commands", {"kind": "suspend_app", "payload": {"package": PUSH}})
        check("a parent can't suspend it by mistake", status == 409 and suspended(PUSH) is False, status)
        sh(f"am force-stop {PUSH}")
        check("the child can't uninstall it", "Success" not in sh(f"pm uninstall --user 0 {PUSH}"))
        g = self.s.call("POST", "/domain-groups", {"name": "Blocked for push", "sourceUrl": "", "sourceFormat": "plain", "refreshHours": 24, "domains": [{"domain": "nopush.example"}]})
        self.policy("DNS with lockdown", {"time.outside_windows": "unlimited", "web.network_mode": "dns_filter", "web.lockdown": True}, [{"kind": "domain", "domainGroupId": g["id"], "action": "deny", "limitMinutes": 0}])
        blocked = lambda: app_log().count("blocked www.nopush.example")
        wait(lambda: app_log().rfind("DNS filter on") > app_log().rfind("DNS filter off"), 40, 2)
        open_game("www.nopush.example")
        before = wait(blocked, 40, 2)
        check("the filter sees what other apps look up", before)
        sh("logcat -c")
        open_game("www.nopush.example", PUSH)
        # Outside the filter the network's own DNS answers, or nobody does.
        asked = wait(lambda: re.search(r"nopush\.example=(\S+)", sh("logcat -d -s TESTDNS")), 90, 2)
        check("but not what the push app looks up", front() == PUSH and blocked() == before, asked and asked[1])
        self.policy("Open", {"time.outside_windows": "unlimited"})
        r = self.s.command(self.dev, "uninstall_app", {"package": PUSH})
        check("a parent can remove it", wait(lambda: "package:" not in sh(f"pm path {PUSH}"), 30, 2), r.get("result"))

    def games(self):
        """The server's games and the sandbox probe in the device's own WebView, and a round that earns."""
        s = self.s
        listed = s.items("/games")
        with tempfile.TemporaryDirectory() as d:
            subprocess.run(["tar", "-cf", d + "/probe.tar", "-C", HERE + "/../../../shared/games/probe", "."], check=True)
            with open(d + "/probe.tar", "rb") as f:
                s.call("POST", "/custom-games", f.read(), "application/x-tar")
        # A device only gets the games its children can play.
        self.policy("Free time", {"time.outside_windows": "unlimited", "games.arcade": True})
        kid = s.call("GET", f"/children/{self.kid}")
        mine = {k: v for k, v in kid.items() if k not in ("$schema", "id", "createdAt", "updatedAt", "createdBy", "updatedBy", "usedBy")}
        s.edit("child", self.kid, f"/children/{self.kid}", {**mine, "arcade": [{"gameId": g["id"]} for g in s.items("/games")]})
        s.command(self.dev, "sync")
        have = lambda: int(sh(f"run-as {PKG} find files/custom_games 2>/dev/null -name .package_hash | wc -l") or 0)
        check("every game is downloaded", wait(lambda: have() == len(listed) + 1, 180, 3), f"{have()} of {len(listed) + 1}")

        def play(key, grade, seed, until, seconds=45):
            """Plays in the debug build's game lab, where nothing is logged; the log from there on."""
            lines = len(app_log().splitlines())
            new = lambda: "\n".join(app_log().splitlines()[lines:])
            sh(f"su 0 am start -n {PKG}/{CLS}.EarningActivity --activity-clear-task --es key {key} --es grade {grade} --es seed {seed} --ez lab true")
            wait(lambda: until in new(), seconds, 1)
            return new()

        # The lab is only there while the rules are paused.
        s.command(self.dev, "pause_restrictions", {"minutes": 120})
        log = play("custom:sandbox-probe", "3", 1, '"type":"submit"', 60)
        failed = re.search(r"Failed: ([^\"]*)", log)
        check("the sandbox keeps a game in", '"passed":true' in log, failed[1] if failed else "" if '"type":"submit"' in log else log[-600:])
        bad = {}
        for i, g in enumerate(listed):
            log = play(g["key"], ("JK", "2", "5", "8")[i % 4], 40 + i, '"type":"ready"')
            wrong = [x for x in log.splitlines() if re.search(r'"type":"error"|console.*ERROR|load error|not found in|blocked:', x)]
            if '"type":"ready"' not in log or wrong:
                bad[g["key"]] = wrong[:1] or "never ready"
        check("every game starts", not bad, bad or len(listed))
        s.command(self.dev, "resume_restrictions")

        spelling = next(g["id"] for g in listed if g["key"] == "spelling")
        e = s.call("POST", "/earnings", {"name": "Spelling only", "secondsPerCorrect": 60, "maxMinutesPerWindow": 30, "skips": 0, "skipWindowMinutes": 60, "repeatPenaltyPct": 10, "repeatForgetAfter": 15, "minSeconds": 0, "bankable": False,
                   "arcadeToLearning": False, "items": [{"gameId": spelling, "weight": 1, "gradeOffset": 0}]})
        s.edit("child", self.kid, f"/children/{self.kid}", {**mine, "earningOverrideId": e["id"]})
        self.policy("Earn", {"time.outside_windows": "unlimited"})
        end = self.window("unlimited", earning=True)
        rounds = lambda: s.call("GET", f"/custom-games/sessions?child={self.kid}&game=builtin-spelling&limit=20")
        before = len(rounds())
        time.sleep(3)
        sh(f"su 0 am start -n {PKG}/{CLS}.EarningActivity --activity-clear-task")
        check("a free skip works with no skips left", wait(lambda: tap("Skip"), 60, 1))
        words = lambda: [t for t in texts() if re.fullmatch(r"[A-Za-z]{2,}", t) and t not in ("Skip", "Spelling", "Next", "Done")]
        choices = wait(words, 60, 1)
        check("the game's own buttons are there", choices and tap(choices[0]), choices)
        got = wait(lambda: (lambda r: r if len(r) >= before + 2 else None)(rounds()), 150, 3) or []
        check("the played and the skipped round are reported", len(got) >= before + 2 and got[1]["skipped"] and '"given"' in got[0]["replayStateJson"], [(r.get("skipped"), r["passed"], r["awardedSeconds"]) for r in got[:2]])
        def only(name, manifest, script):
            """Uploads a game and makes it the only one that earns."""
            with tempfile.TemporaryDirectory() as d:
                for f, text in (("manifest.json", json.dumps({"specVersion": "3.0", "id": name, "name": name, "version": "1", "supportedGrades": GRADES, **manifest})),
                                ("index.html", f"<html><head></head><body><script>{script}</script></body></html>")):
                    with open(f"{d}/{f}", "w") as out:
                        out.write(text)
                subprocess.run(["tar", "-cf", d + "/game.tar", "-C", d, "manifest.json", "index.html"], check=True)
                with open(d + "/game.tar", "rb") as f:
                    s.call("POST", "/custom-games", f.read(), "application/x-tar")
            game = next(g["id"] for g in s.items("/games") if g["key"] == f"custom:{name}")
            body = {k: v for k, v in s.call("GET", f"/earnings/{e['id']}").items() if k in ("name", "secondsPerCorrect", "maxMinutesPerWindow", "skips", "skipWindowMinutes", "repeatPenaltyPct", "repeatForgetAfter", "minSeconds", "bankable", "arcadeToLearning")}
            s.edit("earning", e["id"], f"/earnings/{e['id']}", {**body, "items": [{"gameId": game, "weight": 1, "gradeOffset": 0}]})
            s.command(self.dev, "sync")
            wait(lambda: f"custom_games/{name}" in sh(f"run-as {PKG} find files/custom_games -name .package_hash"), 90, 3)
            time.sleep(3)
            sh(f"su 0 am start -n {PKG}/{CLS}.EarningActivity --activity-clear-task")

        GRADES = ["JK", "SK", *(f"G{i}" for i in range(1, 9))]
        ready = "window.MDM = { init() { MDMBridge.onReady(); %s } };"
        only("crasher", {"ecmaVersion": 2018}, ready % "setTimeout(() => { nothing.here(); }, 500);")
        check("a game that crashed can be skipped for free", wait(lambda: any("skipping it is free" in t for t in texts()), 60, 1) and tap("Skip"), texts())
        check("and basic math takes its place", wait(lambda: "Arithmetic" in texts(), 60, 1), texts())
        crashed = wait(lambda: next((r for r in s.call("GET", f"/custom-games/sessions?child={self.kid}&game=crasher&limit=5")), None), 150, 3) or {}
        check("the report says it crashed", "nothing" in str((crashed.get("telemetry") or {}).get("crash")), crashed.get("telemetry"))
        engine = s.call("GET", f"/devices/{self.dev}").get("webEngine", 0)
        check("the device reports its browser engine", engine > 60, engine)
        if engine < 136:
            only("too-new", {"ecmaVersion": 2025}, ready % "")
            check("a game for newer browsers isn't offered, basic math is", wait(lambda: "Arithmetic" in texts(), 60, 1) and "too-new" not in texts(), texts())
        end()
        self.policy("Open", {"time.outside_windows": "unlimited"})
        sh("input keyevent 3")

    def next_round(self):
        """Another one and Skip each bring a new puzzle that starts, for a game that needs no arithmetic of the emulator."""
        s = self.s
        manifest = {"specVersion": "3.0", "id": "plain", "name": "plain", "version": "1", "ecmaVersion": 2018, "supportedGrades": ["JK", "SK", *(f"G{i}" for i in range(1, 9))]}
        page = "<html><head></head><body><script>window.MDM = { init() { MDMBridge.onReady(); } };</script></body></html>"
        with tempfile.TemporaryDirectory() as d:
            for name, text in (("manifest.json", json.dumps(manifest)), ("index.html", page)):
                with open(f"{d}/{name}", "w") as f:
                    f.write(text)
            subprocess.run(["tar", "-cf", d + "/game.tar", "-C", d, "manifest.json", "index.html"], check=True)
            with open(d + "/game.tar", "rb") as f:
                s.call("POST", "/custom-games", f.read(), "application/x-tar")
        game = next(g["id"] for g in s.items("/games") if g["key"] == "custom:plain")
        e = s.call("POST", "/earnings", {"name": "Plain only", "secondsPerCorrect": 60, "maxMinutesPerWindow": 30, "skips": 2, "skipWindowMinutes": 60, "repeatPenaltyPct": 10, "repeatForgetAfter": 15, "minSeconds": 0, "bankable": False,
                   "arcadeToLearning": False, "items": [{"gameId": game, "weight": 1, "gradeOffset": 0}]})
        kid = s.call("GET", f"/children/{self.kid}")
        mine = {k: v for k, v in kid.items() if k not in ("$schema", "id", "createdAt", "updatedAt", "createdBy", "updatedBy", "usedBy")}
        s.edit("child", self.kid, f"/children/{self.kid}", {**mine, "earningOverrideId": e["id"], "arcade": [{"gameId": game}]})
        self.policy("Free time", {"time.outside_windows": "unlimited", "games.arcade": True})
        end = self.window("unlimited", earning=True)
        s.command(self.dev, "sync")
        check("the game is downloaded", wait(lambda: "custom_games/plain" in sh(f"run-as {PKG} find files/custom_games -name .package_hash"), 120, 3))

        def starts(act):
            """Whether a round starts after [act]."""
            lines = len(app_log().splitlines())
            return bool(wait(act, 60, 1) and wait(lambda: '"type":"ready"' in "\n".join(app_log().splitlines()[lines:]), 40, 1))

        def show(extras=""):
            sh(f"su 0 am start -n {PKG}/{CLS}.EarningActivity --activity-clear-task {extras}")
            return True

        check("a free-time game starts", starts(lambda: show("--es key custom:plain --es grade 3")))
        check("another one brings a new puzzle, twice", starts(lambda: tap("Another one")) and starts(lambda: tap("Another one")), texts())
        check("a game that earns starts", starts(show))
        check("skipping brings a new puzzle, twice", starts(lambda: tap("Skip (2 left)")) and starts(lambda: tap("Skip (1 left)")), texts())
        check("and then no skips are left", wait(lambda: any("No skips left" in t for t in texts()), 20, 1), texts())
        end()
        self.policy("Open", {"time.outside_windows": "unlimited"})

    def users(self):
        """A second Android user with its own child and app list."""
        s = self.s
        # Android gives the app in the new user ten seconds to start and take its message, and sends
        # it once. An emulator without hardware support needs longer.
        sh("settings put global bcast_fg_constants bcast_timeout=120000; settings put global bcast_bg_constants bcast_timeout=120000")
        r = s.command(self.dev, "create_user", {"name": "Second"}, 240)
        check("Themis adds a user", r["status"] == "done", r.get("result") or r.get("error") or r["status"])
        path = f"/devices/{self.dev}/assignment"
        second = lambda: next((u for u in s.call("GET", path)["users"] if u.get("name") == "Second"), None)
        id = max(map(int, re.findall(r"UserInfo\{(\d+):", sh("pm list users"))))
        sh(f"am switch-user {id}")
        u = wait(lambda: (lambda u: u if u and u.get("deviceId") else None)(second()), 400, 5)
        check("the app in the new user joins its device", u and u["managed"], u)
        if not u:
            print(sh(f"am get-current-user; ps -A -o USER,PID,NAME | grep {PKG}; su 0 tail -n 25 /data/user/{id}/{PKG}/files/debug.log; logcat -d -s AndroidRuntime DevicePolicyManager ActivityManager | grep -i 'u{id}\\|{PKG}' | tail -25"))
            sh("am switch-user 0")
            return
        check("it isn't a device of its own in the list", len([d for d in s.items("/devices") if d["id"] == u["deviceId"]]) == 0)
        apps = s.call("POST", "/software-groups", {"name": "Second's apps", "os": "android", "packages": [{"packageName": "org.nothing"}]})
        a = s.call("GET", path)
        link = lambda group: s.edit("device", self.dev, path, {**{k: a[k] for k in ("loginMode", "defaultChildId", "childIds")},
                                    "users": [{"key": u["key"], "childId": self.kid, "softwareGroupId": group}]})
        sh(f"pm install-existing --user {id} {GAME}")
        # The small system images have no settings app, so there a stand-in takes its place.
        stand_in = f"package:{SETTINGS}" not in sh("pm list packages").split()
        if stand_in:
            with tempfile.TemporaryDirectory() as d:
                adb("install", "--user", str(id), build_app(d, "SettingsManifest.xml"))
        state = lambda who: (lambda m: m and m[1])(re.search(rf"User {who}:.*suspended=(\w+)", sh(f"dumpsys -t 60 package {GAME}")))
        link(None)
        check("without an app list its child's rules decide", wait(lambda: state(id) == "false", 90, 2))
        link(apps["id"])
        check("only the apps of its list open in it", wait(lambda: state(id) == "true", 90, 2))
        check("the main user keeps its own rules", state(0) == "false")
        blocked = lambda: bool(re.search(rf"User {id}:.*suspended=true", sh(f"dumpsys -t 60 package {SETTINGS}")))
        check("nor do Android's settings", wait(blocked, 60, 2))
        awake()
        # To parents it stays one device: they send to it, and the right user's copy answers.
        now = lambda: s.call("GET", f"/devices/{self.dev}/status")
        check("the server knows who is on the screen", wait(lambda: (now().get("inUse") or {}).get("name") == "Second", 90, 2), now().get("inUse"))
        r = s.command(self.dev, "ring", {}, 90)
        check("the user on the screen answers", r["status"] == "done" and r.get("deviceId") == u["deviceId"], r)
        s.command(self.dev, "stop_ring", {}, 60)
        r = s.command(self.dev, "locate", {}, 90)
        check("also when it is asked for the place", r.get("deviceId") == u["deviceId"], r.get("result"))
        r = s.command(self.dev, "switch_user", {}, 120)
        check("the main user's copy brings its user to the screen", r["status"] == "done" and sh("am get-current-user").strip() == "0", r.get("result"))
        check("and is then the one in use", wait(lambda: now()["inUse"]["main"], 90, 2), now()["inUse"])
        r = s.command(self.dev, "switch_user", {"key": u["key"]}, 120)
        check("and the other way round", r["status"] == "done" and sh("am get-current-user").strip() == str(id), r.get("result"))
        awake()
        sh(f"am start --user {id} -n {PKG}/{CLS}.MainActivity")
        if wait(lambda: tap("Admin"), 60, 2):
            self.enter(s.call("GET", f"/devices/{self.dev}/pin")["pin"])
            wait(lambda: tap("Set up control"), 60, 2)
            time.sleep(3)
            seen = texts()
            check("setup there names this user and no Wireless debugging", any(f"--user {id}" in t for t in seen) and not any("Set up over Wireless" in t for t in seen), seen)
            tap("Allow through the main user")
            check("the main user's copy is reached from here", wait(lambda: any("Pair Wireless debugging" in x for x in texts()), 60, 2), texts())
            for _ in range(6):
                if tap("Usage access"):
                    break
                sh("input swipe 300 900 300 400")
            check("the device PIN opens Android's settings", wait(lambda: front() == SETTINGS, 40, 2), front())
            check("which are open for a parent only", not blocked())
            sh("input keyevent 223")
            check("and closed again after the screen was off", wait(blocked, 60, 2))
            awake()
        else:
            check("the app opens in the new user", False, texts())
        r = s.command(self.dev, "remove_user", {"key": u["key"]}, 120)
        check("Themis removes the user while it is on the screen", r["status"] == "done" and f"{{{id}:" not in sh("pm list users"), r.get("result") or r["status"])
        check("and the server forgets it", wait(lambda: second() is None, 90, 3))
        if stand_in:
            sh(f"pm uninstall {SETTINGS}")

    def alive(self):
        end = self.window("no_access")
        check("blocked before the test", wait(suspended))
        old = pid()
        sh(f"su 0 kill -9 {old}")
        t = time.time()
        check("Android restarts the app after its process is killed", wait(lambda: pid() not in ("", old), 90, 1), f"{time.time() - t:.0f} s")
        check("blocking holds meanwhile", suspended())
        check("it connects again", wait(lambda: self.status()["online"], 60, 1))
        # Deep sleep with the screen off: commands wait for a check-in or a wake-up push.
        sh("input keyevent 223; dumpsys battery unplug; dumpsys deviceidle force-idle")
        check("still blocked in deep sleep", suspended())
        check("still running in deep sleep", pid())
        sh("dumpsys deviceidle unforce; dumpsys battery reset; input keyevent 224; wm dismiss-keyguard")
        check("connected after waking up", wait(lambda: self.status()["online"], 60, 1))
        end()
        check("news arrives after waking up", wait(lambda: not suspended(), 60, 1))

    def sleep(self):
        """The real waits, with the shortest setting: takes 11 minutes."""
        self.policy("Sleep", {"device.checkin_no_push_minutes": 5})
        wait(lambda: "rules " in app_log(), 10)
        time.sleep(5)
        lines = len(app_log().splitlines())
        new = lambda: "\n".join(app_log().splitlines()[lines:])
        sh("input keyevent 223; dumpsys battery unplug; dumpsys deviceidle force-idle")
        check("the connection is closed soon after the screen goes off", wait(lambda: not self.status()["online"], 60, 1))
        check("an alarm is set that goes off in deep sleep", re.search(r"ELAPSED_WAKEUP[^\n]*" + re.escape(PKG), sh("dumpsys alarm")))
        check("shown as asleep, not offline", self.status()["connection"] == "asleep", self.status().get("nextCheckinAt"))
        for n in (1, 2):
            check(f"check-in {n} in deep sleep", wait(lambda: new().count("checked in after") >= n, 360, 3))
        wait(lambda: "asleep, 2 done" in new(), 60, 2)
        found = re.findall(r"location for this check-in: (.*)", new())
        check("the second check-in looks for a location", len(found) == 1, "; ".join(found) or new()[-900:])
        sh("dumpsys deviceidle unforce; dumpsys battery reset")
        awake()
        check("connected after waking up", wait(lambda: self.status()["online"], 60, 1))

    def launcher(self):
        """The app as the home screen: enforced, handed over, locked down, given up when it keeps failing."""
        other = "com.example.home"
        with tempfile.TemporaryDirectory() as d:
            adb("install", "-r", build_app(d, "HomeManifest.xml"))
        at_home = lambda: re.search(r"ResumedActivity[:=].*? (\S+/\S+)", sh("input keyevent HOME; sleep 2; dumpsys activity activities"))[1]
        ours = lambda: at_home().startswith(PKG) and "LauncherActivity" in at_home()
        locked = lambda: re.search(r"mLockTaskModeState=(\w+)", sh("dumpsys activity activities"))[1]
        # A slow emulator's Android can end itself, which every app reports as its own crash.
        crashed = lambda: [x for x in re.findall(f"Process: {PKG}, PID: \\d+\n.*?AndroidRuntime: (.*)", sh("logcat -d -b crash")) if "DeadSystem" not in x]
        sh("logcat -c -b crash; input keyevent 223")  # screen off: whoever set the device up has Admin info open until then
        time.sleep(4)
        awake()
        group = self.s.call("POST", "/software-groups", {"name": "Home screen apps", "os": "android", "packages": [{"packageName": GAME}]})
        items = [{"kind": "software", "softwareGroupId": group["id"], "action": "schedule", "limitMinutes": 0}]
        policy = lambda name, **more: self.policy(name, {"time.outside_windows": "unlimited", "home.launcher": "managed", "home.handover_app": other, "software.unmatched": "deny", **more}, items)
        self.policy("Free home", {"time.outside_windows": "unlimited"})
        check("with a free choice the device's own home screen stays", not at_home().startswith(PKG), at_home())
        policy("Our home")
        check("the policy makes this app the home screen, without a question", wait(ours, 60, 2), at_home())
        # Android 9 lets uiautomator read this app's pages, but no home screen and no settings.
        reads = int(sh("getprop ro.build.version.sdk")) > 28
        if reads:
            shown = wait(lambda: (lambda t: t if "Test game" in t else None)(texts()), 60, 2) or texts()
            check("with the allowed app on it", "Test game" in shown, shown[:12])
        sh(f"am start -W -n {other}/com.example.game.Main")
        check("another home screen doesn't stay", ours(), at_home())
        if reads:
            check("a tap opens the app", tap("Test game") and wait(lambda: front() == GAME, 20), front())
        ours()
        for turn in (1, 2, 3, 0):
            sh(f"wm user-rotation lock {turn} || (settings put system accelerometer_rotation 0; settings put system user_rotation {turn})")
            time.sleep(4)
        check("it survives turning the device", front() == PKG and not crashed(), front())
        end = self.window("no_access")
        check("a closed app is still there, with the reason", wait(suspended, 60) and ours() and (not reads or wait(lambda: any("Test game" in x for x in texts()), 30, 2)), texts()[:12])
        end()
        wait(lambda: not suspended(), 60)
        self.s.command(self.dev, "pause_restrictions", {"minutes": 30})
        check("a pause hands over to the other home screen", wait(lambda: at_home().startswith(other), 60, 2), at_home())
        self.s.command(self.dev, "resume_restrictions", {})
        check("and its end brings this one back", wait(ours, 60, 2), at_home())
        policy("No limit elsewhere", **{"home.handover_unlimited": True})
        check("a No limit window hands over when the policy says so", wait(lambda: at_home().startswith(other), 60, 2), at_home())
        policy("Locked home", **{"home.launcher": "locked"})
        check("locked down: Android holds the device to the allowed apps", wait(lambda: ours() and locked() == "LOCKED", 60, 2), locked())
        open_game()
        check("an allowed app opens there", wait(lambda: front() == GAME, 20), front())
        sh(f"am start -n {SETTINGS}/.Settings")
        time.sleep(4)
        check("the system's settings don't", front() != SETTINGS, front())
        policy("Our home again")
        check("and it ends with the policy", wait(lambda: locked() == "NONE" and ours(), 60, 2), locked())
        for _ in range(3):
            wait(ours, 60, 2)
            time.sleep(3)
            sh(f"run-as {PKG} kill -9 {pid()}")
            time.sleep(8)
        check("after three crashes the device has its own home screen back", wait(lambda: not at_home().startswith(PKG), 60, 2), at_home())
        self.policy("Free home again", {"time.outside_windows": "unlimited"})
        wait(lambda: re.findall("home screen: (\\w+)", app_log())[-1:] == ["Free"], 180, 2)  # it may still be starting after the last crash
        policy("Our home once more")
        check("setting it anew tries again", wait(ours, 90, 2), at_home())
        check("nothing crashed", not crashed(), crashed())

    def launcher_reboot(self):
        """After launcher: the home screen is there again by itself, and offboarding gives it back."""
        self.policy("Our home", {"time.outside_windows": "unlimited", "home.launcher": "managed"})
        home = lambda: re.search(r"ResumedActivity[:=].*? (\S+/\S+)", sh("input keyevent HOME; sleep 2; dumpsys activity activities"))
        ours = lambda: (m := home()) and "LauncherActivity" in m[1]
        wait(ours, 60, 2)
        try:
            adb("shell", "svc power reboot", timeout=20)
        except subprocess.TimeoutExpired:
            pass
        time.sleep(20)
        adb("wait-for-device", timeout=600)
        booted()
        awake()
        check("the home screen is back after a restart", wait(ours, 180, 3), front())
        adb("install", "-r", "-t", self.s.dir + "/app.apk")
        check("and after an update of the app", wait(ours, 90, 3), front())

    def reboot(self):
        held = lambda: "no_safe_boot" in re.search(r"Effective restrictions:\s+((?:no_\w+\s+)*)", sh("dumpsys user"))[1]
        end = self.window("no_access")
        check("blocked before the test", wait(suspended))
        # The restart of the power menu. "adb reboot" skips the orderly shutdown, and Android then
        # loses what it was told in the last ten seconds.
        try:
            adb("shell", "svc power reboot", timeout=20)
        except subprocess.TimeoutExpired:
            pass
        time.sleep(20)
        adb("wait-for-device", timeout=600)
        booted()
        wait(lambda: suspended() is not None, 120, 1)
        check("blocked right after a restart", suspended(), "before the app started" if not pid() else "")
        t = time.time()
        check("the app starts by itself after a restart", wait(pid, 180, 2), f"{time.time() - t:.0f} s")
        check("and connects", wait(lambda: self.status()["online"], 360, 2))
        end()
        check("and follows the rules", wait(lambda: not suspended(), 120, 1), app_log()[-900:] if suspended() else "")
        had = held()
        self.policy("Safe mode", {"time.outside_windows": "unlimited", "android.block_safe_boot": False})
        check("a lockdown can still be lifted after a restart", had and wait(lambda: not held(), 60), "" if had else "it was not on")
        self.policy("Open", {"time.outside_windows": "unlimited"})

    def server_gone(self):
        end = self.window("no_access")
        check("blocked before the test", wait(suspended))
        self.s.stop()
        time.sleep(20)
        check("blocking holds without the server", suspended())
        self.s.start()
        check("it reconnects when the server is back", wait(lambda: self.status()["online"], 90, 1))
        end()
        check("and gets the news", wait(lambda: not suspended(), 60, 1))

    def live_view(self):
        sh("input keyevent 224; wm dismiss-keyguard")
        r = self.s.command(self.dev, "screenshot")
        check("screenshot", r["status"] == "done", r.get("result"))
        sh("input keyevent 223")
        check("the screen is off", wait(lambda: "mWakefulness=Awake" not in sh("dumpsys power"), 20, 1))
        self.s.command(self.dev, "start_live_share", {"control": False})
        time.sleep(8)
        check("watching leaves the screen off", "mWakefulness=Awake" not in sh("dumpsys power"))
        check("and the server knows that it is off", wait(lambda: self.status().get("now", {}).get("state") == "screen_off", 20, 1), self.status().get("now"))
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "start_live_share", "payload": {"control": True}})
        frame = wait(lambda: (lambda x: x[1] if x[0] == 200 else None)(self.s.raw("GET", f"/devices/{self.dev}/live")), 120, 1)
        said = wait(lambda: [x for x in self.lasting() if "A parent can see and tap this screen" in x], 20, 1)
        check("the one lasting notification says so", said and len(self.lasting()) == 1, self.lasting())
        check("live view sends pictures", frame and frame[:2] == b"\xff\xd8", f"{len(frame or b'')} bytes, {(frame or b'')[:24]}")
        check("control turns the screen on", "mWakefulness=Awake" in sh("dumpsys power"))
        check("and shows more than the lock screen", wait(lambda: "mDreamingLockscreen=false" in sh("dumpsys window"), 20, 1))
        # Longer than Android itself would leave it on. Somebody has to watch meanwhile.
        shown = lambda: self.s.raw("GET", f"/devices/{self.dev}/live")[0] == 200
        awake = lambda: "mWakefulness=Awake" in sh("dumpsys power")
        usual = [("system", "screen_off_timeout"), ("global", "stay_on_while_plugged_in")]
        before = [sh(f"settings get {where} {name}").strip() for where, name in usual]
        for where, name in usual:
            sh(f"settings put {where} {name} {10000 if name == 'screen_off_timeout' else 0}")
        check("and keeps it on", not wait(lambda: not (shown() and awake()), 30, 2))
        self.s.command(self.dev, "start_live_share", {"control": False})
        check("until control ends", wait(lambda: shown() and not awake(), 40, 2))
        self.s.command(self.dev, "start_live_share", {"control": True})
        check("control in a running live view turns it on, too", wait(awake, 20, 1))
        for (where, name), value in zip(usual, before):
            sh(f"settings put {where} {name} {value}")
        wait(shown, 40, 1)
        log = app_log()
        # The slim images for tests draw nothing that a projection could show, so there the app must notice and go on without it.
        check("it uses screen projection, or notices that nothing comes from it", "using screen projection" in log and ("sends nothing" not in log or "using the accessibility service" in log), [x for x in log.splitlines() if "ScreenCapture" in x][-3:])
        size = lambda: (lambda x: jpeg_size(x[1]) if x[0] == 200 else None)(self.s.raw("GET", f"/devices/{self.dev}/live"))
        w, h = size()
        sh("settings put system accelerometer_rotation 0; settings put system user_rotation 1; wm user-rotation lock 1")
        turned = wait(lambda: (lambda x: x and (x[0] > x[1]) != (w > h) and x)(size()), 40, 1)
        check("the picture turns with the screen", turned, f"{w}x{h}, then {turned}")
        sh("wm user-rotation lock 0; settings put system user_rotation 0")
        wait(lambda: size() == (w, h), 40, 1)
        time.sleep(3)  # Android breaks off a gesture while the screen still turns
        self.s.call("POST", f"/devices/{self.dev}/live/input", {"kind": "scroll", "x": 0.5, "y": 0.5, "notches": 2})
        check("the mouse wheel scrolls", wait(lambda: "scroll sent" in app_log(), 20, 1))
        open_game()
        self.s.call("POST", f"/devices/{self.dev}/live/input", {"kind": "home"})
        check("remote control reaches the device", wait(lambda: "home sent" in app_log(), 20, 1))
        self.typing()
        # Stopping and starting at once must leave the new view alone, and in control.
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "stop_live_share"})
        self.s.command(self.dev, "start_live_share", {"control": True})
        time.sleep(4)
        check("live view stopped and started at once goes on", wait(lambda: self.s.raw("GET", f"/devices/{self.dev}/live")[0] == 200, 40, 1))
        n = app_log().count("back sent")
        self.s.call("POST", f"/devices/{self.dev}/live/input", {"kind": "back"})
        check("live view started again right after a stop keeps control", wait(lambda: app_log().count("back sent") > n, 20, 1))
        self.s.command(self.dev, "stop_live_share")
        check("live view stops", wait(lambda: "LiveShare: stopped" in app_log(), 20, 1))
        check("and the notification is as before", wait(lambda: len(self.lasting()) == 1 and "A parent" not in self.lasting()[0], 20, 1), self.lasting())

    def live_sound(self):
        """What an app plays reaches a viewer that asked for it, and nobody before that."""
        if int(sh("getprop ro.build.version.sdk")) < 29:
            has = next(c for c in self.status()["capabilities"] if c["feature"] == "screen.live_sound")
            return check("live sound: this Android can't, and says so", not has["available"], has)
        sh(f"input keyevent 224; am force-stop {GAME}; am start -W -n {GAME}/com.example.game.Main --es tone 1")
        self.s.command(self.dev, "start_live_share", {"control": False})
        wait(lambda: self.s.raw("GET", f"/devices/{self.dev}/live")[0] == 200, 60, 1)
        check("what the child does stays in front", GAME in sh("dumpsys activity activities | grep -E 'topResumedActivity|mResumedActivity'"))
        send, read = self.s.watch(f"/devices/{self.dev}/live/ws")
        send({"type": "sound", "on": True})

        def listen(seconds):
            pcm, said, end = b"", 0, time.time() + seconds
            while time.time() < end and len(pcm) < 48000:
                b = read()
                if b[:4] == b"SND1":
                    said, pcm = said + 1, pcm + b[8:]
                else:
                    send({"type": "next"})
            return pcm, said
        check("live view has no sound until it is asked for", listen(6) == (b"", 0) and "sound on" not in app_log())
        self.s.command(self.dev, "start_live_share", {"control": False, "sound": True})
        pcm, said = listen(40)
        v = [int.from_bytes(pcm[i:i + 2], "little", signed=True) for i in range(0, len(pcm) - 1, 2)][-12000:]
        ups = [i for i in range(1, len(v)) if v[i - 1] < 0 <= v[i]]
        apart = sorted(b - a for a, b in zip(ups, ups[1:])) or [0]
        hz = 24000 / max(1, apart[len(apart) // 2])  # the usual distance, because a slow emulator plays with gaps
        check("live view sends what an app plays", abs(hz - 1000) < 60, f"{said} messages, {len(pcm)} bytes, {hz:.0f} Hz, loudest {max(v, default=0)}")
        check("the notification says so", wait(lambda: any("hears what this device plays" in x for x in self.lasting()), 60, 1), self.lasting())
        self.s.command(self.dev, "start_live_share", {"control": False, "sound": False})
        check("sound can be switched off again", wait(lambda: "sound off" in app_log(), 20, 1) and wait(lambda: not any("hears" in x for x in self.lasting()), 20, 1))
        self.s.command(self.dev, "stop_live_share")
        # Asked for and taken back while the live view before it still ends: the last word counts.
        said = app_log().count("sound on")
        self.s.command(self.dev, "start_live_share", {"control": True, "sound": True})
        self.s.command(self.dev, "start_live_share", {"control": False, "sound": False})
        time.sleep(10)
        check("sound and control taken back right after a restart stay off", app_log().count("sound on") == said
              and not any("hears" in x or "tap this screen" in x for x in self.lasting()), self.lasting())
        # The rules can be paused for as long as a parent is in control.
        paused = lambda: self.status().get("now", {}).get("state") == "paused"
        self.s.command(self.dev, "start_live_share", {"control": True, "pause": True})
        check("the rules are paused while in control", wait(paused, 60, 1))
        self.s.command(self.dev, "start_live_share", {"control": False})
        check("and are back without control", wait(lambda: not paused(), 60, 1))
        self.s.command(self.dev, "start_live_share", {"control": True, "pause": True})
        wait(paused, 60, 1)
        self.s.command(self.dev, "stop_live_share")
        check("and after the live view", wait(lambda: not paused(), 60, 1))
        sh(f"am force-stop {GAME}")

    def typing(self):
        """A text box takes text and keys like from a keyboard."""
        self.s.command(self.dev, "pause_restrictions", {"minutes": 5})
        time.sleep(3)
        sh(f"am force-stop {GAME}; am start -W -n {GAME}/com.example.game.Main --es type 1")
        # From the log, because "uiautomator dump" stops the app's accessibility service.
        box = lambda: (re.findall(r"TESTTYPE: =(.*)", sh("logcat -d -s TESTTYPE")) or [None])[-1]
        self.s.command(self.dev, "start_live_share", {"control": True})
        wait(lambda: self.s.raw("GET", f"/devices/{self.dev}/live")[0] == 200, 40, 1)
        for i in ({"kind": "text", "text": "wifx"}, {"kind": "key", "key": "backspace"}, {"kind": "text", "text": "i"}):
            self.s.call("POST", f"/devices/{self.dev}/live/input", i)
        check("typing by remote control", wait(lambda: box() == "wifi", 30, 2), repr(box()))
        # On a slow emulator that takes so long that the live view, with nobody watching, has ended.
        self.s.command(self.dev, "start_live_share", {"control": True})
        wait(lambda: self.s.raw("GET", f"/devices/{self.dev}/live")[0] == 200, 40, 1)
        # A viewer that can put pictures together gets a whole one, then what changes, such as the letters.
        send, read = self.s.watch(f"/devices/{self.dev}/live/ws?tiles=1")
        got, end = [], time.time() + 60
        while time.time() < end and not any(b[:4] == b"TIL1" and 16 < len(b) < len(got[0]) / 2 for b in got[1:]):
            b = read()
            if b[:1] == b"{":  # who watches
                continue
            got.append(b)
            send({"type": "next"})
            self.s.call("POST", f"/devices/{self.dev}/live/input", {"kind": "text", "text": "o"})
        check("after a whole picture only what changed comes", time.time() < end, [(b[:4], len(b)) for b in got])
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "resume_restrictions"})

    def calls(self):
        if "android.hardware.telephony" not in sh("pm list features"):
            return check("calls: skipped, no phone in this emulator", True)
        g = self.s.call("POST", "/phone-groups", {"name": "Family", "numbers": [{"number": "+16505550100", "label": "Parent"}]})
        self.policy("Calls", {"time.outside_windows": "unlimited", "calling.restrict_incoming": True, "calling.restrict_outgoing": True, "calling.unknown_calls": "both"},
                    [{"kind": "phone", "phoneGroupId": g["id"], "action": "allow", "limitMinutes": 0}])
        wait(lambda: "rules" in app_log())
        time.sleep(5)

        def ring(number):
            seen = len(app_log())
            adb("emu", "gsm", "call", number)
            out = wait(lambda: re.search(r"(allowed|blocked) incoming call", app_log()[seen:]), 30, 1)
            adb("emu", "gsm", "cancel", number)
            return out and out[1]

        check("a stranger's call is blocked", ring("6505550199") == "blocked")
        check("a listed number rings", ring("+16505550100") == "allowed")

        def dial(number):
            seen = len(app_log())
            sh(f"am start -a android.intent.action.CALL{'_EMERGENCY' if number in ('911', '112') else ''} -d tel:{number}")
            out = wait(lambda: re.search(r"(allowed|blocked) outgoing call", app_log()[seen:]), 12, 1)
            active = "mCallState=2" in sh("dumpsys telephony.registry")
            sh("input keyevent 6; input keyevent 224")  # with no call left, "end call" turns the screen off
            return (out and out[1]), active

        check("a stranger can't be called", dial("6505550199")[0] == "blocked")
        self.policy("Open", {"time.outside_windows": "unlimited"})

    def logs(self):
        self.s.command(self.dev, "start_logs")
        page = wait(lambda: (lambda p: p if p["lines"] else None)(self.s.call("GET", f"/devices/{self.dev}/logs?epoch=0&after=0")), 30, 1)
        check("the web app gets the kept log", page and len(page["lines"]) > 50, f"{len((page or {'lines': []})['lines'])} lines")
        open_game()
        more = lambda: any(GAME in x for x in self.s.call("GET", f"/devices/{self.dev}/logs?epoch={page['epoch']}&after={page['next']}")["lines"])
        check("new lines follow live", wait(more, 30, 1))
        check("no secrets in the log", not re.search(r"(?i)bearer |password=|\bpin[=:] ?\d", "\n".join(page["lines"])))

    def files(self):
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "file_mkdir", "payload": {"path": "/sdcard/e2e"}})
        check("folder made on the device", wait(lambda: "e2e" in sh("ls /sdcard"), 30, 1))
        r = self.s.command(self.dev, "file_list", {"path": "/sdcard"})
        check("folder listed", "e2e" in json.dumps(r.get("result", {})))
        check("the one lasting notification tells about the files", wait(lambda: len(self.lasting()) == 1 and "A parent can see, copy" in self.lasting()[0], 20, 1), self.lasting())
        self.s.command(self.dev, "file_delete", {"path": "/sdcard/e2e"})

    def installs(self):
        """A parent puts an app on the device, sees that it is suspended there, and opens a shell."""
        tool = "com.example.tool"
        with tempfile.TemporaryDirectory() as d, open(build_app(d, "InstallManifest.xml"), "rb") as f:
            line = b"--e2eboundary"
            body = line + b'\r\nContent-Disposition: form-data; name="file"; filename="tool.apk"\r\nContent-Type: application/octet-stream\r\n\r\n' + f.read() + b"\r\n" + line + b"--\r\n"
            file = self.s.call("POST", "/app-files", body, "multipart/form-data; boundary=e2eboundary")
        r = self.s.command(self.dev, "install_app", {"source": "file", "id": file["id"]}, 120)
        check("an uploaded app is installed", r["status"] == "done" and "package:" in sh(f"pm path {tool}"), r)
        state = lambda: next((a.get("state", "") for a in self.s.items(f"/devices/{self.dev}/apps") if a["package"] == tool), None)
        check("the server lists it", wait(lambda: state() is not None, 60, 2))
        self.s.command(self.dev, "suspend_app", {"package": tool})
        check("its status says suspended", wait(lambda: state() == "suspended", 60, 2), state())
        self.s.command(self.dev, "unsuspend_app", {"package": tool})
        check("and no longer once it is let go", wait(lambda: state() != "suspended", 60, 2), state())

        r = self.s.command(self.dev, "backup_app", {"package": tool}, 120)
        check("the app is saved to the library, which has this file already", r["status"] == "done" and (r.get("result") or {}).get("fileId") == file["id"], r)
        with tempfile.TemporaryDirectory() as d, tempfile.TemporaryDirectory() as d2:
            part = shutil.move(build_app(d2, "SplitManifest.xml"), d2 + "/part.apk")  # adb wants different names
            adb("install-multiple", "-r", build_app(d, "InstallManifest.xml"), part)
        r = self.s.command(self.dev, "backup_app", {"package": tool}, 120)
        saved = (r.get("result") or {}).get("fileId")
        check("an app in two parts is saved as one file", r["status"] == "done" and saved not in (None, file["id"]), r)
        self.s.command(self.dev, "uninstall_app", {"package": tool})
        check("then it is taken off", wait(lambda: "package:" not in sh(f"pm path {tool}"), 30, 1))
        r = self.s.command(self.dev, "install_app", {"source": "file", "id": saved}, 120)
        check("and comes back from the server with both parts", r["status"] == "done" and sh(f"pm path {tool}").count("package:") == 2, r)

        r = self.s.command(self.dev, "uninstall_app", {"package": tool})
        check("and the app can be taken off again", wait(lambda: "package:" not in sh(f"pm path {tool}"), 30, 1), r)

    def shell(self, elevate=False):
        """A terminal like the web app's: a function that types, one that gives what is shown, one that closes it."""
        t = self.s.call("POST", f"/devices/{self.dev}/terminal", {"cols": 80, "rows": 24, "elevate": elevate})["id"]
        self.said = {}

        def shown():
            self.said = self.s.call("GET", f"/terminals/{t}/output?after=0")
            return base64.b64decode(self.said.get("data") or "").decode("utf-8", "replace")
        send = lambda text: self.s.call("POST", f"/terminals/{t}/input", {"data": base64.b64encode(text.encode()).decode()})
        return send, shown, lambda: self.s.raw("DELETE", f"/terminals/{t}")

    def terminal(self):
        """The plain shell of a device that isn't paired, then pairing, then one with the rights of adb."""
        # A plain shell: it has no terminal, so Ctrl+C comes as a line of its own and becomes a signal.
        send, shown, close = self.shell()
        send("echo shell-$((40+2))\n")
        check("a shell answers, and its prompt names the device and the folder", wait(lambda: "shell-42" in shown() and re.search(r"❯.*themis@[\w.-]+.*:/\S* # ", shown()), 40, 1), shown())
        check("the one lasting notification tells about the shell", len(self.lasting()) == 1, self.lasting())
        check("with the rights of the app", "📱" in shown(), shown())
        send("sleep 600; echo sle''pt\n")
        time.sleep(3)
        send("\x03\necho after-$((40+3))\n")
        check("Ctrl+C stops what runs in the plain shell", wait(lambda: "after-43" in shown(), 20, 1) and "slept" not in shown(), shown())
        send(f"pm clear {PKG}\n")
        check("the plain shell doesn't clear this app", wait(lambda: "Not run:" in shown(), 20, 1), shown())
        close()
        send, shown, close = self.shell(elevate=True)
        check("without wireless debugging the device says why it can't elevate", wait(lambda: shown() is not None and self.said.get("ended"), 60, 1) and self.said.get("why") == "adb_unpaired", self.said)
        self.cable()
        if not getattr(self, "paired", False):
            return
        send, shown, close = self.shell()
        check("a paired device opens one with the rights of adb", wait(lambda: "🤖" in shown(), 60, 1), (self.said, shown()))
        close()
        check("and wireless debugging is off after it", wait(lambda: sh("settings get global adb_wifi_enabled") == "0", 40, 1))

    def debug_block(self):
        """Elevating while the rules block debugging. Ends with a restart, because that block takes adb from the computer too."""
        if not getattr(self, "paired", False):
            return self.cable() or getattr(self, "paired", False) and self.debug_block()
        def reachable():
            try:
                return subprocess.run(["adb", "shell", "echo up"], capture_output=True, text=True, timeout=10).stdout.strip() == "up"
            except subprocess.TimeoutExpired:
                return False
        rules = self.s.call("POST", "/policies", {"name": "No debugging", "kind": "device", "os": "android", "settings": {"android.block_usb_debugging": True}, "items": []})
        self.s.edit("device", self.dev, f"/devices/{self.dev}/policies", {"policyIds": [rules["id"]]})
        check("the rules block debugging", wait(lambda: not reachable(), 90, 2))
        send, shown, close = self.shell()
        check("then a terminal is a plain one", wait(lambda: "📱" in shown(), 60, 1), shown())
        close()
        send, shown, close = self.shell(elevate=True)
        check("and elevating gets the rights of adb with the rules on", wait(lambda: "🤖" in shown(), 60, 1), (self.said, shown()))
        send("id -un\r")
        check("which are those of adb's shell", wait(lambda: re.search(r"\n(shell|root)\r", shown()), 20, 1), shown())
        send("sleep 600\r")
        time.sleep(3)
        send("\x03")
        time.sleep(1)
        send("echo after-$((40+4))\r")
        check("Ctrl+C stops what runs there", wait(lambda: "after-44" in shown(), 20, 1), shown())
        send("cat\r")
        time.sleep(1)
        send("\x18\r")
        check("Ctrl+X reaches the program", wait(lambda: "^X" in shown() or "\x18" in shown(), 20, 1), shown())
        send("\x03")
        for i, c in enumerate((f"pm uninstall {PKG}", f"echo {PKG} | xargs pm clear", f"sh -c 'cmd package uninstall {PKG}'", "svc wifi disable")):
            send(c + "\r")
            check(f"not run: {c}", wait(lambda: shown().count("Not run:") > i, 20, 1), shown())
        send(f"pm clear {GAME}\r")
        check("other apps can be cleared", wait(lambda: "Success" in shown(), 20, 1), shown())
        time.sleep(15)  # passes over the rules meanwhile must leave the connection alone
        send("echo still-$((40+5))\r")
        check("it stays open while the rules go on", wait(lambda: "still-45" in shown(), 20, 1), shown())
        close()
        time.sleep(5)
        send, shown, close = self.shell()
        # Android itself ends every adb connection as it sets this block, and the app may not read the setting in a shell.
        check("after it debugging is blocked again", wait(lambda: "📱" in shown(), 60, 1), shown())
        close()
        self.s.edit("device", self.dev, f"/devices/{self.dev}/policies", {"policyIds": []})
        time.sleep(10)
        send, shown, close = self.shell()
        check("without the block a terminal has the rights of adb at once", wait(lambda: "🤖" in shown(), 60, 1), (self.said, shown()))
        send("settings put global adb_enabled 1; sleep 2; reboot\r")
        time.sleep(30)
        check("the device starts again", booted())
        check("with wireless debugging off", wait(lambda: sh("settings get global adb_wifi_enabled") == "0", 120, 2))

    def cable(self):
        """What the USB wizard does (web/src/lib/adbSetup.ts), so that the app may use the device's own adb."""
        p = GUIDE["pairing"]
        if int(sh("getprop ro.build.version.sdk")) < p["minSdk"]:
            return
        at = lambda: re.search(r"SSID: .*?, BSSID: ((?:[0-9a-f]{2}:){5}[0-9a-f]{2})", sh(p["status"]))
        if not at():
            sh("svc wifi enable; cmd wifi connect-network AndroidWifi open || su 0 cmd wifi connect-network AndroidWifi open")  # Android 12+ wants root
        bssid = wait(at, 60, 2)
        if not check("the emulator is on its Wi-Fi", bssid):
            return
        sh(p["off"])
        sh(p["trust"].replace("{{bssid}}", bssid[1]))
        fill = lambda c: c.replace("{{package}}", PKG).replace("{{service}}", "setup-e2e").replace("{{code}}", "0123456789abcdef")
        sh(fill(p["open"]))
        out = sh(fill(p["pair"]))
        sh(p["off"])
        self.paired = check("the app is paired over the cable", "result=1" in out, out)
        check("Android won't forget it", sh("settings get global adb_allowed_connection_time") == "0")

    def fallback(self):
        """The level below Device Owner: the accessibility service sends the child home."""
        self.enroll(owner=False)
        with tempfile.TemporaryDirectory() as d:
            adb("install", "-r", build_app(d, "HomeManifest.xml"))
        at = lambda: re.search(r"ResumedActivity[:=].*? (\S+/\S+)", sh("dumpsys activity activities"))[1]
        self.policy("Our home", {"time.outside_windows": "unlimited", "home.launcher": "managed", "home.handover_app": "com.example.home"})
        ours = f"{PKG}/{CLS}.LauncherActivity"
        # Somebody answers Android's question once; before the policy arrived there is nothing to choose.
        chosen = wait(lambda: "Success" in sh(f"cmd package set-home-activity {ours}") and "LauncherActivity" in sh("input keyevent HOME; sleep 3; dumpsys activity activities | grep ResumedActivity"), 60, 2)
        check("without Device Owner: this app's home screen can be chosen", chosen, at())
        sh("am start -W -n com.example.home/com.example.game.Main")
        check("and comes back when another one is opened", wait(lambda: "LauncherActivity" in at(), 30, 1), at())
        self.s.command(self.dev, "pause_restrictions", {"minutes": 30})
        check("a pause passes Home on to the other one", wait(lambda: at().startswith("com.example.home") or sh("input keyevent HOME") and None, 40, 3), at())
        self.s.command(self.dev, "resume_restrictions", {})
        self.policy("Open", {"time.outside_windows": "unlimited"})
        end = self.window("no_access")
        time.sleep(6)
        open_game()
        check("without Device Owner: sent home from a blocked app", wait(lambda: front() != GAME, 20), front())
        check("and told why", wait(lambda: "sent home from" in app_log(), 10))
        end()
        sh("settings put secure enabled_accessibility_services ''")
        check("parents hear when accessibility is turned off", wait(lambda: self.status()["controlTier"] != "accessibility", 60, 1), self.status()["controlTier"])

    # --- names, keys and updates -------------------------------------------------------------------
    def updated(self, version, seconds=240):
        return wait(lambda: self.status()["agentVersion"] == version, seconds, 3)

    def new_key(self):
        """The server's key changes; the old one vouches for it, so the app goes on updating."""
        old = self.status()["signedBy"]
        self.s.call("POST", "/signing-key/new")
        version = self.newer(1)
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "update_app", "payload": {}})
        check("the app takes an update signed with a new key", self.updated(version), self.status()["agentVersion"])
        now = wait(lambda: (lambda d: d if d["signedBy"] != old else None)(self.status()), 60, 2)
        check("and is still the device owner", now and now["controlTier"] == "device_owner")

    def second_app(self):
        """The app of another server: the one in control switches it off. Here it is this server under a new name."""
        app = self.s.call("GET", "/app-id")
        self.s.call("POST", "/me/confirm", {"password": "demo-demo-demo"})
        self.other = self.s.call("POST", "/app-id", {"uuid": app["uuid"]})["packageName"]
        apk = self.s.dir + "/other.apk"
        with open(apk, "wb") as f:
            f.write(self.s.call("POST", "/enrollments/app", {"os": "android"}))
        out = adb("install", "-t", apk)
        check("the app fits on the device a second time, under another name", "Success" in out, out[-200:])
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "sync", "payload": {}})
        seen = wait(lambda: self.status().get("otherAgents"), 60, 2)
        check("the app in control finds it and switches it off", seen and seen[0]["package"] == self.other and seen[0]["off"], seen)
        out = sh(f"am start -n {self.other}/{CLS}.MainActivity")
        check("it can't be opened", "Error" in out or "does not exist" in out, out)
        version = self.newer(2)
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "update_app", "payload": {}})
        check("the device goes on updating under the name it has", self.updated(version) and self.status()["packageName"] == PKG)

    def move(self):
        """What the USB wizard does to give a device this server's app and keep its record."""
        global PKG
        name, old = self.status()["name"], copies()
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "offboard", "payload": {"keepRecord": True}})
        owner = lambda: f"{PKG}/" in sh(GUIDE["checks"]["owner"]).partition("Device Owner")[2][:400]
        check("the old app lets go", wait(lambda: not owner(), 90, 2))
        check("the device stays on the server", self.status().get("releasedAt"))
        for app in sorted({*old, *copies()}):
            sh(GUIDE["remove"]["app"].replace("{{package}}", app))
        check("every copy can be removed", not copies(), copies())
        PKG = self.other if getattr(self, "other", None) else PKG
        self.install({"os": "android", "deviceId": self.dev})
        check("the new app takes over the record", self.connect(lambda: self.status()["online"]))
        now = wait(lambda: (lambda d: d if d["controlTier"] == "device_owner" else None)(self.status()), 60, 2) or self.status()
        check("with its name, in full control", now["name"] == name and now["controlTier"] == "device_owner" and now["packageName"] == PKG and not now.get("releasedAt"), now["controlTier"])

    def self_update(self):
        """Without Device Owner Android wants a tap for an update; root and the device's own adb don't need one."""
        if not self.dev or self.s.raw("GET", f"/devices/{self.dev}")[0] == 404 or self.status()["controlTier"] == "device_owner":
            if self.dev and self.s.raw("GET", f"/devices/{self.dev}")[0] != 404:
                self.offboard()
                sh(f"pm uninstall {PKG}")
            self.enroll(owner=False)
        self.cable()
        update = lambda: self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "update_app", "payload": {}})
        # A stand-in for a root manager that always says yes: su hands the command to a root shell.
        adb("root")
        adb("wait-for-device")
        d = "/data/local/tmp/xbin"  # over a folder that no app may look into
        sh(f"mkdir -p {d}; printf '#!/system/bin/sh\\nshift\\n(echo \"$@\"; cat) | nc 127.0.0.1 4455\\n' > {d}/su; chmod 755 {d} {d}/su; setenforce 0; mount --bind {d} /system/xbin")
        root = subprocess.Popen([f"{SDK}/platform-tools/adb", "shell", "nc -L -p 4455 sh -c 'read -r c; sh -c \"$c\"'"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        time.sleep(2)
        try:
            out = sh(GUIDE["root"]["ask"].replace("{{package}}", PKG))
            check("the app gets root when the USB setup has it ask", "result=1" in out, out)
            version = self.newer(3)
            update()
            check("it updates with root, without a tap", self.updated(version) and "trying with root" in app_log(), self.status().get("updateProblem"))
        finally:
            sh("umount /system/xbin; setenforce 1; pkill nc")
            root.kill()
        check("the server knows about root", self.status().get("root"))
        version = self.newer(4)
        update()
        check("without root it updates over its own wireless debugging", self.updated(version) and "trying over this device's own wireless debugging" in app_log(), self.status().get("updateProblem"))
        check("and doesn't ask for root again", not self.status().get("root"))
        check("and leaves wireless debugging off", wait(lambda: sh("settings get global adb_wifi_enabled") == "0", 60, 2))
        sh("svc wifi disable")
        time.sleep(5)
        self.newer(5)
        update()
        p = wait(lambda: self.status().get("updateProblem"), 120, 3)
        check("with neither it tells parents why", p and p["reason"] == "tap" and p["adb"] == "no_wifi", p)
        sh("svc wifi enable")

    def offboard(self):
        self.window("no_access")
        wait(suspended)
        self.s.call("POST", f"/devices/{self.dev}/commands", {"kind": "offboard", "payload": {}})
        check("the server forgets the device", wait(lambda: self.s.raw("GET", f"/devices/{self.dev}")[0] == 404, 60, 1))
        check("offboarding gives the device its own home screen", wait(lambda: PKG not in sh("cmd package resolve-activity --brief -a android.intent.action.MAIN -c android.intent.category.HOME"), 60, 2))
        check("offboarding frees every app", wait(lambda: not suspended() and not suspended("com.example.home"), 60, 1))
        check("and gives up Device Owner", wait(lambda: PKG not in sh("dpm list-owners 2>/dev/null; dumpsys device_policy | grep -A3 'Device Owner:'"), 30, 1))
        if getattr(self, "paired", False):
            check("the app removes itself with no one touching it", wait(lambda: "package:" not in sh(f"pm path {PKG}"), 60, 2))
            check("and leaves wireless debugging off, with Android's own limit", wait(lambda: sh("settings get global adb_wifi_enabled; settings get global adb_allowed_connection_time").split() == ["0", "null"], 30, 1))


def build_app(out, manifest="AndroidManifest.xml"):
    """Compiles a small app: the one that gets blocked, or with another manifest a push app or the like."""
    tools, platform = sorted(glob.glob(f"{SDK}/build-tools/*"))[-1], sorted(glob.glob(f"{SDK}/platforms/*"))[-1] + "/android.jar"
    src, quiet = HERE + "/target", {"check": True, "stdout": subprocess.DEVNULL, "stderr": subprocess.DEVNULL}
    subprocess.run(["javac", "-source", "11", "-target", "11", "-cp", platform, "-d", out, *glob.glob(src + "/src/com/example/*/*.java")], **quiet)
    subprocess.run([f"{tools}/d8", "--lib", platform, "--min-api", "26", "--output", out, *glob.glob(out + "/com/example/*/*.class")], **quiet)
    subprocess.run([f"{tools}/aapt2", "link", "-I", platform, "--manifest", f"{src}/{manifest}", "-o", out + "/a.apk"], **quiet)
    subprocess.run(["zip", "-qj", out + "/a.apk", out + "/classes.dex"], **quiet)
    subprocess.run([f"{tools}/zipalign", "-f", "4", out + "/a.apk", out + "/game.apk"], **quiet)
    subprocess.run([f"{tools}/apksigner", "sign", "--ks", HERE + "/../app/debug.keystore", "--ks-pass", "pass:android", out + "/game.apk"], **quiet)
    return out + "/game.apk"


STEPS = ["enroll", "blocking", "time_limit", "app_times", "left_alone", "countdown", "volume", "extra_time", "lockdowns", "sign_in", "wifi_help", "radios", "dns", "push", "games", "next_round", "users", "alive", "server_gone", "live_view", "live_sound", "calls", "logs", "files", "installs", "terminal", "launcher", "launcher_reboot", "sleep", "reboot", "debug_block", "new_key", "second_app", "move", "offboard", "fallback", "self_update"]


def main():
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(1))  # so that the server is stopped as well
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--server", required=True)
    p.add_argument("--apk", required=True)
    p.add_argument("--only", help="comma-separated steps, after enroll: " + ", ".join(STEPS[1:]))
    a = p.parse_args()
    booted()
    reset()
    with tempfile.TemporaryDirectory() as d:
        adb("install", "-r", build_app(d))
    run = Run(a)
    try:
        for step in ["enroll", *(x for x in a.only.split(",") if x != "enroll")] if a.only else STEPS:
            print(f"-- {step}", flush=True)
            try:
                awake()
                getattr(run, step)()
            except Exception as e:  # one broken step must not hide the others
                check(step, False, f"{type(e).__name__}: {e}")
    finally:
        with open("e2e-device.log", "w") as f:
            f.write(app_log())
        run.s.close()
    bad = [n for n, ok in results if not ok]
    print(f"{len(results) - len(bad)} of {len(results)} checks passed")
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
