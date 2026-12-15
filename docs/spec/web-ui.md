# Web UI

Responsive React PWA built with Vite, TypeScript and Mantine. It is embedded in the server binary and uses only the public API.

## Shell

- Mantine `AppShell`: sidebar for primary navigation (collapses to a drawer on phones), header on every page with title, breadcrumb (sidebar > page > tab), context actions and the user menu.
- Dark theme by default, light theme available, choice stored per guardian. Branding (product name, logo, primary colour, radius) comes from `GET /api/v1/branding`.
- PWA: installable, offline shell, Web Push for alerts and time requests. iPhone users are told to add it to the Home Screen first, because iOS only allows push there.

## Settings tree

Every option has exactly one place, declared in `web/src/tree/appTree.ts`. A generic renderer turns the tree into routes and pages; the same data builds a search index ("where is this setting?") and a printable settings map.

```
SIDEBAR             primary navigation entry and page name
  PAGE
    SPECIAL PAGE    custom React page (dashboard, wizards, live view, reports)
    TAB             tab name / group
      CARD          card name and grouping
        SECTION     bordered group with its title on the top-left border (Mantine Fieldset)
          CONTROLS / INPUTS / INFORMATION / TABLES / CUSTOM ELEMENTS
UNSTRUCTURED        same structure, not in the sidebar (login, device capability popup, enrollment)
```

Node fields:

| Field | Meaning |
| --- | --- |
| `id` | Stable id; also the URL segment |
| `label`, `description` | Display text (i18n keys later) |
| `kind` | For items: `toggle`, `number`, `text`, `select`, `time`, `schedule`, `appPicker`, `table`, `info`, `custom` |
| `key` | Setting or resource the item binds to in the API |
| `feature` | Capability matrix feature id; renders support badges and greys out items the device can't do |
| `role` | Minimum role to see or edit |
| `component` | For `custom` items and special pages |

Forms and tables are tree-driven. Interactive views (dashboard, enrollment and WebUSB wizards, live screen view, learning reports) are hand-written special pages, so the tree stays a simple data format.

## Initial sidebar

| Sidebar | Content |
| --- | --- |
| Dashboard (special) | Right now: each child's time left (counted down between reports), state and tablet; each tablet's online dot, battery, who uses it and the app in front, updated live from `device.now` events. Requests for more time (approve with a chosen number of minutes, or deny; a toast pops up live when a child asks), Temporary windows (running ones with End now and a new end time; start one for any child: mode, hours and minutes, limit), alerts. Time banks (each child's one balance, shared by their devices, with add and remove). Children › Manage has the same panels for one child as its Temporary window and Time bank tabs |
| Children | Per child: profile, schedules, earning settings, always-allowed and always-blocked apps, daily app limits, websites (DNS filter block and allow lists), credentials, reports |
| Devices | List with status, tier, battery, last seen and app version. Open (or the name) shows the device window, with tabs that mount only while shown: Status (connection, tier, what is happening now, model, Android, battery, app version, time zone, sync times: last contact, rules fetched and revision held, last upload, last status report; Sync, Lock, Unlock screen, Update app; admin-only Screen lock (set a PIN or password, or remove the lock; Device Owner only) and Offboard and Erase), Network (DNS filter, or a WireGuard tunnel with its pasted configuration, and lockdown), Rules and pauses (unlock apps 15 min or 1 h, rules back on, who uses this tablet, override PIN on request), Apps, Capabilities, Screenshots, Live screen |
| App groups | Groups and members |
| Reports | Usage: screen time per child and day plus the top apps (today, 7 or 30 days, one child or all); Web history: most visited sites (click one to see its pages) and the latest pages with child and browser; screenshots; Learning: accuracy, skips, average time and minutes earned per child and question type (today, 7 or 30 days), plus each child's latest answers. Every report and the activity log has a CSV button that saves what is shown (client side from the same API data; cells starting with = + - @ are prefixed with ' so spreadsheets don't run them) |
| Device window › Unlock screen | Wakes the tablet and dismisses the lock screen (a tablet PIN, if set, still has to be entered) |
| Device window › Offboard / Erase tablet | Admin only, after typing the tablet's name. Offboard lifts all rules, drops Device Owner and removes the app (unattended over the tablet's own wireless debugging when the secure-settings grant succeeded and the adb pairing is still trusted, otherwise one tap on the tablet). Erase is a factory reset. The server deletes the device once it acknowledges |
| Device window › Live screen | Nothing starts until the guardian presses Connect, choosing View only or View and control (admins). Connect sends `start_live_share` (payload `control: true` for control); about one frame a second; Disconnect or closing sends `stop_live_share`. With control, a click taps, holding long-presses, dragging swipes, and Back, Home, Recent apps and Notifications buttons press those keys, all through `POST /devices/{id}/live/input` (fractions of the frame), relayed over the device WebSocket and never stored. The tablet plays them with the accessibility service (no prompt) and shows "A parent is controlling this screen". Frames live only in server memory |
| Device window › Screenshots | Take a screenshot now (silent on Android 11+ with the accessibility service; otherwise MediaProjection, which may ask the child unless setup allowed PROJECT_MEDIA), browse the last 30 days of that tablet's shots |
| Settings › Notifications | Turn Web Push on or off for this browser (service worker `push-sw.js`); iOS needs the site added to the Home Screen first |
| Add a device (special) | Download preconfigured APK, enrollment QR, guides, WebUSB wizard |
| Settings | Server, accounts, activity log (admin; searchable, newest first, "Older entries" pages back), notifications, appearance |

## Component kit

`web/src/kit/` wraps Mantine once: `KtPage`, `KtTabs`, `KtCard`, `KtSection`, `KtField` (label, help, support badge, validation), `KtTable`, `KtSupportBadge`, `KtTierBadge`, `KtCommandBlock` (code with copy button), `KtConfirm`, `KtEmpty`. Pages use the kit, not raw Mantine, so the look stays consistent. A Storybook (or Ladle) catalogue documents the kit.
