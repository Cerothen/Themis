# Deployment

| Method | How |
| --- | --- |
| Debian / Ubuntu | `curl -fsSL https://raw.githubusercontent.com/Cerothen/themis/main/deploy/install.sh \| sudo bash` (installs the .deb; run again to update) |
| Other Linux with systemd | Same script; falls back to the binary plus `deploy/systemd/themis.service` |
| Docker | `deploy/docker/compose.yaml`, image `ghcr.io/cerothen/themis` |
| Windows | Zip from the GitHub release; run `themis serve --data-dir <folder>` |
| macOS | No prebuilt binary; use Docker or build from source (`make server`) |

Releases (server archives, .deb, Docker image and the Android release APK, marked pre-release during the alpha) are built by `.github/workflows/release-server.yml` when a tag `s<YY.MM.DDHHmm>` is pushed on `main`. Set the repository secrets `THEMIS_RELEASE_KEYSTORE_B64` (base64 of the keystore), `THEMIS_RELEASE_KEYSTORE_PASSWORD`, `THEMIS_RELEASE_KEY_ALIAS` and `THEMIS_RELEASE_KEY_PASSWORD` to sign the APK with your own key; without them it is signed with the public debug key (see `docs/spec/versioning.md`); `deploy/release-server.sh` does the same locally.

Files:

- `config/themis.yaml`: default config installed to `/etc/themis/themis.yaml`.
- `systemd/themis.service`: hardened unit (runs as `themis`, writes only `/var/lib/themis`).
- `systemd/themis-update.path`, `systemd/themis-update.service`: install updates asked for in the web app, as root (`docs/spec/server-config.md`, Updates).
- `nfpm.yaml`, `postinstall.sh`, `preremove.sh`: .deb packaging.
- `docker/Dockerfile`: multi-stage build to a distroless image, data in `/data`.

The server expects a reverse proxy for TLS by default. For a quick LAN setup without one, set `listen.tls: self-signed`.
