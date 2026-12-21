# Onboarding guides

Shared guide steps and command templates used by both the web UI and the Android app. See `docs/spec/device-onboarding.md`.

| File | Used by |
| --- | --- |
| `device-owner.json` | Device Owner setup commands and checks. The web UI imports it (USB wizard, manual commands); the Android app bundles it as an asset (wireless self-promotion, admin page commands). `{{package}}` is the app's application ID. |
