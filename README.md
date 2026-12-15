# Themis

Self-hosted parental controls for Android tablets.

Themis has three parts that live in this repository:

| Folder | Component | Stack |
| --- | --- | --- |
| `server/` | Controller: API, WebSocket hub, auth, data storage | Go |
| `web/` | Admin console: responsive React PWA | React, TypeScript, Mantine |
| `android/` | Device agent installed on each tablet | Kotlin |

Shared, machine-readable definitions (such as the device capability matrix) live in `shared/`, and the design spec lives in `docs/spec/`.

Status: planning. See `docs/spec/` once the spec lands.

## License

Apache License 2.0. See [LICENSE](LICENSE).
