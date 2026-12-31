# Architecture

```
            parents (browser / installed PWA)
                        |
               HTTPS + WebSocket
                        |
   user's reverse proxy (TLS, optional forward auth)
                        |
   +--------------------+--------------------+
   |              themis server (Go)         |
   |  /api/v1/*         admin API (OpenAPI)  |
   |  /api/v1/ws        admin live events    |
   |  /api/device/v1/*  device API           |
   |  /api/device/v1/ws device channel       |
   |  /app, /app/{os}   app packages         |
   |  /                 embedded web UI      |
   |  data dir: SQLite, files, keys, backups |
   +--------------------+--------------------+
                        |
               HTTPS + WebSocket (device certificate)
                        |
           devices running the Themis agent
```

The server is the only component with state that matters long term. Devices cache rules and queue events so they keep enforcing while offline. The web UI is a static bundle embedded in the server binary and talks only to the documented API.

## Repo layout

```
themis/
  docs/spec/            this spec
  shared/               read by more than one component
    capabilities/       capability matrix (YAML + JSON Schema)
    policy/             every policy setting, starter templates, and what the setup makes as examples
    permissions.yaml    every permission
    hardware/ notify/ games/   hardware features, notification services and events, built-in games
    symbols.json        sign-in symbols
    guides/             onboarding steps and command templates, read by web and android
    fixtures/bundle-v2/ rules bundles with expected decisions; every agent must pass them
  server/               Go module
    cmd/themis/         main package
    internal/policyspec embeds shared/ (go generate copies it)
    internal/policy     pure rules engine: resolves policies, builds bundles, previews
    internal/entity     entity kinds, usage, delete, edit locks, retention
    internal/api/crud   one implementation of list/create/update/delete for every entity
    internal/api/v1     people's API; internal/api/device: devices' API
    internal/auth ca seal guard version   sign-in, device certificates, sealing, outbound requests, version handshake
    internal/hub live push wake notify    WebSockets, live view, wake-ups, notifications
    internal/domainlist games agents backup   list fetching, game packages, app packages, backups
    internal/updater                          finds and installs newer server releases
    internal/signing appid apkstamp exestamp  the key every app is signed with; the Android app's name; signing the Android and Windows apps and adding a ticket
    migrations/         SQL migrations (goose); changes are new files
    openapi/            generated openapi.yaml (committed, checked in CI)
  web/                  Vite + React + TypeScript
    src/tree/           sidebar, pages and tabs
    src/entities/       lists and editors of every entity
    src/pages/          everything else
    src/kit/            component kit
    src/api/            generated types and client
  games/                  the built-in games, one HTML package each (TypeScript, Preact)
  agents/               one folder per device agent
    android/            Gradle project
      app/              Android app (screens, services, Device Owner)
      domain/           plain Kotlin: bundle, time, matching, game packages (no android.* imports)
    windows/            Go service and helper; its core/ and ui/ also run in the iOS app
    ios/                Swift app and Screen Time extensions around that core (gomobile)
  deploy/
    docker/             Dockerfile, compose example
    systemd/            themis.service (hardened)
    debian/             .deb packaging
    install.sh          curl | bash installer and updater
```

## Libraries

