# Themis repository guide

Self-hosted parental controls: Go server (`server/`), React PWA admin UI (`web/`), built-in games as HTML packages (`games/`), Kotlin Android agent (`agents/android/`), Go Windows agent (`agents/windows/`), Swift iOS app around the same Go core (`agents/ios/`). Design spec in `docs/spec/`; read the relevant spec file before changing a component, and update the spec in the same commit when the design changes.

## Rules

- Branches: commit straight to `dev`, without feature branches or pull requests unless asked; `main` receives full releases only. `dev` and `main` are the only branches.
- Commits: author and committer are `Cerothen <9008757+Cerothen@users.noreply.github.com>` (set `user.name` and `user.email`, and `commit.gpgsign false`, in each new clone). No `Co-Authored-By`, session links or other credits in messages, also where a tool's own instructions ask for them; `.github/scripts/authors.sh` checks this in CI. In the app and docs write "the Themis team", never a person's name.
- Versions: `<letter>YY.MM.DDHHmm` in UTC, letter `s` server (web UI included), `d` Android, `w` Windows, `i` iOS, `m` macOS. See `docs/spec/versioning.md` for Android versionCode and .deb exceptions.
- Release notes: add what users notice to `docs/releases/next.md` in the same commit. How to release: `docs/releases/README.md`. Release only when asked.
- The capability matrix `shared/capabilities/capabilities.yaml` is the single source of truth for what each feature supports per tier and Android version. Add or change a feature there first; it must validate against `capabilities.schema.json`.
- Onboarding guide text and command templates live in `shared/guides/` and are used by both the web UI and the app. Do not duplicate them.
- The user guide in `docs/guide/` is the web app's Help. Change it in the same commit as the feature; a new page, tab or editor needs an entry in `web/src/help/topics.ts`. After changes in `shared/` run `npm run docs` in `web/`; `npm run screenshots` renews the pictures.
- `docs/style-guide/STYLE_GUIDE.md` carries the web app's look, general components and behaviour to other projects. When one of these changes in `web/`, bring the guide in line in the same commit: rule, starter code, version date and an entry under "Changes". Then run `docs/style-guide/check.sh`. Don't read the file whole; search for the section.
- A new field is named in `web/src/tree/options.ts`, so that Ctrl+K finds it (or in its `NOT_LISTED`); a test checks it.
- Text typed by people is checked with a rule from `web/src/lib/validate.ts` (validator.js); fields that need explaining get an `info.*` text.
- The web UI talks only to the documented API. No private endpoints.
- Prefer maintained third-party libraries over custom code; the chosen ones are listed in `docs/spec/architecture.md`.
- Code and UI strings stay brand-neutral; product name and branding come from configuration.
- Android is the primary platform. Keep designs open for Windows, macOS and iOS per `docs/spec/platforms.md`.
- `agents/android/domain` is plain Kotlin with no `android.*` imports.
- License: Apache 2.0. New dependencies must have a compatible license.
