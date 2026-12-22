# Versioning

Every component is versioned by its build time, in UTC, with a leading letter for the component:

| Component | Letter | Example |
| --- | --- | --- |
| Device apps (Android, Windows) | `d` | `d26.12.142002` |
| Server | `s` | `s26.12.142002` |
| Web UI | `w` | `w26.12.142002` |

Format: `<letter>YY.MM.DDHHmm`. `26.12.142002` is 2026-12-14 20:02 UTC.

Components are versioned independently. The server reports its own version and the web UI version it embeds through `GET /api/v1/health`, and each device reports its app version when it checks in.

## Where the format can't be used as-is

| Place | Rule it must meet | What Themis uses |
| --- | --- | --- |
| Android `versionName` | Free text | `d26.12.142002` |
| Android `versionCode` | Integer, at most 2,100,000,000, must increase | `YYDDDHHmm` with DDD = day of year: `263482002`. `YYMMDDHHmm` would be 2,612,142,002, which is too large |
| Debian package version | Must start with a digit | `26.12.142002` (letter dropped; the package name already says which component) |
| Docker image tag | Letters, digits, `.`, `-`, `_` | `s26.12.142002`, plus `latest` for main and `dev` for the dev branch |
| Git tag | Any | `s26.12.142002` |

## Branches

- `dev`: all development work.
- `main`: full releases only. A release is a merge from `dev` to `main` and a tag per component that changed.

## CI builds

Nothing builds on a push or a pull request, to stay within the account's Actions limit. CI starts by hand: Actions > CI > Run workflow, then choose the branch and what to run (everything, checks, android, server packages). Its artifacts (`server-*`, `android-debug`, `android-release`) are deleted after 3 days. These builds use the commit time in UTC instead of the build time, so rebuilding a commit gives the same version.

The jobs run side by side and don't wait for each other: server tests, web app (types, tests, lint, browser), server packages (three groups of platforms), Android tests with lint and the debug APK, and the release APK, which takes longest. Each kind of Go build and Gradle keep their own cache.

A pushed tag `s…` runs the same workflow, signs the APK with the release key and builds the Docker image meanwhile. Only when everything passed does it publish to GitHub Releases and mark the image as `latest`.
