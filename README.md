<img src="web/public/icon.svg" width="96" alt="">

# Themis

Self-hosted parental controls for Android tablets and phones and Windows computers. An iPhone and iPad app is [written but untested](agents/ios/README.md); a macOS agent is [planned](docs/spec/platforms.md).

> **Alpha.** Usable, but much of it is not yet tested on real devices. Read the [alpha notes](docs/guide/alpha-notes.md) first.

## What it does

- **Rules that stack:** put rules in policies, share them between children and devices, and see exactly which policy decides what.
- **Schedules:** no limit, a time limit, or no access; holidays; daily limits per group of apps; temporary windows for a road trip. Enforced on the device, offline too.
- **Earning time:** learning games from JK to grade 8 (Ontario curriculum), your own game packages, and a time bank the child chooses when to spend.
- **Requests:** more time, a new app, a finished chore. Answer from your phone.
- **Devices:** apps, screenshots, live view with optional control, files, find and ring, messages, lock and unlock, DNS filter or WireGuard.
- **Reports:** screen time, web pages, domains per app, calls, learning, places.
- **Phones:** who can call and be called. Emergency numbers always work, with an urgent alert to parents.
- **For the family:** permission groups decide which adult sees and does what; children can see what is collected about them. English, French, German and Italian.
- **Self-hosted:** one Go binary with SQLite; built-in accounts, OIDC or forward auth; encrypted backups; notifications in the browser or by 23 services. No cloud service is required.

## Get started

1. [Install the server](docs/guide/install.md) (Debian package, Docker, or a Windows zip).
2. [Add a device](docs/guide/add-a-device.md). On Android, "full control" is set up from the device itself over wireless debugging, or from the web app over USB. No factory reset is needed.
3. [Getting started](docs/guide/getting-started.md): the first child, policy and device. The whole [guide](docs/guide/index.md) is also in the web app under **Help**.

To look around first, `themis demo --data-dir demo` fills an empty folder with a made-up family, then `themis serve --data-dir demo` runs it (sign in as `demo`, password `demo-demo-demo`).

Downloads: [GitHub releases](https://github.com/Cerothen/themis/releases) (server archives, .deb and the unsigned apps for devices, which you upload to your server so that it signs them). Docker image: `ghcr.io/cerothen/themis`.

## Repository

| Folder | What |
| --- | --- |
| `server/` | Go server: API (OpenAPI at `/api/openapi.yaml`), policy engine, SQLite storage |
| `web/` | React + Mantine web app (PWA) |
| `agents/android/` | Kotlin Android agent; `domain/` holds the rules engine in plain Kotlin |
| `shared/` | What every component reads: capability matrix, policy settings, permissions, setup guides, test fixtures |
| `deploy/` | Packaging: .deb, systemd, Docker, install script |
| `docs/` | [User guide](docs/README.md) and the [design spec](docs/spec/README.md) |

`make` builds the server with the web app and the games inside (`dist/themis`), `make test` runs the server and web checks, `make test-games` plays every built-in game, `make test-browser` drives the web app in a browser, `make test-agent` runs the Android app's tests (needs the Android SDK), and `make test-emulator` runs the app on an emulator. See [CLAUDE.md](CLAUDE.md) for contributor rules: development happens on `dev`, and `main` gets releases.

## License

Apache License 2.0. See [LICENSE](LICENSE). The Android app lists its third-party licenses.
