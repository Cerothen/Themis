# Capability matrix

`capabilities.yaml` lists every controllable feature with the mechanisms that provide it on Android (control tier, minimum API level, the API used) and its planned iPadOS support. It is validated by `capabilities.schema.json`.

- The server serves it at `GET /api/v1/system/capabilities`.
- The web UI renders support badges and the device capability popup from it.
- The Android agent picks the mechanism for its current tier and reports a per-device snapshot.

Entries marked `verify: true` come from documentation and still need checking on real hardware.
