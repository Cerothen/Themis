# Web UI

A React single-page app (Vite, TypeScript, Mantine), embedded in the server binary. It uses only the documented API and installs as a PWA, from the browser or with "Install app" in the account menu (`web/src/lib/install.ts`), which explains the way through the browser's own menu where the browser offers nothing. The manifest is fetched with cookies, so that it also works behind a proxy with its own sign-in. It is built for a phone first: tables turn into cards and editors fill the screen below 48em.

## Pages

`web/src/tree/appTree.tsx` declares the sidebar, pages and tabs with the permission each needs. Pages are thin; a tab renders cards and sections.

| Sidebar | Tabs |
| --- | --- |
| Dashboard | Quick actions for several children (extra time, changed rules, a message), what is left of the first setup, counts, requests to answer, waiting to reconnect. Right now: each child's device, app, time left with one bar (`KtBar`: yellow used, red none left, green frame no limit), bank and time today as numbers, a quick gift, a message, the live screen of the device in use (a choice when there are several), and which devices can be reached. Bars also under the counts and for batteries. Time left comes from a device in use, else from `access`, `leftSeconds` and `usedSeconds` of the child, which the server works out from the schedule and the ledger. `usualSeconds` is the average of the used days among the last 7 |
| Children | Children, Chores, Requests (time, apps, ticked chores) |
| Devices | One tab per system. "Add device" on Android and Windows opens on that system's way: code, preconfigured app, USB, commands, or the Windows program |
| Software | One tab per system: the library with every version, the latest in bold with a badge, a badge on the active one (asked after uploading a newer one). Selected rows go on many devices through a pop-up |
| Policies | Child, Device, Defaults. Export from the row menu; import a file or start from a template. The default policies can only be edited: they can't be made, deleted or changed in bulk, and none of their settings can be unset |
| Policy groups | Software, Hardware, Wi-Fi, Domains, Phone numbers, Schedules, Holidays, Places |
| Learning | Games (every one can be tried and downloaded), Custom games (uploads, which also replace built-in games), Game groups, Earning |
| Reports | Usage, Activity, Learning, Policy, Location. Today unless changed. Usage has a timeline (`KtTimeline`, with d3-zoom): a bar for each child and device, under it the counted time, the time the screen was on, the windows in force and each policy that applied (`rule_time`), and a table of what is in view. It opens half an hour around the first and last activity. Windows are red, orange or green by mode, each window with a shade of its own that all its parts keep (`windowColors`). It adds up several children and leaves out parts of the system unless **Show system** is on. Every table has its filters in a row above it, a dropdown for each column with categories, and pages of 10, 25, 50, 100 or 250 rows (`KtDataTable report`); totals and CSV cover all filtered rows |
| Settings | Server, Users and groups, Sign-in (administrators: OIDC and forward auth, read-only when the configuration file sets them), Notifications, Agents (newest first; the latest of each system in bold with a badge, a badge on the active one; ticked rows are deleted together, the active one can't be ticked; one upload for every system: the server reads from the file which it is for; uploading a newer one asks whether it becomes the active one), Activity log |
| Help | The documents of `docs/guide`, with contents and search. Also readable signed out |

Personal settings (language, theme, time zone, sessions, tokens, password, notifications) are under the account menu. The app wears a theme while it is pointed at in the list. Ctrl+K searches pages, options, items and the help.

**Options in the search.** `web/src/tree/options.ts` names the fields of each page tab, editor tab and the personal settings by the key of their label; policy settings and hardware features come from the registry. An option of a kind asks which item, unless only one has it. `lib/findOption.ts` then finds the field on the screen by its label (or `data-option`), scrolls to it, focuses it and marks it. A test fails when a field is neither named there nor in `NOT_LISTED`.

## First setup

`SetupCard` on the dashboard, for administrators, follows `GET /setup`. In the state `new` it opens the wizard (`SetupWizard.tsx`, loaded only then) by itself; closing it sets `started`, and the card shows what is left until `done`. The wizard asks first: with examples (`POST /setup/examples`) or blank. Steps with examples: child, time, apps, device, done; blank: apps, device, done. Where it goes on after closing is worked out from what exists, nothing else is stored. It writes with the same calls and edit locks as the editors (`entities/change.ts`). Nothing made up counts as progress: `examples` names the child and device to leave out. The window of an example device has only Status, Rules and Apps, without the footer.

## Themes

`web/src/app/themes.ts`: four in the product's own colours (Temple, Nightfall, Marble, Terracotta), then plain and coloured ones. Without a choice a person gets Temple or Nightfall, whichever fits their device's light or dark setting. The server's own colour replaces that of buttons and links in all of them.

## Branding

The look itself and its rules: [branding.md](branding.md).

Settings › Branding (`settings.server`) sets the name, short name, sign-in text, color, kind of background and three pictures (`PUT /branding`, `PUT/DELETE /branding/{logo|wordmark|background}`; `GET` needs no sign-in, because the sign-in page shows them). Stored under `branding` and `branding.<picture>` in `setting`: the logo as a 512 x 512 PNG, the wordmark as a PNG of at most 1200 x 300, the background as a JPEG of at most 2560 x 1600. A new background picture is used at once; without it the background goes back to `hill`. Without a name `branding.name` of the configuration is used. The server answers `/manifest.webmanifest` and `/app-icon` (tab and notification icon) itself, so an installed web app has the name and logo too. Devices get all of it in the bundle; the app's own label and icon belong to its package.

Signing out loads the page again, so nothing of the person who left stays in memory.

The state of a device is one word everywhere (`state` in `/live` and `/devices/{id}/status`, worked out by the server; `KtDeviceState`): awake, waking, asleep, no answer, quiet (overdue), missing (overdue and silent for a day), new. The list of devices takes it from `/live`.

## Help

The user guide in `docs/guide` (and the spec it links to) is built into the app as it is, so the help always fits the version. Documents and pictures are fetched when somebody reads them and aren't in the PWA's cache. They are in English only, and the page says so in other languages.

- **Where help is linked:** `web/src/help/topics.ts` names a document and heading for every page, tab, editor, editor tab and window. The **?** opens it in a drawer beside the work, so nothing typed is lost; with Ctrl or in a new tab it is the page `/help/…`.
- **Contents:** beside the document from 75em; on smaller screens the **Contents** button opens the same list over the page. Both are made from `docs/guide/index.md`.
- **(i):** a field gets one when `info.<field>` exists in the catalogues (four languages); policy settings take theirs from `shared/policy/settings.yaml`. It ends with a link to the page's help.
- **Reference pages** (settings, permissions, what works where, notification services, built-in games) are made from `shared/` by `npm run docs` in `web/`.
- **Pictures** are taken from the real app with made-up data by `npm run screenshots`.
- **Built-in games:** each has a section in `built-in-games.md`, and its editor, **Try** window and replay open the help there (`gameHelp`, `web/src/help/games.json`). The texts are in `web/scripts/games-help.mjs`. The numbers of different questions are in `shared/games/variety.json`; `npm run count` in `games/` estimates them again (two minutes) and `npm run docs` puts them into the page. Do both after a game got new kinds of questions or longer lists. A test wants at least 40 for every game and grade.
- **Tests** fail when a page, tab or editor has no help, a link, heading or picture is missing, a document isn't in the contents, a reference page is out of date, or an (i) text is unused.

A change to a feature changes its document in the same commit.

## Checking input

Whatever is typed freely is checked by a rule of `web/src/lib/validate.ts`, built on validator.js: addresses, domains, emails, numbers, package names, keys, headers, tunnels and so on. The error stands at the field once it is left, with what to type instead; empty required fields are only marked when saving. The server checks again and has the last word.

## Entities and editors

`defineEntity` (`web/src/entities/define.tsx`) builds a kind's list and editor from its columns and form: search and filters, create, delete with the list of what it is removed from, colour for many at once. Editors open over the page, up to eight deep, so whatever an item links to can be made while editing it.

A longer editor has tabs. The first is **General** with name, colour, note and what hardly changes; a new item opens there, a saved one on the tab after it (not on one marked `aside`, such as a policy's Triggers). A short form (holiday, chore) is one page. Tabs with the same `group` share one main tab (`KtFormTabs`): the main row then looks like folders and the open one frames its page, with its own tabs underlined in a second row. Errors and changes mark the main tab too, which opens the inner tab that has the error or was open last. A group with one tab left is shown as that tab. On a phone the frame has no sides. `KtFormState` colours a tab whose values changed. A refused save marks its tabs red, puts a text at each field and lists what to do in the notification; an error goes away when its field changes. `check` in the entity finds problems before sending; `lib/problems.ts` turns the server's field errors (location and code) into the same thing.

Rows can be dragged only where the order decides something (policies, schedules, Wi-Fi). Every other list is sorted by name when it opens, and what belongs to one link, such as a game's weight, level and time, is set in its row. The question mix has both kinds: game groups in order on top, single games by name below, and one **Link** menu that adds to either (`sections` of `KtOrderedLinks`). A linked software group shows its system, a hardware group how many features it allows and denies. A game group also has **Add all**, **Add education** (every game that isn't an arcade game) and **Remove all**, which count once saved, and two checkboxes that add new education and new arcade games automatically. The button that adds to a list is above it, so it stays in place however long the list gets; a new row comes first, or last where the order counts.

A software group's entries are picked from what the devices of that system reported (`GET /apps?os=`), by name or by package or path; anything else can be typed. A Windows program marked with * stands for its whole folder.

A window is 780 px wide. One with many tabs grows until they fit, to 1440 px at most and never to the edges (`KtFormTabs`); forms in it stay as narrow as before, tabs marked `wide` (tables, pictures, terminal) use the room, and a window that has one is at least 1040 px wide.

An editor takes the item's **edit lock**. When someone else holds it, the editor is read-only and says who and until when. When the lock runs out, the editor stops and offers to take it again. Lists show who is editing an item. Closing an editor with unsaved changes asks first, also with Escape or the browser's back button.

The **policy editor** draws its fields from `GET /settings/registry`. Each setting is unset or set, shows the support badge of the capability it needs (level and version for Android, otherwise its systems; under the name on a phone), and only appears for its systems. `group` and `short` of the registry's tabs put them into the main tabs Apps, Web and calls, Device and Platforms. A setting of type `app` picks one of the reported apps (with `role: home` only home screens) or takes a typed package name; empty means what its `none` says. Type `apps` is a list of such entries, written as in software groups. The **Home screen** tab starts with a preview (`HomePreview`) of this policy's linked software groups, with time and without; it adds apps by opening one of those groups, so there is no second list.

Its **Triggers** tab (`forms/triggers.tsx`, tree in `lib/triggers.ts`) switches between Always and Only when triggered. Blocks and triggers are dragged between the entries: every gap is a place to drop, so nothing moves about while dragging, and the nearest one is marked. The arrows go through the same places, into blocks and out of them. A sentence reads the tree back, a warning appears where "no internet" alone is enough, and a table shows from the capability matrix (`trigger.*`) where the chosen kinds work. **Find...** (`forms/nearby.tsx`) sends `find_nearby`. `KtTriggerBadge` marks such policies in the policy list and, with Active now or Waiting from `/live`, in the lists of children and devices.

**Child editor:** picture or symbol, time today and in the bank, temporary windows, grade, accessibility, policies, free-time games, sign-in, download or delete collected data.

**Device window:**

| Tab | What |
| --- | --- |
| Status | Everything the device reports, nothing to set |
| Rules | Who uses it, its policies |
| Actions | One-tap commands, pause, message, screen lock password, override PIN, stop managing, erase, force delete |
| Screen | Opens the live screen in a tab of its own; screenshots |
| Apps | Install from the library (a pick list with "New"), a store or a package manager; the software groups that are always installed; the installed apps (suspend, uninstall, on Android back up to the library, with the newest version saved there; on Windows one table with the programs of Windows' own list and of the package managers, with source and update) with those missing on top. What came of a command is a notification and an entry of the activity log |
| Files | After "Connect", which wakes the device: browse, go to a typed path, fetch, send, delete |
| Network | The device's own WireGuard tunnel |
| Logs | After "Connect": the app's log, live, with scroll-back, filter, copy all and download |

The ⋯ menu of the device list has the common ones without opening the window (`useDeviceActions`): the live screen, wake, sync, ring, stop ringing, locate, screen off, unlock, pause the rules for 15 minutes, rules back on, update the app; each only where the system has it and the person may.

**Several at once** (`together` of an entity): a dialog for the ticked rows, which the ⋯ menu offers for one row too. Devices and children have "Send a message". For children it goes to the devices they are using, by the same rule as the dashboard (`online`, and `now.childId`), asked again when it is sent; children without one are named. The dashboard's quick actions open the same dialog. On a phone the cards have the tick boxes.

The window's footer has Wake, Sync and Ring (Stop while it rings). Wake waits for the device and says how long it took, or that it did not answer. Live view has one WebSocket of its own (`/devices/{id}/live/ws`, see [api.md](api.md#live-view)) for pictures and input, so the rate is the device's. Sharing stops 30 seconds after the last picture was asked for, so a closed tab can't leave it running, and after 30 minutes without anybody touching the page, because control keeps the device's screen on. A device that sent nothing for 9 seconds is asked to start again, unless its screen is off and nobody is in control. While the status says that the device isn't connected (and no picture arrives) or that its screen is off (`now.state` `screen_off`), a note over the dimmed picture says so and what helps; once that is over the page asks the device to start again at once. The page listens to `/ws` itself for that, as it has no shell. The live screen is only ever shown at `/screen/ID`, a browser tab of its own without the shell (one for each device), opened from the Screen tab, the ⋯ menu of the device list or a child on the dashboard. It always starts with only watching; its switch "View only" (off is `?control=true` in the address) sends `start_live_share` again with the other `control`, which goes on with the same session. When control is refused (409: another account is on the device, or another person is in control) or taken over it changes to view only by itself. There `fitScreen` makes the picture as large as the window allows and puts the bar of buttons beside or below it, whichever costs the picture less, again whenever the window or the picture changes shape. With control on, a click taps, holding presses long, dragging swipes and the mouse wheel scrolls (`kind: scroll`). An unseen text box over the picture has the keyboard: text goes out as the browser composed it (`kind: text`), other keys and combinations as `kind: key`, in the order it was made, letters typed at once together. Special keys has what a browser can't pass on, such as Ctrl+Alt+Del, and a text box sends longer text at once. The speaker button switches sound on and off (`lib/liveSound.ts`); it is off whenever the page opens, greyed out with the reason where the device can't, and orange when no sound message came for 8 seconds. While in control, a button pauses the rules after a question (`pause`, see [api.md](api.md#live-view)), with the permission `devices.command`; giving up control ends the pause. The page is in control only once the server says so; switching "View only" off while somebody else is in control asks before taking over. An eye with a number shows how many watch, and who is in control on hover. Sound plays 0.2 seconds late, so that a delay leaves no gap. Pictures are drawn on a canvas that stays (`lib/liveTiles.ts`): after the first only the tiles that changed arrive, and all of a message is drawn at once, when it is decoded. `live.*` events on the web socket refresh nothing. When a part of the page can't be loaded because the server was updated since, the page loads itself again (`vite:preloadError`).

## Kit

`web/src/kit/` wraps Mantine once: `KtDataTable`, `KtEditorStack`, `KtEditorShell`, `KtFormState`, `KtConfirm` (every delete; dangerous ones ask to type something), `KtFieldset`, `KtSettingField`, `KtOrderedLinks`, `KtMap` (Leaflet), `KtSupportBadge`, `KtTierBadge`, `KtColorBadge`, `KtCommandBlock`.

## Text

Text that doesn't fit ends in "…" and shows in full under the mouse, at the keyboard's focus and on a long press (`KtFullText`, once for the whole app; it finds cut-off text by itself). Badges and symbols that explain themselves use `KtTip`. What a finger opened stays for 10 seconds or until something else is touched, and the press selects no text. English, French, German and Italian in `web/src/locales/*.json`. ESLint refuses literal text in JSX, and a test finds missing and unused keys. Setting, hardware feature and permission names come from `shared/` in English; `locales/registry/*.json` translate them by that text, and a test finds missing ones. Dates, numbers and durations go through `useFormat` (Intl, the person's time zone). API errors have codes the page translates.

## Live

One WebSocket. An event makes the page fetch what is on screen again, at most every 2 seconds, and only what it can have changed (`touches` in `web/src/app/live.ts`): the lists of policies, groups and games only after `entity.changed`, the person's own account and permissions only after a user, group, child or device changed. `lock.changed` only refreshes the lists' lock column. A lost connection is tried again after 5 seconds, then ever later up to a minute, and not while the page is in the background; after it, what is older than the connection is fetched again.

## Updating itself

The service worker keeps the app's files, so loading a page gives the old version until the worker has fetched the new one. The build writes a hash of its files into `index.html` (`web-build`, `vite.config.ts`), and the server sends the hash of its own with every API answer (`X-Web-Build`). When they differ, `web/src/lib/webUpdate.ts` has the worker fetch the new version and then loads the page again: at once if nobody has touched it, otherwise when another page is opened or after 10 quiet seconds. It waits while a window is open, something was typed on the page, or something is being saved or uploaded; meanwhile a notification offers **Update now**. The live screen is loaded again by itself only if nobody has touched it since it was opened. If the page is still the old one afterwards, it isn't loaded again for 10 minutes.

## No refused requests

Many servers stand behind something that blocks whoever makes requests that are refused (fail2ban, CrowdSec). In normal use the app must not cause any, whatever the person may do. All requests go through `web/src/api/http.ts`:

- `web/src/api/access.json` names the permissions that open each `GET`. A read the person may not make is answered in the page and never sent; below one child or device, the permissions for that one count (`itemPermissions` of `/me`). The file is made from the server's routes by `UPDATE_ACCESS=1 go test ./internal/app -run TestAccessFile`, and that test fails when it is out of date.
- A read that is refused all the same isn't repeated until the person's permissions change. Only an unreachable server is asked again by itself.
- Once a request says that nobody is signed in, only the sign-in is asked.
- After 20 quiet seconds, or when the page comes back to the front, the first read goes alone and the others follow its answer. A page of requests sent while an HTTP/3 connection opens gets `425 Too Early` from some proxies.
- After a `425` (or a `429` to a read) everything pauses for 1 second, or as long as `Retry-After` says. Then one request goes alone; if it is refused too the pause doubles, up to 30 seconds, else the rest follow. Each request is sent again at most three times, changes too after a `425`, because it means that nothing was done with them.
- An editor takes a lock only for somebody who may save.

On the server, "there is none" of something that is asked for in bulk (an app's icon, a child's saved game) is no error. `web/e2e/limited.spec.ts` opens every page, tab and editor with several sets of permissions and fails on any refusal.
