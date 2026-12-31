<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/logo/horizontal/themis-horizontal-on-dark.svg">
    <img src="docs/brand/logo/horizontal/themis-horizontal-on-light.svg" height="110" alt="Themis">
  </picture>
</p>

<p align="center"><b>Parental controls that run on your own server.</b><br>
For Android tablets and phones and Windows computers. Nobody else sees your family's data.</p>

![The dashboard](docs/guide/images/dashboard.webp)

> **Beta.** Usable, but much of it is not yet tested on real devices. Read the [beta notes](docs/guide/beta-notes.md) first.

## What it does

- **Rules** in policies that stack and are shared between children and devices. They work offline, too.
- **Time**: schedules, daily limits, holidays, and extra time from chores or learning games (JK to grade 8).
- **Requests** for more time, an app or a finished chore, answered from your phone.
- **Devices**: apps, screenshots and live view, find, message, lock, web filter, call rules. Emergency calls always work.
- **Reports** on what you choose to collect. Children can see what that is.
- **One small program** with everything inside. English, French, German and Italian.

[What works where](docs/guide/what-works-where.md) compares Android and Windows. The iPhone and iPad app is [written but untested](agents/ios/README.md).

## Get started

1. [Install the server](docs/guide/install.md): Debian package, Docker, or a zip for other systems.
2. [Open it in a browser](docs/guide/getting-started.md): a setup goes through the first child, the rules, the apps and the first device, with example policies for little kids, middle kids and teens, or blank.
3. [Add a device](docs/guide/add-a-device.md). No factory reset needed.

Just looking? `themis demo --data-dir demo` makes up a family and `themis serve --data-dir demo` shows it (user `demo`, password `demo-demo-demo`).

> [!IMPORTANT]
> ### The apps in the releases are not signed, on purpose
>
> **Never install them straight from GitHub. Upload the Android and Windows apps from the [releases](https://github.com/Cerothen/themis/releases) to your own server, under Settings › Agents, or let the server get them under Settings › Updates, and install them on your devices from there.**
>
> Your server signs them with a private key that **only it has**. So your children's devices take apps and updates from **your server and from nobody else**, not even from us. [How signing works](docs/guide/agents.md#app-signing)

## Safe by design

- No cloud, no telemetry, no account with us. Only [a few things](docs/guide/privacy-and-security.md#where-the-data-is) reach outside, and you can turn them off.
- Devices and server prove themselves to each other, and devices check that every answer was signed by your server.
- Passkeys, authenticator apps or your own identity provider for sign-in. Each adult sees and does only what their permission groups allow.
- Secrets are encrypted, backups can be, and games run in a sandbox.
- Attack tests, CodeQL and checks for known holes in libraries run before every release.

More in [Privacy and security](docs/guide/privacy-and-security.md) and the [security design](docs/spec/security.md). Found a hole? See [SECURITY.md](SECURITY.md).

## Where to find things

| | |
| --- | --- |
| [User guide](docs/guide/index.md) | Every page and setting, also in the web app under **Help** |
| [Design spec](docs/spec/README.md) | How it works inside |
| [API](docs/guide/api.md) | Access tokens and the OpenAPI description |
| [Custom games](docs/guide/custom-games.md) | Make a game of your own |
| [Brand](docs/brand/README.md) | Logo, colours and rules |
| `server/`, `web/`, `games/` | Go server, React web app, built-in games |
| `agents/` | Apps for Android, Windows and iOS |
| `shared/`, `deploy/` | What all parts read; packages and install scripts |

`make` builds the server with everything inside, and `make test` checks it. The [Makefile](Makefile) lists the rest, and [CLAUDE.md](CLAUDE.md) has the rules for changes.

## License

[Apache License 2.0](LICENSE)

## Contributors

[@claude](https://github.com/claude)
