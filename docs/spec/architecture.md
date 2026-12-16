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
   |  /                 embedded web UI      |
   |  data dir: SQLite, files, keys, backups |
   +--------------------+--------------------+
                        |
               HTTPS + WebSocket (device key)
                        |
           tablets running the Themis agent
```

The server is the only component with state that matters long term. Tablets cache rules and queue events so they keep enforcing while offline. The web UI is a static bundle embedded in the server binary and talks only to the documented API.

## Repo layout

```
themis/
  docs/spec/            this spec
  shared/
    capabilities/       capability matrix (YAML + JSON Schema)
    guides/             onboarding guide text and command templates, read by web and android
    rules-tests/        conformance fixtures every agent's rules engine must pass (planned)
  server/               Go module
    cmd/themis/         main package
    internal/           api, auth, config, db, devices, rules, ws, apkstamp, ...
    migrations/         goose SQL migrations
    openapi/            generated openapi.yaml (committed, checked in CI)
  web/                  Vite + React + TypeScript
    src/kit/            component kit (KtField, KtSection, ...)
    src/tree/           settings tree definition and renderer
    src/pages/          special pages (dashboard, wizards, live view)
    src/api/            generated client
  agents/               one folder per device agent
    android/            Gradle project
      app/              Android app (UI, services, DPC receiver)
      domain/           plain Kotlin: rules engine, time pools, questions (no android.* imports)
    desktop/            Windows and macOS agent in Go (planned, see platforms.md)
    ios/                iOS app (planned)
  deploy/
    docker/             Dockerfile, compose example
    systemd/            themis.service (hardened)
    debian/             .deb packaging
    install.sh          curl | bash installer and updater
```

## Libraries

Server (Go): Huma v2 on chi (API + OpenAPI 3.1), cobra + koanf (CLI/YAML/env config), modernc.org/sqlite (pure Go, so cross-compiling needs no C toolchain), sqlc + goose, coder/websocket, coreos/go-oidc + x/oauth2, alexedwards/scs (sessions), argon2id, go-webauthn, pquerna/otp, go-co-op/gocron, SherClockHolmes/webpush-go, log/slog, prometheus client_golang, shogo82148/androidbinary (MIT; reads the release APK's package and version), golang.org/x/image (BSD-3-Clause; WebP decoding and scaling of profile pictures). Releases built with GoReleaser.

Web: Vite, React, TypeScript, Mantine (+ Mantine Charts), mantine-react-table, TanStack Router + Query, openapi-typescript + openapi-fetch, zod, vite-plugin-pwa, Tango ADB (`@yume-chan/adb`, `@yume-chan/adb-daemon-webusb`) for the WebUSB wizard.

Android: Kotlin, Jetpack Compose, OkHttp (HTTP + WebSocket), kotlinx.serialization, Room, WorkManager, libadb-android 3.1.1 (wireless ADB self-promotion; Apache-2.0 or GPL-3.0, used under Apache-2.0; published only on JitPack, so the Android build allows jitpack.io for that group alone) with Conscrypt and BouncyCastle, ZXing (zxing-android-embedded) for QR scanning, the WireGuard tunnel library (`com.wireguard.android:tunnel`, Apache-2.0, bundles wireguard-go under MIT; adds about 14 MB of native code across ABIs). Wake-ups: the UnifiedPush connector (`org.unifiedpush.android:connector`, Apache-2.0, with Tink) and Firebase Cloud Messaging (`com.google.firebase:firebase-messaging`, Apache-2.0, which pulls Google Play services client libraries under the Android SDK License). Firebase is never configured from a bundled google-services.json: the app initialises it at runtime only when the server offers its own Firebase project, and auto-init and analytics are off. The server sends FCM through the HTTP v1 API with `golang.org/x/oauth2/google` (BSD-3) and UnifiedPush through webpush-go. The DNS filter reads only the DNS question and writes refusals itself (`domain/Dns.kt`), so it needs no DNS library.

libadb-android depends on spake2-android, which is LGPL-3.0. It is a separate library linked unmodified, which LGPL allows in an Apache-2.0 app; the APK's license notice must name it and point to its source.

## Communication

- Admin UI: REST for everything, plus one WebSocket that pushes events (device online, usage tick, request for time). Events only invalidate cached queries; data always comes from REST.
- Devices: one WebSocket while connected (commands down, events up), with REST fallbacks for check-in and bulk upload. Every command is queued server-side with an id and acknowledged by the device, so nothing is lost while a tablet is offline.
- Check-in: at least every 20 minutes with the screen off and every 5 minutes with the screen on, whether or not a WebSocket is open. The Android agent keeps its WebSocket open only while the screen is on, during a live session, and for 2 minutes after the screen goes off or a wake-up push arrives; otherwise it closes it to save battery (the server and a proxy each ping an open socket every 30-60 s, which keeps the radio awake). With the socket closed, a queued command reaches the device by wake-up push (UnifiedPush or FCM) if one is registered, else at the next check-in. With the screen off the agent's loop wakes only for check-ins.
