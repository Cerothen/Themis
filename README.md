# Themis

Self-hosted parental controls, starting with Android tablets. Windows, macOS and iOS are planned (see `docs/spec/platforms.md`).

Themis has three parts that live in this repository:

| Folder | Component | Stack |
| --- | --- | --- |
| `server/` | Controller: API, WebSocket hub, auth, data storage | Go |
| `web/` | Admin console: responsive React PWA | React, TypeScript, Mantine |
| `agents/android/` | Device agent installed on each tablet | Kotlin |

Shared, machine-readable definitions (such as the device capability matrix) live in `shared/`, and the design spec lives in `docs/spec/`.

Status: spec complete (step 1); server and web shell next. See [docs/spec](docs/spec/README.md).

## License

Apache License 2.0. See [LICENSE](LICENSE).
