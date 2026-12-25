# Deployment

| Method | How |
| --- | --- |
| Debian / Ubuntu | `curl -fsSL https://raw.githubusercontent.com/Cerothen/themis/main/deploy/install.sh \| sudo bash` (installs the .deb; run again to update) |
| Other Linux with systemd | Same script; falls back to the binary plus `deploy/systemd/themis.service` |
| Docker | `deploy/docker/compose.yaml`, image `ghcr.io/cerothen/themis` |
| Windows | Zip from the GitHub release; run `themis serve --data-dir <folder>` |
| macOS | No prebuilt binary; use Docker or build from source (`make server`) |

Releases (server archives, .deb, Docker image and the Android and Windows apps, marked pre-release during the beta) are built by `.github/workflows/release-server.yml` when release notes for a new version arrive on `main` ([how](../docs/releases/README.md)). The Android and Windows apps in it are unsigned on purpose: each server signs them with its own key at upload. `deploy/release-notes.md` says so at the end of every release's notes; `deploy/release-server.sh` does the same locally.

Files:

- `config/themis.yaml`: default config installed to `/etc/themis/themis.yaml`.
- `systemd/themis.service`: hardened unit (runs as `themis`, writes only `/var/lib/themis`).
- `systemd/themis-update.path`, `systemd/themis-update.service`: install updates asked for in the web app, as root (`docs/spec/server-config.md`, Updates).
- `nfpm.yaml`, `postinstall.sh`, `preremove.sh`: .deb packaging.
- `docker/Dockerfile`: multi-stage build to a distroless image, data in `/data`.

The server expects a reverse proxy for TLS by default. For a quick LAN setup without one, set `listen.tls: self-signed`.
