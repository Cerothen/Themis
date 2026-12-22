# Android agent

Kotlin device agent (Device Owner first, lower tiers as fallback). Spec: `docs/spec/device-onboarding.md`, `rules-and-time.md`, `earning.md`.

## Modules

- `domain/`: plain Kotlin, no `android.*` imports. The rules bundle, window and time decisions, matching, the ledger, sign-in checks, earning rules and every question generator. `./gradlew :domain:test` runs with any JDK 17+ and checks the shared fixtures in `shared/fixtures/`.
- `app/`: the Android app. Needs the Android SDK (compileSdk 37.2, build-tools 37); `settings.gradle.kts` skips it when no SDK is found. `./gradlew :app:assembleDebug`.

## Tests

- `make test-agent`: `domain` tests, then the app's pages drawn by Robolectric in every language (pictures in `app/build/screens/`).
- `make test-agent-live`: the app's network code against a running server with demo data: enrolment, sync, commands, files, refusing another server, leaving. The Makefile says how to start the server.

## App structure (`app/src/main/kotlin/.../agent`)

| Part | Files |
| --- | --- |
| Loop and enforcement | `AgentService` (notice, tick, check-ins, WebSocket), `Enforcer` (tiers, blocking), `DeviceRules` (device-wide settings), `BlockerAccessibilityService`, `NetworkControl` and `DnsFilterService`, `CallControl`, `Lockout` |
| Server | `ServerClient` (signed API), `DeviceKey` (Keystore key and certificate), `Commands`, `DeviceFiles`, `LiveShare`, `ScreenCapture`, `ScreenProjection`, `RemoteInput`, `LocationReporter`, `WakePush`, `Updater`, `Offboarding` |
| Setup | `SelfPromotion` and `LocalAdb` (Device Owner over the device's own wireless ADB) |
| Pages | `MainActivity`, `HomePages`, `AdminPages`, `ChildPickerActivity`, `SignIn`, `BlockedActivity`, `AlertActivity`, `ShareActivity`, `Notices`, `Ui` |
| Games | `EarningActivity`, one file per game or group of games, `CustomGameRuntime`, `GameLabActivity` (debug) |
| Data | `Store` (files and preferences), `Avatars`, `DomainLists` |

Debug builds also accept the fixed admin PIN `123456` (`BuildConfig.DEV_ADMIN_PIN`) so a development device can be recovered if its server is lost. Release builds set it to an empty string; check with `unzip -p app-release.apk 'classes*.dex' | grep -c -a -P '\x06123456\x00'` (must print 0).

The admin pages are open until rules arrive (nothing is enforced before then); after that they need the override PIN, checked against the hash in the bundle.

Builds take their version from `-PthemisBuildTime` (CI passes the commit time) or the current UTC time.

## Signing

Debug builds (local and CI) are signed with `app/debug.keystore`, committed on purpose so every debug build can update the one before it: Android refuses an update signed with a different key. It is a public key, so debug builds are for development only. Release builds use the key named by `THEMIS_RELEASE_KEYSTORE`, `THEMIS_RELEASE_KEYSTORE_PASSWORD`, `THEMIS_RELEASE_KEY_ALIAS` and `THEMIS_RELEASE_KEY_PASSWORD` (CI secrets), and fall back to the debug key when those are unset. Devices running a debug build can only update to a debug build, and the same for release.
