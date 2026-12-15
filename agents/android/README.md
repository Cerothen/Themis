# Android agent

Kotlin device agent (Device Owner first, lower tiers as fallback). Spec: `docs/spec/device-onboarding.md`, `rules-and-time.md`, `earning.md`.

## Modules

- `domain/`: plain Kotlin, no `android.*` imports. Rules bundle model, schedule evaluation, time ledger sums, the enforcement policy, the usage meter and the override PIN guard. `./gradlew :domain:test` runs with any JDK 17+.
- `app/` (next): Android app, services and the Device Owner receiver. Needs the Android SDK.