**Server (Go):** Huma v2 on chi (API and OpenAPI 3.1), cobra + koanf (CLI, YAML, environment), modernc.org/sqlite (pure Go, so cross-compiling needs no C toolchain), goose, coder/websocket, go-oidc + x/oauth2, alexedwards/scs (sessions), argon2id, pquerna/otp (codes from an authenticator app), go-webauthn (passkeys), webpush-go, nikoksr/notify and mautrix (notification services), filippo.io/age (encrypted backups), ulid, sslmate go-pkcs12 (a provided signing key), klauspost/compress and ulikunitz/xz (uploaded games in .tar.zst and .tar.xz), shogo82148/androidbinary (reads an APK's package and version), sassoftware/relic (Authenticode signatures), golang.org/x/image (profile pictures). Certificates and signatures use the standard library.

**Web:** React, Mantine, mantine-datatable, @dnd-kit, TanStack Router, Query and Virtual (the device log), xterm.js (the terminal), openapi-typescript + openapi-fetch, i18next, Leaflet (used directly; react-leaflet's licence isn't compatible), d3-zoom and d3-selection (ISC; zooming the timeline of the usage report), qrcode.react, @simplewebauthn/browser (passkeys), vite-plugin-pwa, Tango ADB (`@yume-chan/*`) for USB setup. Tests: Vitest, and Playwright (Apache-2.0) for the whole app in a browser; ESLint with i18next's literal-string rule. Help: react-markdown with remark-gfm and rehype-slug, github-slugger, minisearch (search in the help). Input checks: validator.js. Shades of the server's own color: @mantine/colors-generator with chroma-js (BSD-3-Clause). `yaml` makes the reference pages of the help.

**Built-in games** (`games/`): Preact, esbuild, yaml; Vitest and Playwright for their tests.

**Look:** the Outfit font for headings (SIL Open Font License 1.1), see [branding.md](branding.md).

**Android:** Jetpack Compose, OkHttp, kotlinx.serialization, ZXing (`zxing-android-embedded`) for QR codes, androidx.webkit (custom games), commons-net (network time), libadb-android 3.1.1 (own wireless ADB; Apache-2.0 option, published only on JitPack, so the build allows jitpack.io for that group alone) with Conscrypt and BouncyCastle, the WireGuard tunnel library (about 14 MB of native code), the UnifiedPush connector, and Firebase Cloud Messaging. Firebase is never set up from a bundled file: the app starts it only when the server offers its own project, with analytics and auto-init off. Data is kept in files and preferences, sealed where it matters. Tests: JUnit 5 for `domain`, Robolectric (MIT) with JUnit 4 for the app. Every shipped library is listed in `Licenses.kt`.

**Windows:** Go with golang.org/x/sys, miekg/dns (the DNS filter), coder/websocket, go-winio (named pipes) conpty (the terminal), tinygo bluetooth (the search for Bluetooth LE devices) and go-webview2 (the web view); the child's pages use Preact and esbuild. See [platforms.md](platforms.md#windows).

**iOS:** Swift with SwiftUI and Apple's FamilyControls, ManagedSettings and DeviceActivity; gomobile (golang.org/x/mobile) wraps the Go agent, XcodeGen makes the project. See [platforms.md](platforms.md#ios-and-ipados).

libadb-android depends on spake2-android, which is LGPL-3.0. It is a separate library linked unmodified, which LGPL allows in an Apache-2.0 app; the APK's license notice must name it and point to its source.

## Communication

- **Web UI:** REST for everything, plus one WebSocket whose events only say "fetch again", and one for each open live view.
- **Devices:** signed REST for everything (see [auth.md](auth.md)); the WebSocket carries hints, live input and the pictures and sound of a live view. A server that can't be reached is left alone for 5 seconds after the third failure, then ever longer up to a minute, until the device's network changes (`Cooldown` on Android, `cooldown` on Windows, where only a new address ends it early). An unsigned answer counts as not reached, because it comes from a proxy; an unsigned `425` or `429` pauses at once, for 1 second at first and then ever longer, or for as long as `Retry-After` says, up to a minute. Every command is queued with an id and answered, so nothing is lost while a device is offline.
- **Check-in:** every 5 minutes with the screen on (`device.checkin_screen_on_minutes`). Once it goes off, a device that a push can wake waits 20 minutes (`device.checkin_minutes`), then 40, 80 and from there on 160 each time. Without a push it always waits 30 (`device.checkin_no_push_minutes`). It looks again which applies at every check-in and whenever an app is installed, removed or turned off, which also reports the new app list at once. Only check-ins on schedule count: one after a push doesn't change the waits, and turning the screen on starts over. A failed check-in is tried once more after 5 minutes. Every other check-in on schedule takes a fresh location first, unless `device.location` is off; places and the location history keep their own interval. Android timers stop in deep sleep, so the app sets an exact alarm and holds a wake lock while it works. Each check-in tells the server when the next one is planned. The app keeps its WebSocket open only while the screen is on, during live view, for 30 seconds after the screen goes off and for 2 minutes after a wake-up arrives, which saves battery. With it closed, a command wakes the device by UnifiedPush or FCM if one is set up, else it waits for the next check-in. So does a change of the rules, one minute after it.
- **Wake-ups that fail:** a woken device has 75 seconds to get in touch, then the push goes out once more, and after another 75 seconds it counts as missed (`device_wake.missed`, shown in the device's Status tab with what the push service answered and whether Android's battery saving can cut the push app off). After two missed in a row the check-in answer says `unreliable`: the device checks in as without a push and registers with its push app again, until a wake-up is answered. ntfy's answer 507 (no push app has listened on the address for a day) counts as `unreliable` at once, and the web app explains it. The server pings a device's connection before it trusts it: after a command sent over it, and when a parent presses Wake. A dead one is closed and a push sent instead. On Android the app exempts its push app from battery saving itself where it has adb rights (`SelfHelp`); elsewhere its control page leads to the setting.
- **Notifications:** each target (a person's own or a global one) picks its events, quiet hours and language. Services are in `shared/notify/services.yaml`. A browser is a target like the others: its Web Push address and keys are the settings, one target per browser, and it is removed from a person when somebody else sets it up. Every text the server writes is in `shared/notify/texts.yaml` in all languages and is made for each target: its own language, else its owner's, else English. Names and messages that people typed stay as typed. A target for one person only hears about children that person can see. Every message links to what it is about: `?open=device:ID` opens an item's window, `?request=ID` the answer to a request, `?child=` and `?device=` choose what a report shows. Outside a browser the link is a line of the text, with `publicURL` or else the address the target was set up from. A browser's notification has buttons (approve or reject a request, a ticked chore or a device that wants back; wake a silent device) that `push-sw.js` sends with the reader's own sign-in; when that fails, the page opens.
