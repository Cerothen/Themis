# Android agent

Kotlin device agent (Device Owner first, lower tiers as fallback). Spec: `docs/spec/device-onboarding.md`, `rules-and-time.md`, `earning.md`.

## Modules

- `domain/`: plain Kotlin, no `android.*` imports. Rules bundle model, schedule evaluation, time ledger sums, the enforcement policy, the usage meter and the override PIN guard. `./gradlew :domain:test` runs with any JDK 17+.
- `app/`: the Android app. Needs the Android SDK (compileSdk 37.2, build-tools 37); `settings.gradle.kts` skips it when no SDK is found. `./gradlew :app:assembleDebug`.

## App structure (`app/src/main/kotlin/.../agent`)

| File | What it does |
| --- | --- |
| `MainActivity.kt` | Setup (QR scan, manual entry, or the config stamped into the APK), status page, override PIN pad, admin mode |
| `ServerClient.kt` | Device API over OkHttp: enroll, challenge/token, check-in, commands, rules, WebSocket. Pins a self-signed CA by SHA-256 fingerprint |
| `DeviceKey.kt` | EC P-256 identity key in the Android Keystore |
| `AgentService.kt` | Foreground service: permanent managed-device notice, enforcement tick, check-ins (5 min screen on, 20 min off), WebSocket commands |
| `Enforcer.kt` | Tier detection, capability report, `Policy.suspendSet` via `setPackagesSuspended` as Device Owner, accessibility fallback, ledger recording |
| `BlockerAccessibilityService.kt` | Foreground-app tracking and "go home" blocking below Device Owner |
| `SelfPromotion.kt` | Wireless debugging self-promotion: port discovery (mDNS, own addresses only), pairing-code notification reply, running and checking the promotion commands |
| `LocalAdb.kt` | Client for the device's own ADB daemon (libadb-android), with its RSA key and certificate |
| `Store.kt` | Preferences plus JSON files for the rules bundle and the 30-day ledger |

Debug builds also accept the fixed admin PIN `123456` (`BuildConfig.DEV_ADMIN_PIN`) so a development tablet can be recovered if its server is lost. Release builds set it to an empty string; check with `unzip -p app-release.apk 'classes*.dex' | grep -c -a -P '\x06123456\x00'` (must print 0).

Admin mode is open until a rules bundle arrives (nothing is enforced before then); after that it needs the override PIN from the bundle (`override_pin_hash`).

Builds take their version from `-PthemisBuildTime` (CI passes the commit time) or the current UTC time.

## Signing

Debug builds (local and CI) are signed with `app/debug.keystore`, committed on purpose so every debug build can update the one before it: Android refuses an update signed with a different key. It is a public key, so debug builds are for development only. Release builds use the key named by `THEMIS_RELEASE_KEYSTORE`, `THEMIS_RELEASE_KEYSTORE_PASSWORD`, `THEMIS_RELEASE_KEY_ALIAS` and `THEMIS_RELEASE_KEY_PASSWORD` (CI secrets), and fall back to the debug key when those are unset. Tablets running a debug build can only update to a debug build, and the same for release.
