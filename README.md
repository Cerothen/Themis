# Themis

Self-hosted parental controls for Android tablets and phones. Windows, macOS and iOS agents are planned ([plan](docs/spec/platforms.md)).

> **Alpha.** Usable, but much of it is not yet tested on real devices. Read the [alpha notes](docs/guide/alpha-notes.md) first.

## What it does

- **Schedules per child:** no limit, fixed time, flexible time that can be earned, or no access; holidays; daily app limits; always allowed and always blocked apps. Enforced on the device, offline too.
- **Earning time:** learning games and questions from JK to grade 8 (Ontario curriculum), custom game packages, a time bank the child chooses when to spend.
- **Right now:** live dashboard, give or take time, temporary override windows (say, no limit for a road trip), requests for more time, chores.
- **Devices:** web history, per-app domain reports, DNS filter or WireGuard, screenshots, live view with optional remote control, install and update apps, find my tablet, messages, lock and unlock.
- **Phones:** call log, who can call and be called, and emergency numbers always allowed, with an urgent alert to parents.
- **Self-hosted:** one Go binary with SQLite, built-in accounts, OIDC or forward auth, web push notifications, an installable web app (PWA). No cloud service is required.

## Get started

1. [Install the server](docs/guide/install.md) (Debian package, Docker, or a Windows zip).
2. [Add a tablet or phone](docs/guide/add-a-tablet.md). "Full control" is set up from the tablet itself over Wireless debugging, or from the web app over USB. No factory reset is needed.
3. [Everyday use](docs/guide/everyday-use.md).

Downloads: [GitHub releases](https://github.com/Cerothen/themis/releases) (server archives, .deb and the Android APK). Docker image: `ghcr.io/cerothen/themis`.

## Repository

| Folder | What |
| --- | --- |
| `server/` | Go server: API (OpenAPI at `/api/openapi.yaml`), WebSocket hub, auth, SQLite storage |
| `web/` | React + Mantine admin web app (PWA) |
| `agents/android/` | Kotlin Android agent; `domain/` holds the shared rules engine in plain Kotlin |
| `shared/` | Capability matrix (what works on which tier and Android version) and setup guides |
| `deploy/` | Packaging: .deb, systemd, Docker, install script |
| `docs/` | [User guide](docs/README.md) and the [design spec](docs/spec/README.md) |

Build: `make web server` builds the server with the web app inside (`dist/themis`). The Android app builds with Gradle in `agents/android` (needs the Android SDK). See [CLAUDE.md](CLAUDE.md) for contributor rules: development happens on `dev`, and `main` gets releases.

## License

Apache License 2.0. See [LICENSE](LICENSE). The Android app's third-party licenses are listed in the app (About › Open-source licenses).
