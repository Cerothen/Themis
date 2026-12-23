# Versions

The server and every app have a version made of a letter and the time they were built, in UTC. You can see how old one is by reading it, and the higher number is always the newer one.

`s26.12.230459` is a server built on 23 December 2026 at 04:59 UTC:

| Part | Here | Meaning |
| --- | --- | --- |
| Letter | `s` | What it is, see below |
| `26.12.` | 2026, December | Year and month |
| `23` | 23rd | Day |
| `0459` | 04:59 | Hour and minute, UTC |

## The letters

| Letter | For | Example |
| --- | --- | --- |
| `s` | The server. The web app is part of it and has no version of its own | `s26.12.230459` |
| `d` | The Android app ("d" for device) | `d26.12.230550` |
| `w` | The Windows app | `w26.12.230700` |
| `i` | The iPhone and iPad app | `i26.12.230700` |
| `m` | The macOS app, once there is one | `m26.12.230700` |

Windows apps built before 23 December 2026 start with `d`. They update to a `w` version by themselves like to any other newer one. A server from before that day doesn't accept a `w` program, so [update the server](updates.md) first.

## Where to see them

- **The server**: **Settings › Updates**, **Settings › Server** under Health, or `themis version` on the [command line](command-line.md).
- **A device**: its **Status** tab ([Devices](devices.md)).
- **Uploaded apps**: **Settings › Agents**, newest first ([Agents](agents.md)).

## Which versions work together

The server and the apps are built and updated separately, so their numbers differ. A device that is too old for the server says so on its home page and can still update; an app that needs a newer server says that too. When you update both, update the server first.

## Different spellings

| Where | Looks like | Why |
| --- | --- | --- |
| File name of the Debian package | `themis_26.12.230459_linux_amd64.deb` | Debian versions start with a digit, so there is no letter |
| Android's own version code | `263570459` | Must be one number: year, day of the year, hour and minute |
| Windows' file properties | `26.12.23.0459` | Windows wants four numbers |
| iPhone settings | `26.12.23` | Apple wants three numbers |
