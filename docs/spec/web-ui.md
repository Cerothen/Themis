# Web UI

A React single-page app (Vite, TypeScript, Mantine), embedded in the server binary. It uses only the documented API and installs as a PWA. It is built for a phone first: tables turn into cards and editors fill the screen below 48em.

## Pages

`web/src/tree/appTree.tsx` declares the sidebar, pages and tabs with the permission each needs. Pages are thin; a tab renders cards and sections.

| Sidebar | Tabs |
| --- | --- |
| Dashboard | Getting started, counts, requests to answer, waiting to reconnect. Right now: each child's device, app, time left, time today and bank with a quick gift, and which devices can be reached |
| Children | Children, Chores, Requests (time, apps, ticked chores) |
| Devices | One tab per system. "Add device" on Android: code, preconfigured app, USB, commands |
| Policies | Child, Device, Defaults. Export from the row menu; import a file or start from a template |
| Policy groups | Software, Hardware, Wi-Fi, Domains, Phone numbers, Schedules, Holidays, Places |
| Learning | Games, Custom games, Game groups, Earning |
| Reports | Usage, Activity, Learning, Policy, Location. The last 7 days unless changed |
| Settings | Server, Users and groups, Notifications, Agents, Activity log |

Personal settings (language, theme, time zone, sessions, tokens, password, notifications) are under the account menu. Ctrl+K searches pages and items.

## Entities and editors

`defineEntity` (`web/src/entities/define.tsx`) builds a kind's list and editor from its columns and form: search and filters, create, delete with the list of what it is removed from, colour for many at once. Editors open over the page, up to three deep, so a group can be made while editing the policy that needs it. Each starts with name, colour and note.

An editor takes the item's **edit lock**. When someone else holds it, the editor is read-only and says who and until when. When the lock runs out, the editor stops and offers to take it again. Lists show who is editing an item. Closing an editor with unsaved changes asks first, also with Escape or the browser's back button.

The **policy editor** draws its fields from `GET /settings/registry`. Each setting is unset or set, shows the support badge of the capability it needs, and only appears for its systems.

**Child editor:** picture or symbol, time today and in the bank, temporary windows, grade, accessibility, policies, free-time games, sign-in, download or delete collected data.

**Device window:**

| Tab | What |
| --- | --- |
| Status | Everything the device reports, nothing to set |
| Rules | Who uses it, its policies |
| Actions | One-tap commands, pause, message, screen lock password, override PIN, stop managing, erase, force delete |
| Screen | Live view with optional control, screenshots |
| Apps | Installed apps: suspend, uninstall |
| Files | Browse, fetch, send, delete |
| Network | The device's own WireGuard tunnel |
| Logs | Only for a debug build of the app: its log, live, with scroll-back, filter, copy all and download |

Live view asks for a new frame about once a second and sharing stops 30 seconds after the last request, so a closed tab can't leave it running. With control on, a click taps, holding presses long and dragging swipes.

## Kit

`web/src/kit/` wraps Mantine once: `KtDataTable`, `KtEditorStack`, `KtEditorShell`, `KtConfirm` (every delete; dangerous ones ask to type something), `KtFieldset`, `KtSettingField`, `KtOrderedLinks`, `KtMap` (Leaflet), `KtSupportBadge`, `KtTierBadge`, `KtColorBadge`, `KtCommandBlock`.

## Text

English, French, German and Italian in `web/src/locales/*.json`. ESLint refuses literal text in JSX, and a test finds missing and unused keys. Setting, hardware feature and permission names come from `shared/` in English; `locales/registry/*.json` translate them by that text, and a test finds missing ones. Dates, numbers and durations go through `useFormat` (Intl, the person's time zone). API errors have codes the page translates.

## Live

One WebSocket. Any event makes the page fetch what is on screen again, and so does reconnecting. `lock.changed` only refreshes the lists' lock column.
