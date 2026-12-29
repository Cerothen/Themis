# UI style guide

The look, components and general behaviour of the Themis web app, written so another project can use them. It covers the shell, lists, editors, linking, help, search, languages and wording. It says nothing about what the app is for: replace the examples (`project`, `task`, `person`) with your own things.

Version **2026-12-29**, see [Changes](#changes). The current one is always at <https://raw.githubusercontent.com/Cerothen/themis/dev/docs/style-guide/STYLE_GUIDE.md>.

## Set up

**Don't read this file from start to end; it is long.** Take it apart instead. In the folder of the project:

```sh
curl -fsSO https://raw.githubusercontent.com/Cerothen/themis/dev/docs/style-guide/STYLE_GUIDE.md
sed -n '/^\/\/ setup.mjs/,/^```$/{/^```$/!p;}' STYLE_GUIDE.md > setup.mjs
node setup.mjs
```

This writes, without anybody reading or retyping it:

- **the rules** as one small file per section in `docs/ui/`. `docs/ui/README.md` is the only one that is always read.
- **the starter code** to its places, about 50 files that run as they are. A file that exists is never replaced, only listed.
- **two lines in `CLAUDE.md`** that point to `docs/ui/README.md`.

Then install the packages named in `docs/ui/14-starter-code.md`, and delete `STYLE_GUIDE.md` and `setup.mjs`.

- **An app that exists already:** `node setup.mjs --starter ui-starter` puts the code into a folder of its own. Then follow `docs/ui/13-recipes.md`, "Bringing an existing app in line".
- **A newer version of this guide:** run the same commands again, with `--starter ui-starter`. The rules are replaced, your code stays. Then do what [Changes](#changes) lists since your version. Keep rules of your own outside the numbered files.

```js
// setup.mjs: takes STYLE_GUIDE.md apart. node setup.mjs [--starter folder]
import { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';

const at = process.argv.indexOf('--starter');
const root = at > 0 ? process.argv[at + 1] : '.'; // an existing app takes its starter code from a folder
const lines = readFileSync(new URL('STYLE_GUIDE.md', import.meta.url), 'utf8').split(/\r?\n/);
const slug = (t) => t.toLowerCase().replace(/[^\p{L}\p{N} _-]/gu, '').trim().replace(/ /g, '-');
const kept = [], made = [], sections = [], home = {};
const write = (path, text, replace) => {
  if (!replace && existsSync(path)) return void kept.push(path);
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, text);
  made.push(path);
};

for (let i = 0; i < lines.length; i++) {
  const head = /^(##+) (.+)/.exec(lines[i]);
  if (head?.[1] === '##') {
    const n = /^(\d+)\. (.+)/.exec(head[2]);
    sections.push({ file: n ? `${n[1].padStart(2, '0')}-${slug(n[2])}.md` : head[2] === 'Start here' ? 'README.md' : null, text: [] });
  }
  if (head && sections.at(-1)?.file) home[slug(head[2])] = sections.at(-1).file;
  const out = sections.at(-1)?.text ?? [];
  if (!lines[i].startsWith('```')) { out.push(lines[i]); continue; }
  const end = lines.indexOf('```', i + 1), body = lines.slice(i + 1, end);
  const path = /title="([^"]+)"/.exec(lines[i])?.[1] ?? /^(?:\/\/|\/\*|<!--) ((?:src|docs)\/[\w/.-]*\w|[\w.]+\.(?:js|ts))/.exec(body[0])?.[1];
  if (path) {
    write(join(root, path), `${(lines[i] === '```md' ? body.slice(1) : body).join('\n')}\n`, false);
    out.push(`→ \`${path}\``);
  } else out.push(...lines.slice(i, end + 1));
  i = end;
}
for (const { file, text } of sections) if (file) write(join('docs/ui', file), `${text.join('\n').replace(/\]\(#([\w-]+)\)/g, (all, id) => (home[id] ? `](${home[id]}#${id})` : all)).replace(/\n-{3,}\s*$/, '').trim()}\n`, true);

const note = 'Before any UI work read docs/ui/README.md and follow it. Never read STYLE_GUIDE.md.';
if (!existsSync('CLAUDE.md') || !readFileSync('CLAUDE.md', 'utf8').includes(note)) appendFileSync('CLAUDE.md', `\n## User interface\n\n${note}\n`);
console.log(`Wrote ${made.length} files.${kept.length ? ` Kept yours: ${kept.join(', ')}` : ''}`);
```

## Start here

The rules for every UI task. They are short on purpose; open another section only when the table says so.

### 1. Plan, then build

Before the first line of code for a page, kind or feature, write a plan of about ten lines and show it: the kinds and how they link, the pages and tabs, the options, and **for each part the component that does it**. How: [Planning and reuse](#16-planning-and-reuse).

### 2. Reuse

1. Look in `docs/ui/components.md`. If something there does the job, use it.
2. If it nearly does, add a prop to it. Don't copy it.
3. If nothing does, put it together from existing parts in the page.
4. The second time the same thing is needed, move it to `src/kit/`, add its line to `components.md` and use it in both places.

### 3. Always

- Required in every app, not suggestions: the map and Ctrl+K search, linking items inside editors, Help, and four languages (en, fr, de, it).
- One list and one editor per kind. Editors open over the page and stack.
- One filled button per area. Colours, sizes and corners only from the theme.
- No text in the code: keys in all four catalogues, in the same edit.
- A new page, tab, field or kind goes on the map (`src/app/tree.tsx`) and gets its help article in the same commit.
- Same functions at 390 px. Unsaved changes and deletes ask first.
- `npx tsc --noEmit && npx eslint src && npx vitest run` pass. They check most of the above, so don't check it by reading.

### 4. Read only what the task needs

| Task | Read in `docs/ui/` |
| --- | --- |
| Any | `components.md` |
| Plan a feature or an app | [16](#16-planning-and-reuse), [13](#13-recipes) |
| Page, tab, menu, map, Ctrl+K | [5](#5-app-shell-and-navigation) |
| List or report | [7](#7-lists) |
| Editor or form | [8](#8-editors-and-forms) |
| A field that points to another item | [9](#9-linking-items) |
| Help, (i), articles | [10](#10-help) |
| Messages, confirmation, tooltips | [11](#11-feedback) |
| Texts, languages, data, access | [12](#12-behaviour-and-wording) |
| Something new to look at | [3](#3-colour), [4](#4-type-space-and-shape), [6](#6-buttons-badges-and-icons) |
| Choosing a library, starting an app | [1](#1-character), [2](#2-stack), [14](#14-starter-code) |
| Finishing | [15](#15-checklist) |

- Don't read all sections, and don't read one again that you still have.
- Don't open `src/kit/`, `src/help/` or the catalogues to learn how to use them. `components.md` has the call; `src/pages/Tasks.tsx` is the shortest complete example of a kind.
- Search for a name and read the lines around it instead of whole files. Edit lines instead of writing files anew.

## 1. Character

Warm, calm and plain. Cream pages, white-ish cards, one deep teal, very little decoration. It should feel like a well-kept household tool, not a corporate dashboard.

Six ideas carry it:

1. **Everything is a list and an editor.** Each kind of thing has one list and one editor that opens over the page. Learn one and you know them all.
2. **You never lose your place.** Editors, help and search open on top of what you were doing. Whatever an item links to can be opened or created from inside its editor.
3. **The app explains itself.** The user guide is built in: a reader with contents and search, and the matching article slides out beside any page or editor. Fields have an (i), unavailable things say why.
4. **Everything can be found.** One map holds every page, tab and option, and Ctrl+K searches all of it.
5. **Nothing is lost by accident.** Unsaved changes, deletes and the browser's back button all ask first.
6. **Phone first, same functions.** Tables turn into cards and editors fill the screen. No feature is missing on a phone.

## 2. Stack

| Job | Library |
| --- | --- |
| Build, language | Vite, TypeScript (strict), React 19 |
| Components | Mantine 9 (`@mantine/core`, `hooks`, `notifications`) |
| Tables | `mantine-datatable` 9 |
| Icons | `@tabler/icons-react`, outline style only |
| Server data | `@tanstack/react-query` |
| Routing | `@tanstack/react-router` |
| Help reader | `react-markdown`, `remark-gfm`, `rehype-slug`, `github-slugger`, `minisearch` (search) |
| Drag to reorder | `@dnd-kit/core`, `sortable`, `utilities` |
| Heading font | Outfit SemiBold (`@fontsource/outfit`, SIL Open Font License) |
| Languages | `i18next`, `react-i18next`, `eslint-plugin-i18next` |
| Text rules, installable app | `validator`, `vite-plugin-pwa` |

Wrap Mantine once in a `kit/` folder and build pages from the kit. Styling comes from the theme and Mantine's props; the whole app needs only a few small CSS files.

On another framework, keep sections 3 to 11 and rebuild the components from their descriptions.

## 3. Colour

### Main palette

| Step | Teal (`main`) | Clay (`clay`) |
| --- | --- | --- |
| 0 | `#e6f4f2` | `#fff0ea` |
| 1 | `#c8e6e1` | `#ffdccf` |
| 2 | `#9dd2ca` | `#ffbba3` |
| 3 | `#6dbab0` | `#ff9c78` |
| 4 | `#3fa196` | `#f77f52` |
| 5 | `#14827a` (filled, dark themes) | `#d8602f` |
| 6 | **`#0a6b63`** (filled, light themes) | `#b84a24` |
| 7 | `#08584f` | `#9a3c1b` |
| 8 | `#07493f` | `#7e3116` |
| 9 | `#073f3b` | `#652711` |

The accent is coral `#ff8a5c`. It is for small marks in the logo and illustrations. Never use it for text on a light ground (2.3:1).

### Themes

A theme is only a page colour, a surface colour, a scheme and a main colour. The page is slightly darker than the surface, so cards stand out without shadows. Header, sidebar, cards and windows all use the surface.

| Theme | Scheme | Page | Surface | Main |
| --- | --- | --- | --- | --- |
| **Temple** (default, light) | light | `#f8f4e9` | `#fffdf7` | main |
| **Nightfall** (default, dark) | dark | `#052522` | `#0a312e` | main |
| Marble | light | `#edf4f2` | `#ffffff` | main |
| Terracotta | light | `#faeee6` | `#fffaf6` | clay |
| Dark | dark | `#1a1b1e` | `#25262b` | main |
| Light | light | `#f8f9fa` | `#ffffff` | main |
| Midnight | dark | `#0b1020` | `#131a2e` | indigo |
| Graphite | dark | `#161616` | `#202020` | gray |
| Forest | dark | `#0f1a14` | `#16261d` | green |
| Plum | dark | `#1a1020` | `#25182d` | grape |
| Ember | dark | `#1c1210` | `#2a1b17` | orange |
| Paper | light | `#f4f1ea` | `#fffdf8` | dark |
| Sky | light | `#eef6fb` | `#ffffff` | cyan |
| Sage | light | `#eef3ee` | `#fbfdfb` | teal |
| Sand | light | `#f6f0e4` | `#fffcf5` | yellow |
| Rose | light | `#fbeff1` | `#fffafb` | pink |

- Without a choice, a person gets Temple or Nightfall, whichever fits their device's setting.
- In the theme list the whole app wears a theme while it is pointed at, and goes back when the list closes.
- Nightfall replaces Mantine's greys with teal ones (`NIGHT` in the code). Without that, dark teal pages get grey fields that look foreign.

### Meaning

Colour always means the same thing, and a word or icon always says it too.

| Colour | Means | Examples |
| --- | --- | --- |
| Main | What this page is for, what is selected | Primary button, active menu entry, changed tab |
| Green | Worked, on, healthy | "Saved" notification, online |
| Yellow | Careful, partly used, waiting | Someone else is editing, time used |
| Orange | Something needs attention | No answer, expired, low battery |
| Red | Failed, wrong, destructive | Field errors, Delete, nothing left |
| Blue | Information, resting | Neutral notes, asleep |
| Gray | New, unknown, extra detail | Hints in badges |

Use Mantine's variables (`--mantine-color-error`, `--mantine-color-default-border`, `--mantine-color-dimmed`, `--mantine-primary-color-light`) and the theme's `--app-page`. A hex value in a component is a mistake, except for a colour that a person picked.

### Colours people pick

Items can have a colour, shown as a 10 px dot before the name and nowhere loud. Offer swatches instead of a free picker:

`#e03131` `#f08c00` `#fab005` `#2f9e44` `#12b886` `#1c7ed6` `#4263eb` `#7048e8` `#ae3ec9` `#d6336c` `#495057`

On a badge filled with such a colour, choose black or white text by contrast.

### Changing the hue for the new project

To keep the feel with another colour, change `main` (ten steps, light to dark), `NIGHT`, and the page and surface of the first two themes. Keep the page a pale warm tint in light and a very dark shade of the main colour in dark. Nothing else has colours of its own.

## 4. Type, space and shape

| Element | Setting |
| --- | --- |
| Headings, window titles | Outfit 600 |
| Everything else | System font: `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif` |
| Page title | `Title order={2}` |
| Window title | `Title order={4}` |
| Card title | `Title order={5}`, `mb="xs"` |
| Body, table, form text | `size="sm"` (14 px) |
| Hints, details, captions | `size="xs"` (12 px), `c="dimmed"` |
| Button labels | weight 600 |
| Names of things in cards | weight 600 |
| Field labels | weight 500 |

**Space** uses Mantine's scale: `xs` 10, `sm` 12, `md` 16, `lg` 20, `xl` 32 px.

- Between cards and sections: `md` (the default of `Stack`).
- Inside a form: `sm`. Between buttons and chips in a row: `xs`.
- A label and its value lines in a card: 4 to 6 px.
- Page padding `md`, card padding `md`, cards in a phone list `sm`, sign-in card `xl`.

**Shape**

- Corners: 10 px on controls, 16 px on cards and windows.
- Cards have a 1 px border and no shadow. Only things that float (menus, popovers, windows, the sign-in card) have one.
- No gradients, no full-page pictures behind work. A background illustration belongs only behind pages with almost nothing on them, such as sign-in.
- Leave out decoration that says nothing. Whitespace and borders do the grouping.

**Widths**

| What | Width |
| --- | --- |
| Editor window | 780 px; up to 1440 px if it has many tabs; at least 1040 px with a wide table inside |
| Forms inside a wide window | stay at 716 px |
| Sign-in card | 400 px |
| Help text | 860 px at most |
| Tooltip / (i) bubble | 320 px at most / 300 px |

**Breakpoints:** below 48em (768 px) the menu becomes a burger and editors fill the screen. Below 62em (992 px) tables become cards.

## 5. App shell and navigation

```
┌──────────────────────────────────────────────────────────┐
│ logo + name      Page › Tab                    🔍  (A)   │ 52 px
├────────────┬─────────────────────────────────────────────┤
│ Dashboard  │ Page title                          ? Help  │
│ Projects   │ Tab  Tab  Tab                               │
│ RULES      │ ┌─────────────────────────────────────────┐ │
│ Templates  │ │ cards, or one table                     │ │
│ Settings   │ └─────────────────────────────────────────┘ │
│ Help       │                                             │
└────────────┴─────────────────────────────────────────────┘
   230 px
```

- **Three levels only:** sidebar page, tab, card. Anything deeper is an editor window.
- **One map declares it all**, see [The map](#the-map).
- **Sidebar:** groups of pages, some with a small uppercase dimmed heading. Icon 18 px, active entry tinted, corners 10 px. Order: daily work first, rules and setup next, reports, settings and help last.
- **Header:** logo and name (hidden on phones), breadcrumbs, then search and the account menu. Nothing else.
- **Account menu:** the person's initial. Leads to personal settings (name, language, theme, time zone, notifications, password, sessions), "Install app" and "Sign out".
- **Every tab has an address** (`/page/tab`). A link such as `?open=project:ID` opens that item's editor, for use in notifications.
- **What a person may not see isn't shown.** Hide pages, tabs and buttons they have no permission for instead of disabling them.
- **Browser title:** tab, page, app name, joined with " · ".

### The map

One file, `src/app/tree.tsx`, names everything a person can reach: **sidebar group › page › tab › option**, and for each kind of item the **options in its editor**. Each entry has a label key and the permission it needs.

- Sidebar, tabs, breadcrumbs, browser title and the palette are all made from this map. Nothing is listed a second time.
- An **option** is one setting or field. `<Option id="language">` marks its place on the page. A test fails if an option is on a page but not on the map, or the other way round.
- A new page, tab, setting or field goes on the map in the same commit.

### Search and commands (Ctrl+K)

The magnifier in the header and Ctrl+K (⌘K) open one box that finds everything on the map. On a phone the magnifier is the way in, so it is always in the header.

| It finds | Shown as | Enter does |
| --- | --- | --- |
| Pages and tabs | *Personal*, below it *Settings* | Goes there |
| Options on a page | *Theme*, below it *Settings › Personal* | Goes there, scrolls to the option, puts the focus in it and lights it up for a moment |
| Options in an editor | *Color*, below it *In each of: Projects* | Asks **In which one?**, then opens that item's editor at the option |
| Items by name | *Garden plan*, below it *Projects* | Opens its editor over the current page |
| Commands | *New project* with a plus | Opens a new editor |
| Help | *Tasks*, below it *Help › Projects* | Slides out the article at that heading |

- Names that start with the text come first, then names with a word that does, then the rest. The (i) text of an option is searched too, so "dot" finds *Color*. Accents and capitals don't matter.
- With nothing typed it lists the pages and the commands.
- Up, down and Enter work, and so do clicks. Escape closes it.
- It works in the person's language and shows only what they may open.
- Wrong: a search that covers only the current list, only page names, or that ends on a page where the person has to look for the option again.

**Dashboard**, top to bottom: warnings that need action, quick actions, count tiles that open their page, getting started (only while the app is empty), what waits for an answer (only if there is something), what is going on right now. A card without content isn't shown.

## 6. Buttons, badges and icons

| Kind | Mantine | Use for |
| --- | --- | --- |
| Filled | `<Button>` | The one thing this page or window is for: New…, Save, Approve |
| Tonal | `variant="light"` | Other useful actions: Open, Edit, Add row, bulk actions |
| Outlined | `variant="default"` | The way out or the neutral choice: Cancel, Deny |
| Text | `variant="subtle"` | Quiet actions on cards, Help, Clear |
| Danger | `color="red"` | Filled in a confirmation, `light` or `subtle` elsewhere |

- One filled button per area. If two compete, one of them is tonal.
- Sizes: normal at the top of a page and in window footers, `compact-sm` in tables and rows, `compact-xs` on cards.
- An icon on the left (14 or 16 px) helps on *New* and on row actions. *Save* and *Cancel* have none.
- Icon-only buttons are `ActionIcon variant="subtle"` with an `aria-label`. Use them only for well-known signs: close, back, search, more (⋮), help, remove, up, down.
- Icon sizes: 14 in small buttons and menus, 16 in buttons and rows, 18 in the sidebar and header.
- A button that is working shows `loading`. A button that can't work now is disabled, and its `title` or a line below says why.

**Badges** state a condition: `variant="light"` in a colour from [Meaning](#meaning). One word if possible. If the word needs explaining, the badge has a tooltip. Use gray, `size="sm"`, `tt="none"` for small facts such as a type.

**Bars:** an 8 px bar under a number shows a share of a whole. It always has the same fact in words, as text or label. Don't use charts where a number with a bar does the job.

## 7. Lists

All lists use one table component (`DataTable` in section 14).

**On a wide screen**

- Border, rounded corners, stripes and hover. First and last columns stay in place when scrolling sideways.
- First column: colour dot and name. Then what tells items apart, then **Used by** (a count that opens a list of where), then **Updated**.
- Sorted by name at first. Every header sorts.
- Filters sit in the column headers: free text, or a pick list of the values that occur. Active filters appear above as badges that can be removed, with **Clear all**.
- A click anywhere on the row opens it. The last column has a tonal **Edit** (or **Open** for people who may only look) and a ⋮ menu. Delete is the menu's last entry, in red.
- Ticking rows shows a bar with the count, bulk actions, a red **Delete** and **Clear selection**.
- **New project** is top right, above the table. Extras such as Import are top left.

**On a small screen** each row is a card: name in bold, up to a few `Label: value` lines, a badge and the actions on the right. Each column says what it becomes: title, badge, line, or nothing. Filters and tick boxes stay.

**Report tables** differ: filters in a labelled row above the table, pages of 10, 25, 50, 100 or 250 rows (25 at first, the choice is remembered), a row of totals, and a **CSV** button. Totals and CSV cover all filtered rows, not just the page. No tick boxes.

**Empty:** the logo, small and faded, with "Nothing here yet." below. **Loading:** a small loader in the same place, never the empty text.

## 8. Editors and forms

### The window

- Opens over the page, 80vh high (the full screen on a phone). Header and footer stay; only the middle scrolls.
- **Header:** back arrow if it lies on another editor, the path of open editors, the title (the item's name), help, close.
- **Footer:** extra actions on the left, **Cancel** and **Save** on the right. Save is disabled until something changed.
- A click outside doesn't close it. Escape, ✕, Cancel and the browser's back button do, and all of them ask when there are unsaved changes.
- Editors stack, up to eight deep. Each has an entry in the browser's history, so Back closes the top one.

### Tabs

- A short form is one page. A longer one has tabs; the first is **General** with name, colour, note and what hardly changes.
- A new item opens on General. A saved item opens on the tab after it, because that is what people come back for.
- A tab with unsaved changes is tinted in the main colour. A tab with an error is red with an icon. Both also say so to screen readers.
- Too many tabs: put related ones behind one main tab, which shows a second, underlined row inside. Tab rows scroll sideways and never wrap.

### Fields

- Label above, then the field, then the hint, then the error. A hint above the field would push it out of line with its neighbours.
- Two columns from 48em (`SimpleGrid cols={{ base: 1, sm: 2 }}`), one below.
- Group related fields in a `Fieldset` with its title on the border.
- **(i)** after a label opens a bubble with one or two sentences and a link to the help. Give one to every field whose effect isn't obvious. Hints that matter before typing are shown all the time.
- Choose the control by the question:

| Question | Control |
| --- | --- |
| On or off, takes effect as a setting | `Switch` |
| Part of a form, or several of many | `Checkbox` |
| 2 to 4 short choices | `SegmentedControl` |
| More choices | `Select`, searchable |
| Which of these people or things, on a dashboard | `Chip` |
| A number | `NumberInput` with its unit as suffix; for percentages a slider beside it |
| One existing item | `PickLink`, see [section 9](#9-linking-items) |
| Several existing items | `LinkList`, see [section 9](#9-linking-items) |

- **A setting that can be left to a default** has `Unset | Set` beside its name. While unset, the field is greyed out and a line says which value applies.

### Checking

1. While typing, nothing is marked.
2. On leaving a field, what is wrong shows at that field. Empty required fields are not marked yet.
3. On Save, everything is checked. The window goes to the first tab with an error, and a red notification titled "Not saved yet" lists up to five things to do.
4. An error goes away as soon as its field changes.
5. The server checks again. Its field errors (path and code) appear at the same fields in the same way.

Error text says what to do: "Enter an email address such as name@example.com."

### Two people at once (optional)

An editor takes a lock. If somebody else has it, the form is read-only with a yellow note: "Alex is editing this until 14:20. You can read it but not change it." If your own lock runs out, an orange note offers to take it again. Lists show who is editing.

## 9. Linking items

Items refer to each other: a project has tasks, a task has a person. **A person can open, create and link any of them without leaving the editor they are in.** Editors lie on top of each other, and closing one brings back the one below exactly as it was, with everything typed so far.

```
Projects (page)
└─ Editor: Garden plan                       tab, half-filled form
   └─ Link ▾ › Create new…  → Editor: New task           on top
      └─ Person: + New      → Editor: New person         on top
         Save → person is saved, window closes, and is chosen in the task
      Save → task is saved, window closes, and is linked in the project
   Garden plan is as it was, plus the new task. Not saved until its own Save.
```

### What must happen

1. **Open in place.** A click on a linked item's name opens that item's normal editor on top. It is the same editor as from its own list, never a smaller copy.
2. **Create in place.** Everywhere an item can be linked, a new one can be made. After Save it is linked by itself.
3. **Return exactly.** The editor below stays mounted. Its values, tab and scroll position don't change.
4. **Each editor saves only itself.** Saving the task doesn't save the project. The new link is an unsaved change of the project.
5. **Show the way.** From the second editor on, the header has a back arrow and the path: `Garden plan › Plant trees › Sam`.
6. **Any depth.** Any editor can open any other, up to eight. Back, Escape, Cancel and ✕ close one level and ask first if it has unsaved changes.

### The three link controls

| Control | For | Looks like |
| --- | --- | --- |
| `PickLink` | one item | Select, then a pencil that opens the chosen item, then a tonal **+ New** |
| `LinkList` | several items | **+ Link ▾** above the rows. Its menu lists what isn't linked yet and ends with a line and **+ Create new…** |
| `UsedBy` | the other direction | A count in a list's *Used by* column. A click lists the items that use this one, grouped by kind; each opens |

**A row of a `LinkList`** is a bordered box: drag handle, position number, colour dot, name (opens the item), a hint, further fields of the link, up, down, remove.

- Handle, number and arrows are there only if the order matters. Otherwise the rows are sorted by name.
- Dragging works by mouse, touch (after 180 ms) and keyboard, and the arrows do the same.
- **+ Link ▾** stays above the rows, so it doesn't move away as the list grows. With more than 8 choices its menu has a search box.
- ✕ removes the link, not the item, so it doesn't ask. Deleting an item happens in its own list and says what it is removed from.
- Without permission to make an item, *Create new…* and *+ New* aren't shown.

### Not like this

| Wrong | Right |
| --- | --- |
| A link that goes to another page | Opens the editor on top |
| "Go to Tasks and create one first" | *Create new…* in the menu |
| A small extra form for new items inside the parent | The item's normal editor |
| A multi-select with chips for linked items | `LinkList`, whose rows can be opened |
| Replacing the window's content with the other item | A new window on top, the old one kept |
| An expanding tree or accordion of nested forms | Stacked editors |
| Copying the linked item's fields into the parent | One item, linked by id |

## 10. Help

The app contains its own user guide. It is a set of Markdown files in the repository, written with the features, and people read it in two places: as a **reader** with its own page, and as **articles that slide out** beside what they are doing.

### Where it shows

| Place | What the person sees |
| --- | --- |
| **Sidebar › Help** | The reader, a page like any other. Last entry of the menu, question-mark icon |
| **Every page and tab** | **? Help** at the right of the title. The article about this tab slides out from the right |
| **Every editor and larger window** | **?** beside the ✕. The article about this editor, or its open tab, slides out over it |
| **Fields** | **(i)** after the label: one or two sentences, then **More in the help**, which slides out the article |
| **Search (Ctrl+K)** | Sections of the guide, after pages and items |
| **Sign-in** | **?** as well. The guide can be read signed out |

### The reader

```
┌ ← Back   🔍 Search the help ───────────────────────────────────────┐
│ FIRST STEPS          # Projects                       ON THIS PAGE │
│  Getting started     A project holds tasks in the     Create one   │
│ EVERY DAY            order they are done.             Tasks        │
│ ▌Projects            ## Create one                    Who sees it  │
│  People              1. Open **Projects** …                        │
└──── 230 px ──────────── up to 860 px ───────────────── 200 px ─────┘
```

- **Left: the bookmarks.** All articles in groups with small uppercase headings, the open one tinted. It stays in place while the text scrolls. It is made from the headings and links of `index.md`, so there is no second list to maintain.
- **Middle: the article**, set by Mantine's `Typography`: striped tables with a border, code blocks, notes and pictures.
- **Right: "On this page"**, the headings of the article, if there are more than two.
- **Search** goes through all text and shows hits as *Article › Section* with the first words. A hit opens at its heading.
- **On a phone**, and on every screen below 75em (1200 px), there is no room for the left column. A **Contents** button at the top then opens the same bookmark list in a drawer from the left, with the open article marked. Choosing one closes the drawer and shows the article from its start. The button must not just lead to the start page of the help.
- Below 88em (1408 px) the right column goes away.
- Every article and heading has an address: `/help/projects#tasks`.

### The slide-out

- A drawer from the right, `size="lg"`, over the page or editor with a light shade. The work below stays as it is and nothing typed is lost.
- It opens at the heading about what the person is doing, not at the top of the guide.
- Links between articles stay inside the drawer, with a back arrow. **New tab** opens the same place in the reader.
- Escape closes the drawer only, not the editor under it. Ctrl+click on any **?** opens the reader in a tab.

### Which article belongs where

One file, `src/help/topics.ts`, names an article and heading for every page tab, editor and editor tab. A test fails if one is missing, a link or heading is dead, or an article isn't in the contents. So help can't be forgotten when something is added.

### Writing articles

- One article per page or subject in `docs/guide/`, named after it: `projects.md`. `index.md` is the contents.
- Start with one or two sentences that say what the thing is for. Then a heading per tab or task, because those are the places the **?** opens.
- Use numbered steps for tasks, a table for choices, **bold** for words on the screen. Link to other articles instead of repeating them.
- `> **Example:** …` becomes a blue note and `> **Warning:** …` an orange one.
- Pictures are real screenshots of the app with made-up data, in `docs/guide/images/`. A click enlarges them.
- Change the article in the same commit as the feature.

### Not like this

| Wrong | Right |
| --- | --- |
| A link to a README, wiki or website | The guide inside the app |
| One long help page or FAQ | An article per subject, with contents and search |
| Raw or unstyled Markdown | Rendered with the app's own type, tables and notes |
| Help that leaves the page or editor | The drawer over it |
| The **?** opens the start of the help | It opens at the heading about this tab |
| **Contents** on a phone that goes to a start page | It opens the bookmark list |
| Only tooltips | (i) for one field, articles for how things work |
| Help texts written into components | Markdown files, linked from `topics.ts` |

## 11. Feedback

| What happened | Show |
| --- | --- |
| Saved, done | Green notification top right, one word: "Saved" |
| An action failed | Red notification with the reason |
| Failed or refused fields | At the fields, and the list in a notification for 10 seconds |
| A state that lasts | `Alert` in the page or window, coloured by meaning, with the button that fixes it |
| Needs a decision | Confirmation window |
| Long work | `loading` on the button, then the result as a notification |

**Confirmation:** a small centred window.

- The title is the question with the number and kind: "Delete 2 projects?"
- The body names the items. If other things are affected, list them under "It will be removed from".
- The button repeats the verb ("Delete", not "OK"), red if it destroys something.
- For what can't be undone at all, the person types a given word or the item's name first.
- Ask only for deletes, lost work and actions with a wide effect. Everything else just happens.

**Tooltips** open under the mouse, on keyboard focus and by touch, where they stay for 10 seconds or until something else is touched. Text that ends in "…" always shows in full the same way.

**Motion** is rare: loaders, and the waiting logo while the app starts or connects. Stop all of it under `prefers-reduced-motion`.

**Layers** (`z-index`): editors 300 and up in steps of 10, search 500, help drawer 900, confirmation 1000, menus and tooltips 1100, notifications 1200. Escape closes only the top one.

## 12. Behaviour and wording

**Data**

- Pages update by themselves. One WebSocket tells the app that something changed, and it fetches what is on screen again, at most every 2 seconds. Without a WebSocket, fetch again when the window gets focus.
- Show the last known data while fetching. No full-page spinners after the first load.
- Choices about how a table looks are kept in the browser; personal settings are kept on the server.
- Dates, numbers and durations go through one formatter that uses the person's language and time zone. Recent times are relative ("3 minutes ago"), older ones a date.
- The app can be installed. After an update it reloads by itself when nobody is in the middle of something; otherwise a notification offers **Update now**.

**Wording**

- Sentence case everywhere: "New project", not "New Project".
- Short, plain sentences to "you". No exclamation marks, no "Oops", no "please".
- Buttons are verbs: Open, Edit, Save, Approve. Use the same word for the same thing on every page.
- Hints say what a setting does, then its limit: "Shown as a dot beside the name wherever this is listed. It changes nothing else."
- Empty and refused states say what to do next.
- Never show codes, ids or a raw server message if a sentence is known.

### Languages

The app speaks **English, French, German and Italian from the first commit**. Adding languages later means touching every file, so it isn't put off.

- **No text in the code.** Every visible word is a key in `src/locales/en.json`, `fr.json`, `de.json` and `it.json`. That includes labels, hints, (i) texts, errors, notifications, `aria-label`s, titles and the names in the map. ESLint refuses text in JSX.
- **All four in the same commit.** A test fails if a key is missing in a language, isn't used, or has other placeholders than in English.
- **Whole sentences, never glued together.** `New {{what}}` can't work: it is *Neues* Projekt, *Neue* Aufgabe. Each kind has its own texts: `kind.project.new`, `kind.task.new`.
- **Counts** use `_one` and `_other`: `Delete {{count}} project?`, `Delete {{count}} projects?`.
- **Dates, numbers and times** go only through `useFormat` (`Intl`), never through string operations.
- **Errors** are codes. The server sends `email`, the app shows `err.email` in the person's language. Data that people typed is never translated.
- **Choosing:** the browser's language at first, English if it is none of the four. In personal settings a person picks another. It changes at once, is kept with their account, and sets `<html lang>`.
- **Loading:** English is in the app; the others are fetched when they are used.
- **Room:** German and French are often a third longer. No fixed widths on things with text, rows of buttons may wrap, and pages are looked at in German on a phone.
- **Tone:** polite and plain: *vous* in French, *Sie* in German, *tu* in Italian. One word per thing, the same everywhere.
- **Help articles** are in English. In the other languages the reader says so in a line at the top, in that language. Their (i) texts are translated.

**Accessibility**

- Everything works by keyboard. Dragging always has up and down buttons.
- Icon buttons have an `aria-label`; bars and coloured dots have words or are hidden from screen readers.
- Touch targets in lists come with a menu, so nothing depends on hover.
- One known weak spot: Mantine's dimmed grey on the cream surface is about 3.0 to 3.3:1, below the 4.5:1 that WCAG asks for. The starter CSS darkens it a little. This differs from the original on purpose.

## 13. Recipes

**List page.** `Stack` › row with extras left and *New* right › table. No card around the table.

**Settings page.** One card per topic, or one card with fieldsets. A dimmed sentence at the top says what the page is for. *Save* is at the bottom right of the card and disabled until something changed.

**Report page.** Row with who and from/to dates (the last 7 days at first) › fieldset per table › report table.

**Status card.** Name with colour dot, one tonal action at the top right, then lines with the label dimmed on the left and the value on the right, bars where a share matters, and a row of `compact-xs` text buttons at the bottom.

**Waiting for an answer.** One card, one line per request with its facts joined by " · ", *Approve* filled and *Deny* outlined at the end. One press answers it.

**Sign-in.** Illustration or plain page, a 400 px card in the middle with logo, name, title and fields. Errors in a red `Alert` above the fields.

**First run.** While there is nothing, the dashboard shows three numbered steps, each with an *Open* button.

**A new kind of thing**

1. Copy `src/pages/Tasks.tsx`, about 35 lines. It uses `ItemList` and `useDraft`, so only what is special about the kind is left to write.
2. Give it columns, a form (or tabs), its checks, and its `kind.*` texts in all four languages.
3. Register its editor with `registerEditor`, so every other editor can open and create it.
4. Put its list, its kind and the options of its editor on the map, with a *Used by* column in the list.
5. Link it: `PickLink` or `LinkList` in each editor that refers to it.
6. Write its article in `docs/guide/`, add it to `index.md`, and name it in `topics.ts` for its page and editor.
7. Give unclear fields an (i).

### Bringing an existing app in line

For an app that lacks some of the required features. Do it in this order, one commit each:

1. **Languages.** Copy `i18n.ts`, its test, `eslint.config.js` and `format.ts`. Move every text into the four catalogues until ESLint and the test pass. First, because all later steps add text.
2. **Editor stack.** Copy `kit/EditorStack.tsx`, put it around the pages, and move every create and edit form into an editor registered by kind. Remove separate edit pages and inline create forms.
3. **Links.** Copy `kit/Links.tsx`. Find every field that holds the id of another item and replace it with `PickLink` or `LinkList`. Add *Used by*.
4. **Reader.** Copy `src/help/`, add the routes and the Help entry of the sidebar. Turn existing documentation into articles in `docs/guide/` with an `index.md`.
5. **Slide-out.** Put `HelpProvider` around the app, **? Help** on every page title and **?** in every editor header. Fill `topics.ts` and add the test.
6. **(i).** Go through the forms and explain each field whose effect isn't obvious.
7. **Map and palette.** Put every page, tab, option and kind into `tree.tsx`, wrap each setting and field in `<Option>`, and add `Palette.tsx` and the test.

Take the files from the starter folder, change only their imports, and delete the folder at the end. When the same form or table exists several times, replace all of them by the kit's in one go. Then check the list in [section 15](#15-checklist).

## 14. Starter code

These files work together as they are. Search, linking, help and languages are complete. The sign-out entry is a placeholder, permissions are a stub in `tree.tsx`, and the example keeps its data in memory.

```sh
npm init -y && npm pkg set type=module
npm i react react-dom @mantine/core @mantine/hooks @mantine/notifications mantine-datatable \
  @tabler/icons-react @fontsource/outfit @tanstack/react-query @tanstack/react-router \
  @dnd-kit/core @dnd-kit/sortable @dnd-kit/utilities \
  react-markdown remark-gfm rehype-slug github-slugger minisearch i18next react-i18next
npm i -D vite vitest jsdom eslint typescript-eslint eslint-plugin-i18next typescript @vitejs/plugin-react @types/react @types/react-dom
```

### Project files

```html title="index.html"
<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>My app</title>
  </head>
  <body><div id="root"></div><script type="module" src="/src/main.tsx"></script></body>
</html>
```

```json title="tsconfig.json"
{
  "compilerOptions": {
    "target": "ES2022",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noFallthroughCasesInSwitch": true,
    "skipLibCheck": true,
    "isolatedModules": true,
    "resolveJsonModule": true,
    "noEmit": true,
    "types": ["vite/client"]
  },
  "include": ["src"]
}
```

```ts
// vite.config.ts
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

export default defineConfig({ plugins: [react()], test: { environment: 'jsdom' } });
```

### Theme

```ts
// src/app/themes.ts
import { Button, Card, createTheme, InputWrapper, Modal, NavLink, Popover, Tooltip, type MantineColorsTuple } from '@mantine/core';

export interface ThemeDef { id: string; name: string; scheme: 'light' | 'dark'; primary: string; page: string; surface: string }

const own: Record<'main' | 'clay', MantineColorsTuple> = {
  main: ['#e6f4f2', '#c8e6e1', '#9dd2ca', '#6dbab0', '#3fa196', '#14827a', '#0a6b63', '#08584f', '#07493f', '#073f3b'],
  clay: ['#fff0ea', '#ffdccf', '#ffbba3', '#ff9c78', '#f77f52', '#d8602f', '#b84a24', '#9a3c1b', '#7e3116', '#652711'],
};
/** Greys of the dark theme in the main hue: text, borders, fields and cards. */
const NIGHT: MantineColorsTuple = ['#e3efec', '#c6d9d5', '#96b2ad', '#6f8f8a', '#1f514c', '#174641', '#0f3a36', '#0a312e', '#062824', '#041d1a'];

/** The first is the light default, the second the dark one. Add more from section 3. */
export const THEMES: ThemeDef[] = [
  { id: 'temple', name: 'Temple', scheme: 'light', primary: 'main', page: '#f8f4e9', surface: '#fffdf7' },
  { id: 'nightfall', name: 'Nightfall', scheme: 'dark', primary: 'main', page: '#052522', surface: '#0a312e' },
  { id: 'marble', name: 'Marble', scheme: 'light', primary: 'main', page: '#edf4f2', surface: '#ffffff' },
  { id: 'terracotta', name: 'Terracotta', scheme: 'light', primary: 'clay', page: '#faeee6', surface: '#fffaf6' },
];
export const themeById = (id: string | undefined, dark: boolean) => THEMES.find((t) => t.id === id) ?? THEMES[dark ? 1 : 0];

const SYSTEM = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
const HEADING = `"Outfit", ${SYSTEM}`;
/** Windows go up to 1000. Lists, menus and hints open from them, so they lie above. */
export const ABOVE_WINDOWS = 1100;
export const PALETTE = ['#e03131', '#f08c00', '#fab005', '#2f9e44', '#12b886', '#1c7ed6', '#4263eb', '#7048e8', '#ae3ec9', '#d6336c', '#495057'];

export const mantineTheme = (t: ThemeDef) => createTheme({
  colors: t.id === 'nightfall' ? { ...own, dark: NIGHT } : own,
  primaryColor: t.primary,
  ...(t.primary in own ? { primaryShade: { light: 6, dark: 5 } as const } : {}),
  defaultRadius: 'md',
  radius: { md: '10px', lg: '16px' },
  fontFamily: SYSTEM,
  headings: { fontFamily: HEADING, fontWeight: '600' },
  components: {
    Button: Button.extend({ styles: { label: { fontWeight: 600 } } }),
    Card: Card.extend({ defaultProps: { radius: 'lg' } }),
    Modal: Modal.extend({ defaultProps: { radius: 'lg' }, styles: { title: { fontFamily: HEADING, fontWeight: 600 } } }),
    NavLink: NavLink.extend({ styles: { root: { borderRadius: 'var(--mantine-radius-md)' } } }),
    InputWrapper: InputWrapper.extend({ defaultProps: { inputWrapperOrder: ['label', 'input', 'description', 'error'] } }),
    Popover: Popover.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }), // selects, menus and date pickers too
    Tooltip: Tooltip.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }),
  },
});

/** Mantine paints cards, header, sidebar and windows with --mantine-color-body. */
export function applyThemeVars(t: ThemeDef, root = document.documentElement) {
  root.style.setProperty('--mantine-color-body', t.surface);
  root.style.setProperty('--app-page', t.page);
  // Mantine's tonal colours are nearly black for a colour this deep on a dark ground.
  const tint = t.scheme === 'dark' ? { '': 'rgba(63, 161, 150, .2)', '-hover': 'rgba(63, 161, 150, .3)', '-color': own.main[1] } : { '': '', '-hover': '', '-color': '' };
  for (const [k, v] of Object.entries(tint)) root.style.setProperty(`--mantine-color-main-light${k}`, v);
}
```

### Global CSS

```css
/* src/app.css */
:root[data-mantine-color-scheme='light'] { --mantine-color-dimmed: #666d75; }

/* Fields and buttons in one row start at the same height, whether or not they have a label. */
.ui-row { --ui-label: calc(var(--mantine-font-size-md) * var(--mantine-line-height)); }
.ui-row:has(.mantine-InputWrapper-label) > :not(:has(.mantine-InputWrapper-label)) { margin-top: var(--ui-label); }

/* Help articles. The margins keep a heading clear of the header when a link jumps to it. */
.ui-help { max-width: 860px; scroll-margin-top: 80px; }
.ui-help :is(h1, h2, h3, h4, h5) { scroll-margin-top: 72px; }
.ui-help h1 { margin-top: 0; }
.ui-help :is(td, th) { vertical-align: top; }
.ui-help-note p:last-child { margin-bottom: 0; }
.ui-help-picture { display: block; margin: 0 0 var(--mantine-spacing-md); padding: 0; border: 0; background: none; cursor: zoom-in; max-width: 100%; }
.ui-help-picture img { display: block; max-width: 100%; max-height: 520px; margin: 0; border: 1px solid var(--mantine-color-default-border); border-radius: 6px; }

/* An option that was looked for. */
[data-option] { border-radius: var(--mantine-radius-md); transition: box-shadow .4s, background .4s; }
[data-option][data-found] { background: var(--mantine-primary-color-light); box-shadow: 0 0 0 6px var(--mantine-primary-color-light); }

/* The (i) sits in the label. */
.ui-info { vertical-align: middle; margin-inline-start: 4px; margin-top: -2px; }

/* The colour of a ticked row must not cover the text of the pinned cells. */
.mantine-datatable tr[data-selected] td[data-pinned]::before,
.mantine-datatable tr[data-selected] .mantine-datatable-row-selector-cell::before { z-index: -1; }

@media (prefers-reduced-motion: reduce) {
  *, ::before, ::after { animation-duration: .01ms !important; animation-iteration-count: 1 !important; transition-duration: .01ms !important; }
}
```

### Start

```tsx
// src/main.tsx
import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import '@fontsource/outfit/600.css';
import './app.css';
import { MantineProvider } from '@mantine/core';
import { useLocalStorage, useMediaQuery } from '@mantine/hooks';
import { Notifications } from '@mantine/notifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { useEffect, useMemo } from 'react';
import { createRoot } from 'react-dom/client';
import { router } from './app/router';
import { ABOVE_WINDOWS, applyThemeVars, mantineTheme, themeById } from './app/themes';
import { HelpProvider } from './help/help';
import { chosenLanguage, setLanguage } from './i18n';
import { ConfirmProvider } from './kit/Confirm';

const queries = new QueryClient({ defaultOptions: { queries: { staleTime: 10_000 } } });

function App() {
  const dark = useMediaQuery('(prefers-color-scheme: dark)', undefined, { getInitialValueInEffect: false });
  const [chosen] = useLocalStorage({ key: 'theme', defaultValue: '', getInitialValueInEffect: false }); // or from the person's settings
  const th = themeById(chosen, !!dark);
  const theme = useMemo(() => mantineTheme(th), [th]);
  useEffect(() => applyThemeVars(th), [th]);
  return (
    <MantineProvider theme={theme} forceColorScheme={th.scheme}>
      <Notifications position="top-right" zIndex={ABOVE_WINDOWS + 100} />
      <ConfirmProvider><HelpProvider><RouterProvider router={router} /></HelpProvider></ConfirmProvider>
    </MantineProvider>
  );
}

// The page appears once its language is there.
void setLanguage(chosenLanguage()).finally(() => createRoot(document.getElementById('root')!).render(<QueryClientProvider client={queries}><App /></QueryClientProvider>));
```

### Languages

```ts
// src/i18n.ts
import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import en from './locales/en.json';

export const LANGUAGES = [{ id: 'en', name: 'English' }, { id: 'fr', name: 'Français' }, { id: 'de', name: 'Deutsch' }, { id: 'it', name: 'Italiano' }];
const loaders: Record<string, () => Promise<{ default: object }>> = {
  fr: () => import('./locales/fr.json'),
  de: () => import('./locales/de.json'),
  it: () => import('./locales/it.json'),
};
/** Marks a text as a key without translating it, for lists that are made before the language is known. */
export const tk = <K extends string>(key: K): K => key;

void i18n.use(initReactI18next).init({ resources: { en: { translation: en } }, lng: 'en', fallbackLng: 'en', interpolation: { escapeValue: false }, returnNull: false });

/** Switches at once, without loading the page again. '' is the browser's language. */
export async function setLanguage(wanted: string) {
  const known = [wanted, ...navigator.languages].map((l) => l.slice(0, 2)).find((l) => l === 'en' || l in loaders) ?? 'en';
  if (known !== 'en' && !i18n.hasResourceBundle(known, 'translation')) i18n.addResourceBundle(known, 'translation', (await loaders[known]()).default);
  await i18n.changeLanguage(known);
  document.documentElement.lang = known;
}
/** Kept in the browser here; keep it with the person's settings once there is a server. */
export const chosenLanguage = () => localStorage.getItem('language') ?? '';
export function chooseLanguage(id: string) {
  localStorage.setItem('language', id);
  void setLanguage(id);
}
export default i18n;
```

```json title="src/locales/en.json"
{
  "common": {"menu": "Menu", "account": "Account", "signOut": "Sign out", "browserLanguage": "Same as the browser", "back": "Back", "close": "Close", "cancel": "Cancel", "confirm": "Confirm", "save": "Save", "saved": "Saved", "edit": "Edit", "open": "Open", "delete": "Delete", "deleted": "Deleted", "select": "Select", "selected_one": "{{count}} selected", "selected_other": "{{count}} selected", "clear": "Clear", "clearAll": "Clear all", "clearSelection": "Clear selection", "moreActions": "More actions", "empty": "Nothing here yet.", "notFound": "Page not found", "deviceTheme": "Same as the device"},
  "search": {"open": "Search", "placeholder": "Search pages, options, items and help", "item": "Search", "which": "In which one?", "inEach": "In each of: {{what}}", "none": "No matches"},
  "nav": {"dashboard": "Dashboard", "work": "Work", "projects": "Projects", "tasks": "Tasks", "people": "People", "help": "Help", "settings": "Settings"},
  "tabs": {"personal": "Personal"},
  "f": {"language": "Language", "theme": "Theme", "name": "Name", "color": "Color", "noColor": "No color", "note": "Note", "status": "Status", "person": "Person", "nobody": "Nobody yet", "email": "Email", "tasks": "Tasks", "tasksHint": "In the order they are done."},
  "info": {"theme": "The colors of the whole app, only for you.", "color": "Shown as a dot beside the name wherever this is listed. It changes nothing else.", "email": "Messages about a task go here."},
  "confirm": {"alsoAffects": "This also affects", "typeToConfirm": "Type to confirm:", "removedFrom": "It will be removed from"},
  "editor": {"discardTitle": "Discard changes?", "discardBody": "You have unsaved changes. They will be lost.", "discard": "Discard changes", "notSaved": "Not saved yet"},
  "links": {"link": "Link", "new": "New", "createNew": "Create new…", "find": "Find", "empty": "Nothing linked yet.", "nothingToLink": "Everything is already linked", "none": "There are none yet", "drag": "Drag to reorder", "up": "Move up", "down": "Move down", "remove": "Remove", "usedBy": "Used by", "usedByCount_one": "Used by {{count}} item", "usedByCount_other": "Used by {{count}} items"},
  "help": {"contents": "Contents", "search": "Search the help", "onThisPage": "On this page", "newTab": "New tab", "missing": "This article doesn’t exist. Look in the contents.", "enlarge": "Enlarge", "english": "The help is only available in English.", "what": "What is this?", "more": "More in the help"},
  "kind": {"project": {"new": "New project", "delete_one": "Delete {{count}} project?", "delete_other": "Delete {{count}} projects?", "many": "Projects"}, "task": {"new": "New task", "delete_one": "Delete {{count}} task?", "delete_other": "Delete {{count}} tasks?", "many": "Tasks"}, "person": {"new": "New person", "delete_one": "Delete {{count}} person?", "delete_other": "Delete {{count}} people?", "many": "People"}},
  "state": {"active": "Active", "waiting": "Waiting"},
  "err": {"name": "Give it a name.", "email": "Enter an email address such as name@example.com."},
  "dash": {"active": "{{n}} of {{all}} active", "waiting": "Waiting for your answer", "approve": "Approve", "deny": "Deny", "addDay": "Add a day", "due": "Due", "used": "{{n}} of {{all}} days used"}
}
```

```json title="src/locales/fr.json"
{
  "common": {"menu": "Menu", "account": "Compte", "signOut": "Se déconnecter", "browserLanguage": "Comme le navigateur", "back": "Retour", "close": "Fermer", "cancel": "Annuler", "confirm": "Confirmer", "save": "Enregistrer", "saved": "Enregistré", "edit": "Modifier", "open": "Ouvrir", "delete": "Supprimer", "deleted": "Supprimé", "select": "Sélectionner", "selected_one": "{{count}} sélectionné", "selected_other": "{{count}} sélectionnés", "clear": "Effacer", "clearAll": "Tout effacer", "clearSelection": "Désélectionner", "moreActions": "Plus d’actions", "empty": "Rien pour le moment.", "notFound": "Page introuvable", "deviceTheme": "Comme l’appareil"},
  "search": {"open": "Rechercher", "placeholder": "Rechercher pages, options, éléments et aide", "item": "Rechercher", "which": "Dans lequel ?", "inEach": "Dans chaque élément : {{what}}", "none": "Aucun résultat"},
  "nav": {"dashboard": "Tableau de bord", "work": "Travail", "projects": "Projets", "tasks": "Tâches", "people": "Personnes", "help": "Aide", "settings": "Réglages"},
  "tabs": {"personal": "Personnel"},
  "f": {"language": "Langue", "theme": "Thème", "name": "Nom", "color": "Couleur", "noColor": "Aucune couleur", "note": "Note", "status": "État", "person": "Personne", "nobody": "Personne pour le moment", "email": "E-mail", "tasks": "Tâches", "tasksHint": "Dans l’ordre où elles sont faites."},
  "info": {"theme": "Les couleurs de toute l’application, seulement pour vous.", "color": "Affichée comme un point à côté du nom dans les listes. Elle ne change rien d’autre.", "email": "Les messages au sujet d’une tâche arrivent ici."},
  "confirm": {"alsoAffects": "Cela touche aussi", "typeToConfirm": "Saisissez pour confirmer :", "removedFrom": "Sera retiré de"},
  "editor": {"discardTitle": "Abandonner les modifications ?", "discardBody": "Vous avez des modifications non enregistrées. Elles seront perdues.", "discard": "Abandonner les modifications", "notSaved": "Pas encore enregistré"},
  "links": {"link": "Lier", "new": "Créer", "createNew": "Créer…", "find": "Chercher", "empty": "Rien de lié pour le moment.", "nothingToLink": "Tout est déjà lié", "none": "Il n’y en a pas encore", "drag": "Glisser pour réordonner", "up": "Monter", "down": "Descendre", "remove": "Retirer", "usedBy": "Utilisé par", "usedByCount_one": "Utilisé par {{count}} élément", "usedByCount_other": "Utilisé par {{count}} éléments"},
  "help": {"contents": "Sommaire", "search": "Rechercher dans l’aide", "onThisPage": "Sur cette page", "newTab": "Nouvel onglet", "missing": "Cet article n’existe pas. Regardez dans le sommaire.", "enlarge": "Agrandir", "english": "L’aide n’est disponible qu’en anglais.", "what": "Qu’est-ce que c’est ?", "more": "En savoir plus dans l’aide"},
  "kind": {"project": {"new": "Nouveau projet", "delete_one": "Supprimer {{count}} projet ?", "delete_other": "Supprimer {{count}} projets ?", "many": "Projets"}, "task": {"new": "Nouvelle tâche", "delete_one": "Supprimer {{count}} tâche ?", "delete_other": "Supprimer {{count}} tâches ?", "many": "Tâches"}, "person": {"new": "Nouvelle personne", "delete_one": "Supprimer {{count}} personne ?", "delete_other": "Supprimer {{count}} personnes ?", "many": "Personnes"}},
  "state": {"active": "Actif", "waiting": "En attente"},
  "err": {"name": "Donnez-lui un nom.", "email": "Saisissez une adresse e-mail comme nom@example.com."},
  "dash": {"active": "{{n}} sur {{all}} actifs", "waiting": "En attente de votre réponse", "approve": "Accepter", "deny": "Refuser", "addDay": "Ajouter un jour", "due": "Échéance", "used": "{{n}} jours sur {{all}} utilisés"}
}
```

```json title="src/locales/de.json"
{
  "common": {"menu": "Menü", "account": "Konto", "signOut": "Abmelden", "browserLanguage": "Wie im Browser", "back": "Zurück", "close": "Schließen", "cancel": "Abbrechen", "confirm": "Bestätigen", "save": "Speichern", "saved": "Gespeichert", "edit": "Bearbeiten", "open": "Öffnen", "delete": "Löschen", "deleted": "Gelöscht", "select": "Auswählen", "selected_one": "{{count}} ausgewählt", "selected_other": "{{count}} ausgewählt", "clear": "Leeren", "clearAll": "Alle leeren", "clearSelection": "Auswahl aufheben", "moreActions": "Weitere Aktionen", "empty": "Noch nichts vorhanden.", "notFound": "Seite nicht gefunden", "deviceTheme": "Wie das Gerät"},
  "search": {"open": "Suchen", "placeholder": "Seiten, Optionen, Einträge und Hilfe suchen", "item": "Suchen", "which": "Wo genau?", "inEach": "In jedem Eintrag: {{what}}", "none": "Keine Treffer"},
  "nav": {"dashboard": "Übersicht", "work": "Arbeit", "projects": "Projekte", "tasks": "Aufgaben", "people": "Personen", "help": "Hilfe", "settings": "Einstellungen"},
  "tabs": {"personal": "Persönlich"},
  "f": {"language": "Sprache", "theme": "Design", "name": "Name", "color": "Farbe", "noColor": "Keine Farbe", "note": "Notiz", "status": "Status", "person": "Person", "nobody": "Noch niemand", "email": "E-Mail", "tasks": "Aufgaben", "tasksHint": "In der Reihenfolge, in der sie erledigt werden."},
  "info": {"theme": "Die Farben der ganzen App, nur für Sie.", "color": "Erscheint als Punkt neben dem Namen in allen Listen. Sonst ändert sie nichts.", "email": "Nachrichten zu einer Aufgabe gehen hierhin."},
  "confirm": {"alsoAffects": "Das betrifft außerdem", "typeToConfirm": "Zum Bestätigen eingeben:", "removedFrom": "Wird entfernt aus"},
  "editor": {"discardTitle": "Änderungen verwerfen?", "discardBody": "Sie haben nicht gespeicherte Änderungen. Sie gehen verloren.", "discard": "Änderungen verwerfen", "notSaved": "Noch nicht gespeichert"},
  "links": {"link": "Verknüpfen", "new": "Neu", "createNew": "Neu erstellen…", "find": "Suchen", "empty": "Noch nichts verknüpft.", "nothingToLink": "Alles ist bereits verknüpft", "none": "Es gibt noch keine", "drag": "Zum Sortieren ziehen", "up": "Nach oben", "down": "Nach unten", "remove": "Entfernen", "usedBy": "Verwendet von", "usedByCount_one": "Von {{count}} Eintrag verwendet", "usedByCount_other": "Von {{count}} Einträgen verwendet"},
  "help": {"contents": "Inhalt", "search": "Hilfe durchsuchen", "onThisPage": "Auf dieser Seite", "newTab": "Neuer Tab", "missing": "Diesen Artikel gibt es nicht. Sehen Sie im Inhalt nach.", "enlarge": "Vergrößern", "english": "Die Hilfe gibt es nur auf Englisch.", "what": "Was ist das?", "more": "Mehr in der Hilfe"},
  "kind": {"project": {"new": "Neues Projekt", "delete_one": "{{count}} Projekt löschen?", "delete_other": "{{count}} Projekte löschen?", "many": "Projekte"}, "task": {"new": "Neue Aufgabe", "delete_one": "{{count}} Aufgabe löschen?", "delete_other": "{{count}} Aufgaben löschen?", "many": "Aufgaben"}, "person": {"new": "Neue Person", "delete_one": "{{count}} Person löschen?", "delete_other": "{{count}} Personen löschen?", "many": "Personen"}},
  "state": {"active": "Aktiv", "waiting": "Wartet"},
  "err": {"name": "Geben Sie einen Namen ein.", "email": "Geben Sie eine E-Mail-Adresse wie name@example.com ein."},
  "dash": {"active": "{{n}} von {{all}} aktiv", "waiting": "Wartet auf Ihre Antwort", "approve": "Genehmigen", "deny": "Ablehnen", "addDay": "Tag hinzufügen", "due": "Fällig", "used": "{{n}} von {{all}} Tagen verbraucht"}
}
```

```json title="src/locales/it.json"
{
  "common": {"menu": "Menu", "account": "Account", "signOut": "Esci", "browserLanguage": "Come nel browser", "back": "Indietro", "close": "Chiudi", "cancel": "Annulla", "confirm": "Conferma", "save": "Salva", "saved": "Salvato", "edit": "Modifica", "open": "Apri", "delete": "Elimina", "deleted": "Eliminato", "select": "Seleziona", "selected_one": "{{count}} selezionato", "selected_other": "{{count}} selezionati", "clear": "Cancella", "clearAll": "Cancella tutto", "clearSelection": "Deseleziona", "moreActions": "Altre azioni", "empty": "Non c’è ancora niente.", "notFound": "Pagina non trovata", "deviceTheme": "Come il dispositivo"},
  "search": {"open": "Cerca", "placeholder": "Cerca pagine, opzioni, elementi e guida", "item": "Cerca", "which": "In quale?", "inEach": "In ogni elemento: {{what}}", "none": "Nessun risultato"},
  "nav": {"dashboard": "Pannello", "work": "Lavoro", "projects": "Progetti", "tasks": "Attività", "people": "Persone", "help": "Aiuto", "settings": "Impostazioni"},
  "tabs": {"personal": "Personali"},
  "f": {"language": "Lingua", "theme": "Tema", "name": "Nome", "color": "Colore", "noColor": "Nessun colore", "note": "Nota", "status": "Stato", "person": "Persona", "nobody": "Ancora nessuno", "email": "E-mail", "tasks": "Attività", "tasksHint": "Nell’ordine in cui vengono svolte."},
  "info": {"theme": "I colori di tutta l’app, solo per te.", "color": "Appare come un punto accanto al nome negli elenchi. Non cambia altro.", "email": "I messaggi su un’attività arrivano qui."},
  "confirm": {"alsoAffects": "Questo riguarda anche", "typeToConfirm": "Digita per confermare:", "removedFrom": "Verrà rimosso da"},
  "editor": {"discardTitle": "Scartare le modifiche?", "discardBody": "Ci sono modifiche non salvate. Andranno perse.", "discard": "Scarta le modifiche", "notSaved": "Non ancora salvato"},
  "links": {"link": "Collega", "new": "Crea", "createNew": "Crea…", "find": "Cerca", "empty": "Ancora nessun collegamento.", "nothingToLink": "Tutto è già collegato", "none": "Non ce ne sono ancora", "drag": "Trascina per riordinare", "up": "Sposta su", "down": "Sposta giù", "remove": "Rimuovi", "usedBy": "Usato da", "usedByCount_one": "Usato da {{count}} elemento", "usedByCount_other": "Usato da {{count}} elementi"},
  "help": {"contents": "Indice", "search": "Cerca nella guida", "onThisPage": "In questa pagina", "newTab": "Nuova scheda", "missing": "Questo articolo non esiste. Guarda nell’indice.", "enlarge": "Ingrandisci", "english": "La guida è disponibile solo in inglese.", "what": "Che cos’è?", "more": "Altro nella guida"},
  "kind": {"project": {"new": "Nuovo progetto", "delete_one": "Eliminare {{count}} progetto?", "delete_other": "Eliminare {{count}} progetti?", "many": "Progetti"}, "task": {"new": "Nuova attività", "delete_one": "Eliminare {{count}} attività?", "delete_other": "Eliminare {{count}} attività?", "many": "Attività"}, "person": {"new": "Nuova persona", "delete_one": "Eliminare {{count}} persona?", "delete_other": "Eliminare {{count}} persone?", "many": "Persone"}},
  "state": {"active": "Attivo", "waiting": "In attesa"},
  "err": {"name": "Inserisci un nome.", "email": "Inserisci un indirizzo e-mail come nome@example.com."},
  "dash": {"active": "{{n}} attivi su {{all}}", "waiting": "In attesa della tua risposta", "approve": "Approva", "deny": "Rifiuta", "addDay": "Aggiungi un giorno", "due": "Scadenza", "used": "{{n}} giorni su {{all}} usati"}
}
```

```ts
// src/i18n.test.ts
import { expect, it } from 'vitest';

const files = import.meta.glob('./locales/*.json', { import: 'default', eager: true }) as Record<string, object>;
const code = Object.values(import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.*'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>).join('\n');
const flat = (o: object, p = ''): [string, string][] => Object.entries(o).flatMap(([k, v]) => (typeof v === 'string' ? [[p + k, v] as [string, string]] : flat(v as object, `${p}${k}.`)));
const all = Object.fromEntries(Object.entries(files).map(([f, o]) => [f.slice(10, -5), new Map(flat(o))]));
const plain = (k: string) => k.replace(/_(one|other)$/, '');
const en = [...all.en.keys()], used = new Set([...code.matchAll(/\b(?:t|tk)\(\s*'([\w.]+)'/g)].map((m) => m[1]));
/** t(`err.${code}`) uses all of err. */
const begins = [...code.matchAll(/\bt\(\s*`([\w.]+)\$\{/g)].map((m) => m[1]);
const holes = (s = '') => [...s.matchAll(/{{(\w+)}}/g)].map((m) => m[1]).sort().join();

it('has a text for every key in the code', () => {
  const known = new Set(en.map(plain));
  expect([...used].filter((k) => !known.has(k))).toEqual([]);
});
it('has no unused text', () => expect(en.filter((k) => !used.has(plain(k)) && !begins.some((b) => k.startsWith(b)))).toEqual([]));
it.each(['fr', 'de', 'it'])('%s has the same keys and placeholders as English', (l) => {
  expect([...all[l].keys()].sort()).toEqual([...en].sort());
  expect(en.filter((k) => holes(all[l].get(k)) !== holes(all.en.get(k)))).toEqual([]);
});
```

```js
// eslint.config.js
import i18next from 'eslint-plugin-i18next';
import tseslint from 'typescript-eslint';

export default tseslint.config(
  { ignores: ['dist'] },
  ...tseslint.configs.recommended,
  {
    // Text in the code instead of the catalogues is an error.
    files: ['src/**/*.tsx'],
    ...i18next.configs['flat/recommended'],
    rules: { 'i18next/no-literal-string': ['error', { mode: 'jsx-text-only', 'jsx-attributes': { include: ['title', 'aria-label', 'placeholder', 'label', 'legend', 'description'] } }] },
  },
  {
    // Pages are put together from src/kit. What the kit wraps isn't used directly.
    files: ['src/pages/**/*.tsx'],
    rules: {
      'max-lines': ['error', { max: 250, skipBlankLines: true, skipComments: true }],
      'no-restricted-syntax': ['error', { selector: 'Literal[value=/^#[0-9a-f]{3,8}$/i]', message: 'Use a color of the theme, see docs/ui/03-colour.md.' }],
      'no-restricted-imports': ['error', {
        paths: [
          { name: '@mantine/core', importNames: ['Modal', 'Drawer', 'Table', 'MultiSelect', 'TagsInput'], message: 'Use the kit, see docs/ui/components.md.' },
          { name: 'mantine-datatable', message: 'Use DataTable or ItemList of the kit.' },
        ],
        patterns: [{ group: ['@dnd-kit/*'], message: 'Use LinkList of the kit.' }],
      }],
    },
  },
);
```

```ts
// src/kit/format.ts
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

/** The only place where dates and numbers become text: in the person's language and time zone. */
export function useFormat(timeZone?: string) {
  const lang = useTranslation().i18n.language;
  return useMemo(() => {
    const date = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeZone }), dateTime = new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short', timeZone });
    const number = new Intl.NumberFormat(lang), relative = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' });
    return {
      date: (v: Date | string) => date.format(new Date(v)),
      dateTime: (v: Date | string) => dateTime.format(new Date(v)),
      number: (n: number) => number.format(n),
      /** "3 minutes ago", "in 2 days". */
      relative: (v: Date | string) => {
        const s = Math.round((new Date(v).getTime() - Date.now()) / 1000);
        for (const [unit, n] of [['day', 86400], ['hour', 3600], ['minute', 60]] as const) if (Math.abs(s) >= n) return relative.format(Math.round(s / n), unit);
        return relative.format(s, 'second');
      },
    };
  }, [lang, timeZone]);
}
```

### Page tree, routes and shell

```tsx
// src/app/tree.tsx
import { IconChecklist, IconFolder, IconHelpCircle, IconLayoutDashboard, IconSettings, IconUsers } from '@tabler/icons-react';
import type { ComponentType } from 'react';
import { tk } from '../i18n';
import { Dashboard } from '../pages/Dashboard';
import { PersonList } from '../pages/People';
import { ProjectList } from '../pages/Projects';
import { PersonalSettings } from '../pages/Settings';
import { TaskList } from '../pages/Tasks';

/**
 * The map of the whole app. Sidebar, tabs, breadcrumbs, permissions and the Ctrl+K palette are made
 * from it. What isn't here can't be found. Labels are keys of the catalogues, not text.
 */
/** One setting or field; `<Option id>` marks its place on the page or in the editor. */
export interface Opt { id: string; label: string; perm?: string }
export interface Tab { id: string; label: string; render: ComponentType; perm?: string; options?: Opt[] }
export interface Page { id: string; label: string; icon: ComponentType<{ size?: number }>; perm?: string; render?: ComponentType; tabs?: Tab[]; options?: Opt[] }
export interface PageGroup { id: string; label?: string; pages: Page[] }

export const tree: PageGroup[] = [
  { id: 'main', pages: [{ id: 'dashboard', label: tk('nav.dashboard'), icon: IconLayoutDashboard, render: Dashboard }] },
  { id: 'work', label: tk('nav.work'), pages: [
    { id: 'projects', label: tk('nav.projects'), icon: IconFolder, render: ProjectList },
    { id: 'tasks', label: tk('nav.tasks'), icon: IconChecklist, render: TaskList },
    { id: 'people', label: tk('nav.people'), icon: IconUsers, render: PersonList },
  ] },
  { id: 'more', pages: [
    { id: 'settings', label: tk('nav.settings'), icon: IconSettings, tabs: [
      { id: 'personal', label: tk('tabs.personal'), render: PersonalSettings, options: [{ id: 'language', label: tk('f.language') }, { id: 'theme', label: tk('f.theme') }] },
    ] },
    // The router shows the articles (help/HelpPage).
    { id: 'help', label: tk('nav.help'), icon: IconHelpCircle },
  ] },
];

/** The kinds of items: who may see and change them, and the options in their editor. */
export interface KindDef { id: 'project' | 'task' | 'person'; viewPerm?: string; editPerm?: string; options: Opt[] }
export const kinds: KindDef[] = [
  { id: 'project', options: [{ id: 'color', label: tk('f.color') }, { id: 'tasks', label: tk('f.tasks') }, { id: 'note', label: tk('f.note') }] },
  { id: 'task', options: [{ id: 'person', label: tk('f.person') }] },
  { id: 'person', options: [{ id: 'email', label: tk('f.email') }] },
];

export const pageById = (id: string) => tree.flatMap((g) => g.pages).find((p) => p.id === id);
/** Replace with the signed-in person's permissions. */
const mine = new Set<string>();
export const can = (perm?: string) => !perm || mine.has(perm);
```

```tsx
// src/app/router.tsx
import { createRootRoute, createRoute, createRouter, redirect } from '@tanstack/react-router';
import { HelpPage } from '../help/HelpPage';
import { PageView, Shell } from './Shell';

const root = createRootRoute({ component: Shell });
const index = createRoute({ getParentRoute: () => root, path: '/', beforeLoad: () => { throw redirect({ to: '/$page', params: { page: 'dashboard' } }); } });
const page = createRoute({ getParentRoute: () => root, path: '/$page', component: PageView });
const tab = createRoute({ getParentRoute: () => root, path: '/$page/$tab', component: PageView });
const help = createRoute({ getParentRoute: () => root, path: '/help', component: HelpPage });
const article = createRoute({ getParentRoute: () => root, path: '/help/$', component: HelpPage });
export const router = createRouter({ routeTree: root.addChildren([index, help, article, page, tab]) });
declare module '@tanstack/react-router' { interface Register { router: typeof router } }
```

```tsx
// src/app/Shell.tsx
import { ActionIcon, AppShell, Avatar, Breadcrumbs, Burger, Group, Menu, NavLink, ScrollArea, Stack, Tabs, Text, Title } from '@mantine/core';
import { useDisclosure, useDocumentTitle } from '@mantine/hooks';
import { IconLogout, IconSearch, IconUserCog } from '@tabler/icons-react';
import { Outlet, useLocation, useNavigate, useParams } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { HelpLink, HelpTopic } from '../help/help';
import { pageHelp } from '../help/topics';
import { EditorStack } from '../kit/EditorStack';
import { Palette } from './Palette';
import { can, pageById, tree } from './tree';

const APP = 'My app', ME = 'Alex';

export function Shell() {
  const { t } = useTranslation();
  const [open, { toggle, close }] = useDisclosure(false);
  const [search, setSearch] = useState(false);
  const nav = useNavigate();
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const inHelp = /^\/help(\/|$)/.test(useLocation().pathname);
  const page = pageById(inHelp ? 'help' : at.page ?? 'dashboard');
  const crumbs = [page?.label, page?.tabs?.find((x) => x.id === at.tab)?.label].filter((x) => !!x).map((x) => t(x!));
  useDocumentTitle([...crumbs].reverse().concat(APP).join(' · '));
  return (
    <AppShell header={{ height: 52 }} navbar={{ width: 230, breakpoint: 'sm', collapsed: { mobile: !open } }} padding="md" styles={{ main: { background: 'var(--app-page)' } }}>
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
            <Burger opened={open} onClick={toggle} hiddenFrom="sm" size="sm" aria-label={t('common.menu')} />
            <Text visibleFrom="sm" w={206} fw={600} ff="heading" fz={22}>{APP}</Text>
            <Breadcrumbs>{crumbs.map((c, i) => <Text key={c} size="sm" fw={i === crumbs.length - 1 ? 600 : undefined}>{c}</Text>)}</Breadcrumbs>
          </Group>
          <Group gap="xs" wrap="nowrap">
            <ActionIcon variant="subtle" aria-label={t('search.open')} title="Ctrl+K" onClick={() => setSearch(true)}><IconSearch size={18} /></ActionIcon>
            <Menu position="bottom-end">
              <Menu.Target><ActionIcon variant="subtle" aria-label={t('common.account')}><Avatar size="sm" radius="xl">{ME[0]}</Avatar></ActionIcon></Menu.Target>
              <Menu.Dropdown>
                <Menu.Label>{ME}</Menu.Label>
                <Menu.Item leftSection={<IconUserCog size={14} />} onClick={() => void nav({ to: '/$page/$tab', params: { page: 'settings', tab: 'personal' } })}>{t('tabs.personal')}</Menu.Item>
                <Menu.Item leftSection={<IconLogout size={14} />}>{t('common.signOut')}</Menu.Item>
              </Menu.Dropdown>
            </Menu>
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <ScrollArea>
          {tree.map((g) => {
            const pages = g.pages.filter((p) => can(p.perm));
            return pages.length > 0 && (
              <div key={g.id}>
                {g.label && <Text size="xs" c="dimmed" tt="uppercase" px="sm" pt="sm" pb={4}>{t(g.label)}</Text>}
                {pages.map((p) => <NavLink key={p.id} component="button" label={t(p.label)} leftSection={<p.icon size={18} />} active={page?.id === p.id} onClick={() => { close(); void nav({ to: '/$page', params: { page: p.id } }); }} />)}
              </div>
            );
          })}
        </ScrollArea>
      </AppShell.Navbar>
      <AppShell.Main><EditorStack><Outlet /><Palette opened={search} setOpened={setSearch} /></EditorStack></AppShell.Main>
    </AppShell>
  );
}

/** A page of the tree: title, help and tabs. */
export function PageView() {
  const { t } = useTranslation();
  const at = useParams({ strict: false }) as { page?: string; tab?: string };
  const nav = useNavigate();
  const page = pageById(at.page ?? '');
  if (!page || !can(page.perm)) return <Title order={3}>{t('common.notFound')}</Title>;
  const tabs = (page.tabs ?? []).filter((x) => can(x.perm));
  const tab = tabs.find((x) => x.id === at.tab) ?? tabs[0];
  const Body = tab?.render ?? page.render;
  return (
    <Stack>
      <Group justify="space-between" wrap="nowrap">
        <Title order={2}>{t(page.label)}</Title>
        <HelpLink to={pageHelp(page.id, tab?.id)} />
      </Group>
      {tab && (
        <Tabs value={tab.id} onChange={(v) => v && void nav({ to: '/$page/$tab', params: { page: page.id, tab: v } })}>
          <Tabs.List style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>{tabs.map((x) => <Tabs.Tab key={x.id} value={x.id}>{t(x.label)}</Tabs.Tab>)}</Tabs.List>
        </Tabs>
      )}
      <HelpTopic value={pageHelp(page.id, tab?.id)}>{Body && <Body key={tab?.id} />}</HelpTopic>
    </Stack>
  );
}
```

### Search and options

```tsx
// src/kit/Option.tsx
import { useLocation } from '@tanstack/react-router';
import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react';

/** The option an editor was opened for. On a page it is the #hash of the address instead. */
export const WantedOption = createContext<string | null>(null);

/** Marks the place of an option of the tree. When somebody looks for it, it comes into view, has the focus and is lit up for a moment. */
export function Option({ id, children }: { id: string; children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const at = useLocation(), inEditor = useContext(WantedOption);
  const wanted = (inEditor ?? at.hash) === id;
  useEffect(() => {
    const el = box.current;
    if (!wanted || !el) return;
    // After the window has opened and taken the focus itself.
    const start = setTimeout(() => {
      el.scrollIntoView({ block: 'center' });
      el.querySelector<HTMLElement>('input, textarea, select, button:not(.ui-info)')?.focus({ preventScroll: true });
      el.dataset.found = '';
    }, 300);
    const end = setTimeout(() => delete el.dataset.found, 2800);
    return () => { clearTimeout(start); clearTimeout(end); delete el.dataset.found; };
  }, [wanted, at]);
  return <div ref={box} data-option={id}>{children}</div>;
}
```

```tsx
// src/app/Palette.tsx
import { Badge, Button, Group, Kbd, Modal, NavLink, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useDebouncedValue, useHotkeys } from '@mantine/hooks';
import { IconAdjustments, IconArrowLeft, IconFile, IconHelpCircle, IconLayoutSidebar, IconPlus } from '@tabler/icons-react';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useRef, useState, type ComponentType } from 'react';
import { useTranslation } from 'react-i18next';
import { searchIndex } from '../help/docs';
import { useHelp } from '../help/help';
import { useEditor } from '../kit/EditorStack';
import { useAll } from './data';
import { can, kinds, tree, type KindDef, type Opt } from './tree';

interface Hit { id: string; label: string; /** Where it is: Settings › Personal. */ path?: string; /** Also searched, not shown. */ words?: string; icon: ComponentType<{ size?: number }>; go: () => void; /** The palette stays open for a second question. */ stays?: boolean }
/** Without accents and capitals, so that "tache" finds "Tâche". */
const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
/** 0: starts with it, 1: a word does, 2: in the name, 3: in its place or explanation, 9: not at all. */
function rank(h: Hit, words: string[]) {
  const name = fold(h.label), rest = fold(`${h.label} ${h.path ?? ''} ${h.words ?? ''}`);
  if (!words.every((w) => rest.includes(w))) return 9;
  if (!words.every((w) => name.includes(w))) return 3;
  return name.startsWith(words[0]) ? 0 : name.split(/\s/).some((n) => n.startsWith(words[0])) ? 1 : 2;
}

/** Ctrl+K: every page, tab, option, item and help article, and what can be made. Only what the person may open. */
export function Palette({ opened, setOpened }: { opened: boolean; setOpened: (v: boolean) => void }) {
  const { t, i18n } = useTranslation();
  const nav = useNavigate(), editor = useEditor(), help = useHelp();
  const items = { project: useAll('project'), task: useAll('task'), person: useAll('person') };
  const [q, setQ] = useState(''), [at, setAt] = useState(0);
  /** An option of a kind was chosen: now the question is of which item. */
  const [of, setOf] = useState<{ kind: KindDef; opt: Opt } | null>(null);
  useHotkeys([['mod+K', () => setOpened(true)]], [], true);
  const text = q.trim(), [late] = useDebouncedValue(text, 150);
  const articles = useQuery({ queryKey: ['help-search', late], enabled: opened && late.length > 2, queryFn: async () => (await searchIndex()).find(late) }).data;
  const row = useRef<HTMLAnchorElement>(null);
  useEffect(() => { row.current?.scrollIntoView({ block: 'nearest' }); }, [at]); // braces: newer browsers return a promise here

  const why = (id: string) => (i18n.exists(`info.${id}`) ? t(`info.${id}`) : '');
  const all: Hit[] = [];
  if (of) {
    for (const x of items[of.kind.id]) all.push({ id: x.id, label: x.name, icon: IconFile, go: () => editor.open(of.kind.id, x.id, undefined, of.opt.id) });
  } else {
    for (const p of tree.flatMap((g) => g.pages).filter((x) => can(x.perm))) {
      const page = t(p.label);
      all.push({ id: p.id, label: page, icon: p.icon, go: () => void nav({ to: '/$page', params: { page: p.id } }) });
      for (const o of p.options?.filter((x) => can(x.perm)) ?? []) all.push({ id: `${p.id}#${o.id}`, label: t(o.label), path: page, words: why(o.id), icon: IconAdjustments, go: () => void nav({ to: '/$page', params: { page: p.id }, hash: o.id }) });
      for (const b of p.tabs?.filter((x) => can(x.perm)) ?? []) {
        all.push({ id: `${p.id}/${b.id}`, label: t(b.label), path: page, icon: IconLayoutSidebar, go: () => void nav({ to: '/$page/$tab', params: { page: p.id, tab: b.id } }) });
        for (const o of b.options?.filter((x) => can(x.perm)) ?? []) all.push({ id: `${p.id}/${b.id}#${o.id}`, label: t(o.label), path: `${page} › ${t(b.label)}`, words: why(o.id), icon: IconAdjustments, go: () => void nav({ to: '/$page/$tab', params: { page: p.id, tab: b.id }, hash: o.id }) });
      }
    }
    for (const k of kinds.filter((x) => can(x.viewPerm))) {
      const many = t(`kind.${k.id}.many`);
      if (can(k.editPerm)) all.push({ id: `new:${k.id}`, label: t(`kind.${k.id}.new`), icon: IconPlus, go: () => editor.open(k.id, null) });
      for (const x of items[k.id]) all.push({ id: `${k.id}:${x.id}`, label: x.name, path: many, icon: IconFile, go: () => editor.open(k.id, x.id) });
      for (const o of k.options.filter((x) => can(x.perm))) all.push({ id: `${k.id}#${o.id}`, label: t(o.label), path: t('search.inEach', { what: many }), words: why(o.id), icon: IconAdjustments, stays: true, go: () => { setOf({ kind: k, opt: o }); setQ(''); setAt(0); } });
    }
  }
  const words = fold(text).split(/\s+/).filter(Boolean);
  // With nothing typed: the pages and what can be made. In the second question: all items.
  const hits = words.length === 0 ? all.filter((h) => of || !/[:#/]/.test(h.id) || h.id.startsWith('new:'))
    : all.map((h) => ({ h, r: rank(h, words) })).filter((x) => x.r < 9).sort((a, b) => a.r - b.r).map((x) => x.h).slice(0, 30);
  if (!of && words.length) for (const s of articles?.slice(0, 6) ?? []) hits.push({ id: `help:${s.id}`, label: s.heading, path: s.heading === s.title ? t('nav.help') : `${t('nav.help')} › ${s.title}`, icon: IconHelpCircle, go: () => help.show(s.id) });

  const leave = () => { setOpened(false); setOf(null); setQ(''); setAt(0); };
  const go = (h?: Hit) => { if (!h) return; if (!h.stays) leave(); h.go(); };
  const keys = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') setAt((n) => Math.min(n + 1, hits.length - 1));
    else if (e.key === 'ArrowUp') setAt((n) => Math.max(n - 1, 0));
    else if (e.key === 'Enter') go(hits[at]);
    else if (e.key === 'Backspace' && !q && of) setOf(null);
    else return;
    e.preventDefault();
  };
  return (
    <Modal opened={opened} onClose={leave} withCloseButton={false} padding="xs" size="lg" yOffset="10vh" zIndex={500} aria-label={t('search.open')}>
      <Stack gap="xs">
        {of && <Group gap="xs"><Button size="compact-sm" variant="subtle" leftSection={<IconArrowLeft size={14} />} onClick={() => setOf(null)}>{t('common.back')}</Button><Badge variant="light" tt="none">{t(of.opt.label)}</Badge><Text size="sm">{t('search.which')}</Text></Group>}
        <TextInput data-autofocus role="combobox" aria-expanded aria-controls="palette" aria-activedescendant={hits[at] && `hit-${at}`} aria-label={t('search.open')} placeholder={of ? t('search.item') : t('search.placeholder')} value={q} onChange={(e) => { setQ(e.currentTarget.value); setAt(0); }} onKeyDown={keys} rightSectionWidth={60} rightSection={<Kbd size="xs">Enter</Kbd>} />
        <ScrollArea.Autosize mah="50vh" type="auto">
          <div role="listbox" id="palette" aria-label={t('search.open')}>
            {hits.map((h, i) => <NavLink key={h.id} ref={i === at ? row : undefined} id={`hit-${i}`} role="option" aria-selected={i === at} tabIndex={-1} active={i === at} label={h.label} description={h.path} leftSection={<h.icon size={18} />} onClick={() => go(h)} />)}
          </div>
          {hits.length === 0 && <Text size="sm" c="dimmed" p="sm">{t('search.none')}</Text>}
        </ScrollArea.Autosize>
      </Stack>
    </Modal>
  );
}
```

```ts
// src/app/tree.test.ts
import { expect, it } from 'vitest';
import { editorKinds } from '../kit/EditorStack';
import { kinds, tree } from './tree';

const code = Object.values(import.meta.glob('../pages/**/*.tsx', { query: '?raw', import: 'default', eager: true }) as Record<string, string>).join('\n');
const inCode = [...code.matchAll(/<Option id="([\w-]+)"/g)].map((m) => m[1]).sort();
const inTree = [...tree.flatMap((g) => g.pages).flatMap((p) => [p, ...(p.tabs ?? [])]), ...kinds].flatMap((x) => x.options ?? []).map((o) => o.id).sort();

it('maps every option that is on a page or in an editor, and no other', () => expect(inTree).toEqual(inCode));
it('maps every kind that has an editor', () => expect(kinds.map((k) => k.id).sort()).toEqual(editorKinds().sort()));
```

### Confirmation

```tsx
// src/kit/Confirm.tsx
import { Button, Code, Group, List, Modal, Stack, Text, TextInput } from '@mantine/core';
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

export interface ConfirmOptions {
  title: string;
  body?: ReactNode;
  /** What the action also touches. */
  list?: string[];
  listTitle?: string;
  confirmLabel?: string;
  danger?: boolean;
  /** Must be typed to confirm; for what can't be undone. */
  typed?: string;
}
const Ctx = createContext<(o: ConfirmOptions) => Promise<boolean>>(() => Promise.resolve(false));
/** const ok = await confirm({ title: t('kind.project.delete', { count: 2 }), confirmLabel: t('common.delete'), danger: true }) */
export const useConfirm = () => useContext(Ctx);

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [state, setState] = useState<{ o: ConfirmOptions; done: (v: boolean) => void } | null>(null);
  const [typed, setTyped] = useState('');
  const ask = useCallback((o: ConfirmOptions) => new Promise<boolean>((done) => { setTyped(''); setState({ o, done }); }), []);
  const close = (v: boolean) => { state?.done(v); setState(null); };
  const o = state?.o;
  return (
    <Ctx.Provider value={ask}>
      {children}
      <Modal opened={!!state} onClose={() => close(false)} title={o?.title} centered zIndex={1000}>
        <Stack>
          {o?.body && <Text size="sm" component="div">{o.body}</Text>}
          {!!o?.list?.length && <div><Text size="sm" fw={600} mb={4}>{o.listTitle ?? t('confirm.alsoAffects')}</Text><List size="sm" spacing={2}>{o.list.map((x) => <List.Item key={x}>{x}</List.Item>)}</List></div>}
          {o?.typed && <TextInput label={<>{t('confirm.typeToConfirm')} <Code>{o.typed}</Code></>} value={typed} onChange={(e) => setTyped(e.currentTarget.value)} data-autofocus />}
          <Group justify="flex-end">
            <Button variant="default" onClick={() => close(false)}>{t('common.cancel')}</Button>
            <Button color={o?.danger ? 'red' : undefined} disabled={!!o?.typed && typed !== o.typed} onClick={() => close(true)}>{o?.confirmLabel ?? t('common.confirm')}</Button>
          </Group>
        </Stack>
      </Modal>
    </Ctx.Provider>
  );
}
```

### Editors: the stack and the window

```tsx
// src/kit/EditorStack.tsx
import { ActionIcon, Anchor, Breadcrumbs, Button, Group, Modal, ScrollArea, Text, Title } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconArrowLeft, IconX } from '@tabler/icons-react';
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { HelpLink, HelpTopic } from '../help/help';
import { editorHelp } from '../help/topics';
import { useConfirm } from './Confirm';
import { WantedOption } from './Option';

const MAX_DEPTH = 8, WIDTH = 780;
export interface EditorProps { /** null: a new item. */ id: string | null; onClose: () => void; /** Lets the editor below link the new item. */ onSaved?: (id: string) => void }
interface Level { kind: string; id: string | null; title: string; onSaved?: (id: string) => void; /** The option to go to. */ option?: string }

const registry = new Map<string, ComponentType<EditorProps>>();
/** One editor for each kind of item, registered where the kind is declared. */
export const registerEditor = (kind: string, c: ComponentType<EditorProps>) => void registry.set(kind, c);
export const editorKinds = () => [...registry.keys()];

const Stack = createContext<{ open: (kind: string, id: string | null, onSaved?: (id: string) => void, option?: string) => void }>({ open: () => {} });
/** useEditor().open('project', id), or null for a new one. */
export const useEditor = () => useContext(Stack);
const LevelCtx = createContext<{ kind: string; depth: number; titles: string[]; close: () => void; setTitle: (t: string) => void; setGuard: (g: (() => Promise<boolean>) | null) => void } | null>(null);

export function EditorStack({ children }: { children: ReactNode }) {
  const [levels, setLevels] = useState<Level[]>([]);
  const full = useMediaQuery('(max-width: 48em)');
  const now = useRef(levels);
  now.current = levels;
  const guards = useRef(new Map<number, () => Promise<boolean>>());
  const allowed = useRef(false), asking = useRef(false);

  const open = useCallback((kind: string, id: string | null, onSaved?: (id: string) => void, option?: string) => {
    if (now.current.length >= MAX_DEPTH || !registry.has(kind)) return;
    history.pushState({ editor: now.current.length + 1 }, '');
    setLevels((l) => [...l, { kind, id, title: '', onSaved, option }]);
  }, []);
  // Closing goes through the history, so that the browser's back button stays in step.
  const close = useCallback(() => {
    if (history.state?.editor) { allowed.current = true; history.back(); } else setLevels((l) => l.slice(0, -1));
  }, []);
  const tryClose = useCallback(async () => {
    if (asking.current) return;
    asking.current = true;
    const ok = (await guards.current.get(now.current.length - 1)?.()) ?? true;
    asking.current = false;
    if (ok) close();
  }, [close]);

  useEffect(() => {
    const onPop = () => {
      const keep = history.state?.editor ?? 0, top = now.current.length;
      if (!allowed.current && top > keep && guards.current.has(top - 1)) {
        history.pushState({ editor: top }, ''); // the back button: stay and ask first
        void tryClose();
        return;
      }
      allowed.current = false;
      setLevels((l) => (l.length > keep ? l.slice(0, keep) : l));
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, [tryClose]);

  const api = useMemo(() => ({ open }), [open]);
  const titles = levels.map((l) => l.title);
  return (
    <Stack.Provider value={api}>
      {children}
      <Modal.Stack>
        {levels.map((l, i) => {
          const Editor = registry.get(l.kind)!, top = i === levels.length - 1;
          return (
            <Modal key={`${i}-${l.kind}-${l.id}`} opened onClose={() => void tryClose()} fullScreen={full} size={WIDTH} padding={0} withCloseButton={false}
              closeOnClickOutside={false} closeOnEscape={top} trapFocus={top} zIndex={300 + i * 10}
              styles={{ body: { display: 'flex', flexDirection: 'column', height: full ? '100dvh' : '80vh' } }}>
              <LevelCtx.Provider value={{
                kind: l.kind, depth: i, titles, close: () => void tryClose(),
                setTitle: (title) => setLevels((ls) => (ls[i] && ls[i].title !== title ? ls.map((x, j) => (j === i ? { ...x, title } : x)) : ls)),
                setGuard: (g) => void (g ? guards.current.set(i, g) : guards.current.delete(i)),
              }}>
                <WantedOption.Provider value={l.option ?? ''}><Editor id={l.id} onClose={close} onSaved={l.onSaved} /></WantedOption.Provider>
              </LevelCtx.Provider>
            </Modal>
          );
        })}
      </Modal.Stack>
    </Stack.Provider>
  );
}

/** The inside of an editor: header and footer stay, the body scrolls, unsaved changes are guarded. */
export function EditorWindow({ title, tab, dirty, saving, readOnly, onSave, footer, children }: { title: string; /** The open tab, for the help about it. */ tab?: string; dirty: boolean; saving?: boolean; readOnly?: boolean; onSave: () => void; footer?: ReactNode; children: ReactNode }) {
  const level = useContext(LevelCtx)!;
  const { t } = useTranslation();
  const confirm = useConfirm();
  const live = useRef(level);
  live.current = level;
  useEffect(() => live.current.setTitle(title), [title]);
  useEffect(() => {
    if (!dirty) return;
    live.current.setGuard(() => confirm({ title: t('editor.discardTitle'), body: t('editor.discardBody'), confirmLabel: t('editor.discard'), danger: true }));
    const leave = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', leave);
    return () => { live.current.setGuard(null); window.removeEventListener('beforeunload', leave); };
  }, [dirty, confirm, t]);
  const help = editorHelp(level.kind, tab);
  const line = '1px solid var(--mantine-color-default-border)';
  return (
    <>
      <Group justify="space-between" wrap="nowrap" p="sm" style={{ borderBottom: line }}>
        <Group gap="xs" wrap="nowrap" style={{ minWidth: 0 }}>
          {level.depth > 0 && <ActionIcon variant="subtle" onClick={level.close} aria-label={t('common.back')}><IconArrowLeft size={18} /></ActionIcon>}
          <div style={{ minWidth: 0 }}>
            {level.titles.length > 1 && <Breadcrumbs separatorMargin={4}>{level.titles.map((t, i) => (i < level.titles.length - 1 ? <Anchor key={i} component="span" size="xs" c="dimmed">{t || '…'}</Anchor> : <Text key={i} size="xs">{t || '…'}</Text>))}</Breadcrumbs>}
            <Title order={4} lineClamp={1}>{title}</Title>
          </div>
        </Group>
        <Group gap={4} wrap="nowrap">
          <HelpLink to={help} icon />
          <ActionIcon variant="subtle" onClick={level.close} aria-label={t('common.close')}><IconX size={18} /></ActionIcon>
        </Group>
      </Group>
      <ScrollArea style={{ flex: 1 }} p="md" type="auto"><HelpTopic value={help}>{children}</HelpTopic></ScrollArea>
      <Group justify="space-between" p="sm" style={{ borderTop: line }}>
        <div>{footer}</div>
        <Group>
          <Button variant="default" onClick={level.close}>{t('common.cancel')}</Button>
          <Button onClick={onSave} loading={saving} disabled={readOnly || !dirty}>{t('common.save')}</Button>
        </Group>
      </Group>
    </>
  );
}
```

### Table

```tsx
// src/kit/DataTable.tsx
import { ActionIcon, Badge, Button, Card, Center, Checkbox, CloseButton, Group, Loader, Menu, Select, Stack, Text, TextInput } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconDotsVertical, IconFilter } from '@tabler/icons-react';
import { DataTable as Table, type DataTableSortStatus } from 'mantine-datatable';
import { useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

export interface Column<T> {
  key: string;
  /** Already translated, like every text a kit component is given. */
  title: string;
  /** Plain value for sorting and filtering. */
  value: (row: T) => string | number | null | undefined;
  render?: (row: T) => ReactNode;
  filter?: 'text' | 'select';
  /** What the column becomes in the cards of a small screen; without it, it is left out there. */
  card?: 'title' | 'badge' | 'line';
}
export interface RowAction<T> { label: string; icon?: ReactNode; color?: string; onClick: (row: T) => void; hidden?: (row: T) => boolean }
interface Props<T> {
  rows: T[]; columns: Column<T>[]; id: (row: T) => string; loading?: boolean; empty?: string;
  onOpen?: (row: T) => void; openLabel?: string; actions?: RowAction<T>[];
  /** Either one turns on the tick boxes. */
  bulk?: { label: string; onClick: (rows: T[]) => void }[]; onBulkDelete?: (rows: T[]) => void;
}
const cmp = (a: unknown, b: unknown) => (typeof a === 'number' && typeof b === 'number' ? a - b : String(a ?? '').localeCompare(String(b ?? ''), undefined, { numeric: true }));

/** The one table for every list. */
export function DataTable<T>(p: Props<T>) {
  const { t } = useTranslation();
  const small = useMediaQuery('(max-width: 62em)');
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [sort, setSort] = useState<DataTableSortStatus<T>>({ columnAccessor: p.columns[0].key, direction: 'asc' });
  const [ticked, setTicked] = useState<string[]>([]);
  const col = (k: string) => p.columns.find((c) => c.key === k);
  const rows = useMemo(() => {
    const kept = p.rows.filter((r) => Object.entries(filters).every(([k, f]) => {
      const v = String(col(k)?.value(r) ?? '');
      return !f || (col(k)?.filter === 'select' ? v === f : v.toLowerCase().includes(f.toLowerCase()));
    }));
    const by = col(String(sort.columnAccessor));
    return by ? kept.sort((a, b) => (sort.direction === 'asc' ? 1 : -1) * cmp(by.value(a), by.value(b))) : kept;
  }, [p.rows, p.columns, filters, sort]);
  const selectable = !!p.onBulkDelete || !!p.bulk?.length;
  const chosen = p.rows.filter((r) => ticked.includes(p.id(r)));
  const active = Object.entries(filters).filter(([, v]) => v);
  const set = (k: string, v: string) => setFilters((f) => ({ ...f, [k]: v }));

  const control = (c: Column<T>) => (c.filter === 'select'
    ? <Select size="xs" clearable data={[...new Set(p.rows.map((r) => String(c.value(r) ?? '')))].filter(Boolean).sort(cmp)} value={filters[c.key] || null} onChange={(v) => set(c.key, v ?? '')} placeholder={c.title} aria-label={c.title} />
    : <TextInput size="xs" value={filters[c.key] ?? ''} onChange={(e) => set(c.key, e.currentTarget.value)} placeholder={c.title} aria-label={c.title} />);
  const buttons = (row: T) => {
    const more = (p.actions ?? []).filter((a) => !a.hidden?.(row));
    return (
      <Group gap={4} wrap="nowrap" justify="flex-end" onClick={(e) => e.stopPropagation()}>
        {p.onOpen && <Button size="compact-sm" variant="light" onClick={() => p.onOpen!(row)}>{p.openLabel ?? t('common.edit')}</Button>}
        {more.length > 0 && (
          <Menu position="bottom-end" withinPortal>
            <Menu.Target><ActionIcon variant="subtle" aria-label={t('common.moreActions')}><IconDotsVertical size={16} /></ActionIcon></Menu.Target>
            <Menu.Dropdown>{more.map((a) => <Menu.Item key={a.label} color={a.color} leftSection={a.icon} onClick={() => a.onClick(row)}>{a.label}</Menu.Item>)}</Menu.Dropdown>
          </Menu>
        )}
      </Group>
    );
  };
  const toolbar = (active.length > 0 || chosen.length > 0) && (
    <Group gap="md" mb="xs">
      {chosen.length > 0 && (
        <Group gap="xs">
          <Text size="sm">{t('common.selected', { count: chosen.length })}</Text>
          {p.bulk?.map((b) => <Button key={b.label} size="compact-sm" onClick={() => b.onClick(chosen)}>{b.label}</Button>)}
          {p.onBulkDelete && <Button size="compact-sm" variant="light" color="red" onClick={() => p.onBulkDelete!(chosen)}>{t('common.delete')}</Button>}
          <Button size="compact-sm" variant="subtle" onClick={() => setTicked([])}>{t('common.clearSelection')}</Button>
        </Group>
      )}
      {active.length > 0 && (
        <Group gap="xs">
          <IconFilter size={14} />
          {active.map(([k, v]) => <Badge key={k} variant="light" rightSection={<CloseButton size={12} aria-label={t('common.clear')} onClick={() => set(k, '')} />}>{col(k)?.title}: {v}</Badge>)}
          <Button size="compact-xs" variant="subtle" onClick={() => setFilters({})}>{t('common.clearAll')}</Button>
        </Group>
      )}
    </Group>
  );
  const nothing = <Text size="sm" c="dimmed" ta="center" py="md">{p.empty ?? t('common.empty')}</Text>;
  const show = (c: Column<T>, r: T) => (c.render ? c.render(r) : String(c.value(r) ?? ''));

  if (small) {
    const title = p.columns.find((c) => c.card === 'title') ?? p.columns[0], badge = p.columns.find((c) => c.card === 'badge');
    return (
      <Stack gap="xs">
        <Group gap="xs">{p.columns.filter((c) => c.filter).map((c) => <div key={c.key} style={{ flex: '1 1 140px' }}>{control(c)}</div>)}</Group>
        {toolbar}
        {rows.length === 0 && (p.loading ? <Center py="md"><Loader size="sm" /></Center> : nothing)}
        {rows.map((r) => (
          <Card key={p.id(r)} withBorder padding="sm" onClick={() => p.onOpen?.(r)} style={{ cursor: p.onOpen && 'pointer' }}>
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              {selectable && <Checkbox aria-label={t('common.select')} checked={ticked.includes(p.id(r))} onClick={(e) => e.stopPropagation()} onChange={(e) => setTicked(e.currentTarget.checked ? [...ticked, p.id(r)] : ticked.filter((x) => x !== p.id(r)))} />}
              <Stack gap={2} style={{ minWidth: 0, flex: 1 }}>
                <Text fw={600} component="div">{show(title, r)}</Text>
                {p.columns.filter((c) => c.card === 'line').map((c) => <Text key={c.key} size="sm" c="dimmed" component="div">{c.title}: {show(c, r)}</Text>)}
              </Stack>
              <Group gap="xs" wrap="nowrap">{badge && show(badge, r)}{buttons(r)}</Group>
            </Group>
          </Card>
        ))}
      </Stack>
    );
  }
  return (
    <div>
      {toolbar}
      <Table<T>
        withTableBorder borderRadius="md" striped highlightOnHover pinFirstColumn pinLastColumn
        minHeight={rows.length ? undefined : 150} fetching={p.loading} customLoader={<Loader size="sm" />} emptyState={p.loading ? <span /> : nothing}
        records={rows} idAccessor={(r) => p.id(r)} sortStatus={sort} onSortStatusChange={setSort}
        selectedRecords={selectable ? chosen : undefined} onSelectedRecordsChange={selectable ? (r) => setTicked(r.map(p.id)) : undefined}
        onRowClick={p.onOpen ? ({ record }) => p.onOpen!(record) : undefined}
        columns={[
          ...p.columns.map((c) => ({ accessor: c.key, title: c.title, sortable: true, render: (r: T) => show(c, r), filter: c.filter && control(c), filtering: !!filters[c.key] })),
          ...(p.onOpen || p.actions?.length ? [{ accessor: '__actions', title: '', width: 150, textAlign: 'right' as const, render: buttons }] : []),
        ]}
      />
    </div>
  );
}
```

### Links between items

```tsx
// src/kit/Links.tsx
import { closestCenter, DndContext, KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors } from '@dnd-kit/core';
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { ActionIcon, Badge, Button, Group, Menu, Paper, Popover, Select, Stack, Text, TextInput, UnstyledButton, type SelectProps } from '@mantine/core';
import { IconArrowDown, IconArrowUp, IconChevronDown, IconGripVertical, IconPencil, IconPlus, IconX } from '@tabler/icons-react';
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useEditor } from './EditorStack';
import { ColorDot } from './parts';

export interface Option { value: string; label: string; color?: string; /** Tells items apart, such as a type. */ hint?: string }
const byName = (a: Option, b: Option) => a.label.localeCompare(b.label, undefined, { numeric: true });

/** One linked item: choose it, open it, or make a new one that is chosen after its Save. */
export function PickLink({ kind, options, value, onChange, readOnly, mayCreate = true, ...rest }: { kind: string; options: Option[]; value?: string; onChange: (id?: string) => void; readOnly?: boolean; mayCreate?: boolean } & Pick<SelectProps, 'label' | 'description' | 'error' | 'placeholder' | 'aria-label'>) {
  const editor = useEditor();
  const { t } = useTranslation();
  return (
    <Group gap="xs" align="flex-start" className="ui-row" wrap="nowrap">
      <Select {...rest} searchable clearable disabled={readOnly} style={{ flex: 1 }} data={[...options].sort(byName).map((o) => ({ value: o.value, label: o.label }))} value={value ?? null} onChange={(v) => onChange(v ?? undefined)} />
      {value && <ActionIcon variant="default" size="lg" aria-label={t('common.open')} title={t('common.open')} onClick={() => editor.open(kind, value)}><IconPencil size={16} /></ActionIcon>}
      {!readOnly && mayCreate && <Button variant="light" leftSection={<IconPlus size={14} />} onClick={() => editor.open(kind, null, (id) => onChange(id))}>{t('links.new')}</Button>}
    </Group>
  );
}

/** Several linked items. `ordered`: the order counts, so rows have a handle, a number and arrows. */
export function LinkList({ kind, options, value, onChange, ordered, readOnly, mayCreate = true, extra }: { kind: string; options: Option[]; value: string[]; onChange: (ids: string[]) => void; ordered?: boolean; readOnly?: boolean; mayCreate?: boolean; /** More fields of the link itself, in its row. */ extra?: (id: string) => ReactNode }) {
  const editor = useEditor();
  const { t } = useTranslation();
  const [find, setFind] = useState('');
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const known = new Map(options.map((o) => [o.value, o]));
  const linked = value.map((id): Option => known.get(id) ?? { value: id, label: '…' });
  const rows = ordered ? linked : [...linked].sort(byName);
  const free = options.filter((o) => !value.includes(o.value)).sort(byName);
  const move = (from: number, to: number) => onChange(arrayMove(value, from, to));
  return (
    <div>
      {!readOnly && (
        <Menu position="bottom-start" withinPortal onClose={() => setFind('')}>
          <Menu.Target><Button variant="default" mb="xs" leftSection={<IconPlus size={16} />} rightSection={<IconChevronDown size={14} />}>{t('links.link')}</Button></Menu.Target>
          <Menu.Dropdown mah={320} style={{ overflowY: 'auto' }}>
            {free.length > 8 && <TextInput size="xs" m={4} placeholder={t('links.find')} aria-label={t('links.find')} value={find} onChange={(e) => setFind(e.currentTarget.value)} />}
            {free.filter((o) => o.label.toLowerCase().includes(find.trim().toLowerCase())).map((o) => (
              <Menu.Item key={o.value} leftSection={<ColorDot color={o.color} />} rightSection={o.hint && <Text size="xs" c="dimmed">{o.hint}</Text>} onClick={() => onChange([...value, o.value])}>{o.label}</Menu.Item>
            ))}
            {free.length === 0 && <Menu.Label>{options.length ? t('links.nothingToLink') : t('links.none')}</Menu.Label>}
            {mayCreate && <><Menu.Divider /><Menu.Item leftSection={<IconPlus size={14} />} onClick={() => editor.open(kind, null, (id) => onChange([...value, id]))}>{t('links.createNew')}</Menu.Item></>}
          </Menu.Dropdown>
        </Menu>
      )}
      <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={({ active, over }) => { if (over && over.id !== active.id) move(value.indexOf(String(active.id)), value.indexOf(String(over.id))); }}>
        <SortableContext items={rows.map((o) => o.value)} strategy={verticalListSortingStrategy} disabled={readOnly || !ordered}>
          {rows.map((o, i) => (
            <Row key={o.value} o={o} at={i} last={i === rows.length - 1} ordered={ordered} readOnly={readOnly} extra={extra?.(o.value)}
              onOpen={() => editor.open(kind, o.value)} onMove={(to) => move(i, to)} onRemove={() => onChange(value.filter((x) => x !== o.value))} />
          ))}
        </SortableContext>
      </DndContext>
      {rows.length === 0 && <Text size="sm" c="dimmed">{t('links.empty')}</Text>}
    </div>
  );
}

function Row({ o, at, last, ordered, readOnly, extra, onOpen, onMove, onRemove }: { o: Option; at: number; last: boolean; ordered?: boolean; readOnly?: boolean; extra?: ReactNode; onOpen: () => void; onMove: (to: number) => void; onRemove: () => void }) {
  const { t } = useTranslation();
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: o.value, disabled: readOnly || !ordered });
  return (
    <Paper ref={setNodeRef} withBorder p="xs" mb={6} style={{ transform: CSS.Transform.toString(transform), transition, opacity: isDragging ? 0.6 : 1 }}>
      <Group gap="xs" wrap={extra ? 'wrap' : 'nowrap'}>
        {ordered && <><ActionIcon variant="subtle" color="gray" aria-label={t('links.drag')} disabled={readOnly} style={{ touchAction: 'none', cursor: 'grab' }} {...attributes} {...listeners}><IconGripVertical size={16} /></ActionIcon><Badge variant="light" circle>{at + 1}</Badge></>}
        <ColorDot color={o.color} />
        <UnstyledButton onClick={onOpen} style={{ flex: '1 1 120px', minWidth: 0 }}><Text size="sm" truncate>{o.label}</Text></UnstyledButton>
        {o.hint && <Badge size="sm" variant="light" color="gray" tt="none">{o.hint}</Badge>}
        {extra}
        {!readOnly && (
          <Group gap="xs" wrap="nowrap" ml="auto">
            {ordered && <><ActionIcon variant="subtle" aria-label={t('links.up')} disabled={at === 0} onClick={() => onMove(at - 1)}><IconArrowUp size={16} /></ActionIcon>
              <ActionIcon variant="subtle" aria-label={t('links.down')} disabled={last} onClick={() => onMove(at + 1)}><IconArrowDown size={16} /></ActionIcon></>}
            <ActionIcon variant="subtle" color="red" aria-label={t('links.remove')} onClick={onRemove}><IconX size={16} /></ActionIcon>
          </Group>
        )}
      </Group>
    </Paper>
  );
}

export interface Use { kind: string; id: string; name: string }
/** How many items use this one; a click lists them by kind, and each opens. */
export function UsedBy({ uses }: { uses: Use[] }) {
  const editor = useEditor();
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  if (!uses.length) return <Text size="sm" c="dimmed" span>0</Text>;
  return (
    <Popover opened={open} onChange={setOpen} position="bottom-start" withArrow shadow="md" withinPortal>
      <Popover.Target><Badge component="button" type="button" variant="light" style={{ cursor: 'pointer' }} aria-label={t('links.usedByCount', { count: uses.length })} onClick={(e) => { e.stopPropagation(); setOpen((x) => !x); }}>{uses.length}</Badge></Popover.Target>
      <Popover.Dropdown p="xs" onClick={(e) => e.stopPropagation()}>
        {[...new Set(uses.map((u) => u.kind))].map((k) => (
          <Stack key={k} gap={2}>
            <Text size="xs" c="dimmed">{t(`kind.${k}.many`)}</Text>
            {uses.filter((u) => u.kind === k).map((u) => <Button key={u.id} size="compact-sm" variant="subtle" justify="flex-start" onClick={() => { setOpen(false); editor.open(u.kind, u.id); }}>{u.name}</Button>)}
          </Stack>
        ))}
      </Popover.Dropdown>
    </Popover>
  );
}
```

### Help: articles, reader and slide-out

The articles are Markdown files in `docs/guide/` beside `src/`. They are built into the app, so the help always fits the version. Links between them are normal relative links, so they work on GitHub too.

```md
<!-- docs/guide/index.md: its headings and links are the contents on the left -->
# Help

This app keeps track of projects and who does what. New here? Read [Getting started](getting-started.md).

## First steps

- [Getting started](getting-started.md)

## Every day

- [Projects](projects.md)
- [People](people.md)

## Settings

- [Personal settings](personal-settings.md)
```

```md
<!-- docs/guide/getting-started.md -->
# Getting started

The dashboard shows what is going on and what waits for you. Everything else is a list: a click on a row opens it.

## Your first project

1. Open **Projects** and press **New project**.
2. Give it a name and link its [tasks](projects.md#tasks). Tasks that don't exist yet can be made right there.
3. Press **Save**.
```

```md
<!-- docs/guide/projects.md -->
# Projects

A project holds tasks in the order they are done.

## Create a project

Only the name is needed. The color is a dot beside the name in every list.

| Status | Meaning |
| --- | --- |
| Active | Somebody works on it |
| Waiting | It needs something first |

## Tasks

**Link** adds a task that exists. **Create new…** at the end of the menu makes one and links it once you save it. Drag the rows into the order they are done.

> **Example:** Garden plan has *Dig beds* first and *Plant trees* second.

> **Warning:** Deleting a task removes it from every project. The ✕ in the list only removes the link.

Who does a task is chosen in the task. See [People](people.md).
```

```md
<!-- docs/guide/personal-settings.md -->
# Personal settings

What you choose here is only for you.

## Language

English, French, German or Italian. The whole app changes at once.

## Theme

Without a choice the app is light or dark like your device.
```

```md
<!-- docs/guide/people.md -->
# People

Everyone who can be given a task.

## Contact

The email address is where messages about a task go.
```

```ts
// src/help/topics.ts
/** The article and heading for every page and tab (`page` or `page/tab`). */
export const PAGE_HELP: Record<string, string> = {
  dashboard: 'getting-started.md',
  projects: 'projects.md',
  tasks: 'projects.md#tasks',
  people: 'people.md',
  'settings/personal': 'personal-settings.md',
};
/** For every editor by kind, and `kind/tab` where a tab has a part of its own. */
export const EDITOR_HELP: Record<string, string> = {
  project: 'projects.md#create-a-project',
  'project/tasks': 'projects.md#tasks',
  task: 'projects.md#tasks',
  person: 'people.md#contact',
};
export const pageHelp = (page: string, tab?: string) => PAGE_HELP[tab ? `${page}/${tab}` : page] ?? 'index.md';
export const editorHelp = (kind: string, tab?: string) => (tab && EDITOR_HELP[`${kind}/${tab}`]) || EDITOR_HELP[kind] || 'index.md';
```

```ts
// src/help/docs.ts
import GithubSlugger from 'github-slugger';
import MiniSearch from 'minisearch';

const ROOT = '../../docs/guide/';
const files = import.meta.glob('../../docs/guide/*.md', { query: '?raw', import: 'default' }) as Record<string, () => Promise<string>>;
const pictures = import.meta.glob('../../docs/guide/images/*.{webp,png,jpg,svg}', { query: '?url', import: 'default', eager: true }) as Record<string, string>;

export const HOME = 'index.md';
export const allDocs = Object.keys(files).map((f) => f.slice(ROOT.length));
export const docExists = (path: string) => ROOT + path in files;
export const loadDoc = (path: string): Promise<string> => files[ROOT + path]?.() ?? Promise.reject(new Error(path));

/** An article, with or without a heading: projects.md#tasks. */
export interface Target { path: string; hash: string }
export const target = (to: string): Target => { const [path, hash = ''] = to.split('#'); return { path: path || HOME, hash }; };
/** Its address in the reader: /help/projects#tasks. */
export const helpHref = ({ path, hash }: Target) => `/help/${path.replace(/\.md$/, '')}${hash ? `#${hash}` : ''}`;

/** What a link or picture in an article leads to. */
export function resolve(from: string, href: string): { doc?: Target; url?: string } {
  if (/^[a-z][a-z+.-]*:/i.test(href)) return { url: href };
  const at = new URL(href, `https://docs/${from}`), path = decodeURIComponent(at.pathname.slice(1));
  return docExists(path) ? { doc: { path, hash: at.hash.slice(1) } } : { url: pictures[ROOT + path] };
}

export interface Section { id: string; path: string; hash: string; title: string; heading: string; text: string }
/** Cuts an article at its headings. */
export function sections(path: string, text: string): Section[] {
  const slug = new GithubSlugger(), out: Section[] = [];
  let code = false, title = '';
  for (const line of text.split('\n')) {
    if (/^\s*```/.test(line)) code = !code;
    const h = code ? null : /^(#{1,6})\s+(.*?)\s*#*$/.exec(line);
    if (h) {
      const heading = h[2].replace(/[`*]|\[([^\]]*)\]\([^)]*\)/g, '$1'), hash = slug.slug(heading);
      title ||= heading;
      out.push({ id: `${path}#${hash}`, path, hash, title, heading, text: '' });
    } else if (out.length) out[out.length - 1].text += `${line}\n`;
  }
  return out;
}

const plain = (md: string) => md.replace(/!\[[^\]]*\]\([^)]*\)/g, ' ').replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/```\w*|^\s*[-*>]\s|[*`|]|:?-{3,}:?/gm, ' ').replace(/\s+/g, ' ').trim();
let index: Promise<{ find: (q: string) => Section[] }> | undefined;
/** Searches all articles; they are fetched at the first search. */
export function searchIndex() {
  index ??= (async () => {
    const all = (await Promise.all(allDocs.map(async (p) => sections(p, await loadDoc(p))))).flat().map((s) => ({ ...s, text: plain(s.text) }));
    const byId = new Map(all.map((s) => [s.id, s]));
    const mini = new MiniSearch<Section>({ fields: ['heading', 'title', 'text'], searchOptions: { boost: { heading: 4, title: 2 }, prefix: true, fuzzy: 0.15, combineWith: 'AND' } });
    mini.addAll(all);
    return { find: (q: string) => mini.search(q).slice(0, 20).map((r) => byId.get(r.id as string)!) };
  })();
  index.catch(() => { index = undefined; });
  return index;
}
```

```tsx
// src/help/HelpDoc.tsx
import { Alert, Anchor, Image, Loader, Modal, ScrollArea, Table, Text, Typography } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { isValidElement, useEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react';
import Markdown, { type Components } from 'react-markdown';
import rehypeSlug from 'rehype-slug';
import remarkGfm from 'remark-gfm';
import { useTranslation } from 'react-i18next';
import { helpHref, loadDoc, resolve, type Target } from './docs';
import { useEscape } from './escape';

/** Headings get ids of their own, so that an article beside a page can't clash with it. */
const PREFIX = 'help-';
/** A plain click stays in the app; with Ctrl or the middle button the browser opens a tab as usual. */
export const plainClick = (e: MouseEvent) => e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
const words = (n: ReactNode): string => (typeof n === 'string' ? n : Array.isArray(n) ? n.map(words).join('') : isValidElement<{ children?: ReactNode }>(n) ? words(n.props.children) : '');

/** One article, for the reader and the slide-out alike. Links between articles call `onOpen`. */
export function HelpDoc({ path, hash, onOpen }: Target & { onOpen: (t: Target) => void }) {
  const { t, i18n } = useTranslation();
  const box = useRef<HTMLDivElement>(null);
  const [large, setLarge] = useState<{ src: string; alt: string } | null>(null);
  useEscape(!!large, () => setLarge(null));
  const q = useQuery({ queryKey: ['help', path], queryFn: () => loadDoc(path), staleTime: Infinity, retry: false });
  useEffect(() => {
    if (!q.data) return;
    const at = hash && box.current?.querySelector(`#${CSS.escape(PREFIX + hash)}`);
    (at || box.current)?.scrollIntoView({ block: 'start' });
  }, [q.data, path, hash]);
  if (q.error) return <Text c="red">{t('help.missing')}</Text>;
  if (!q.data) return <Loader size="sm" />;
  const parts: Components = {
    a: ({ href = '', children }) => {
      const to = resolve(path, href);
      if (to.doc) return <Anchor href={helpHref(to.doc)} onClick={(e) => { if (plainClick(e)) { e.preventDefault(); onOpen(to.doc!); } }}>{children}</Anchor>;
      return to.url ? <Anchor href={to.url} target="_blank" rel="noreferrer">{children}</Anchor> : <>{children}</>;
    },
    img: ({ src = '', alt = '' }) => {
      const url = resolve(path, String(src)).url;
      return url && <button type="button" className="ui-help-picture" title={t('help.enlarge')} onClick={() => setLarge({ src: url, alt })}><img src={url} alt={alt} loading="lazy" /></button>;
    },
    table: ({ children }) => <ScrollArea type="auto" offsetScrollbars="x"><Table striped withTableBorder mb="md">{children}</Table></ScrollArea>,
    blockquote: ({ children }) => <Alert variant="light" color={/^\s*Warning/.test(words(children)) ? 'orange' : 'blue'} mb="md" className="ui-help-note">{children}</Alert>,
  };
  return (
    <div ref={box} className="ui-help">
      {!i18n.language.startsWith('en') && <Text size="xs" c="dimmed" mb="xs">{t('help.english')}</Text>}
      <Typography lang="en"><Markdown skipHtml remarkPlugins={[remarkGfm]} rehypePlugins={[[rehypeSlug, { prefix: PREFIX }]]} components={parts}>{q.data}</Markdown></Typography>
      <Modal opened={!!large} onClose={() => setLarge(null)} size="auto" title={large?.alt} centered zIndex={950} closeOnEscape={false}>
        {large && <Image src={large.src} alt={large.alt} fit="contain" mah="80vh" />}
      </Modal>
    </div>
  );
}
```

```ts
// src/help/escape.ts
import { useEffect, useRef } from 'react';

// Every open window listens for Escape. This listener is there before any of them, so that one press
// closes only what lies on top: the help over an editor, or the text of an (i).
const open: (() => void)[] = [];
window.addEventListener('keydown', (e) => {
  if (e.key !== 'Escape' || e.isComposing || !open.length) return;
  e.stopImmediatePropagation();
  e.preventDefault();
  open.at(-1)!();
}, true);

/** Closes something with Escape, and nothing under it. */
export function useEscape(active: boolean, close: () => void) {
  const now = useRef(close);
  useEffect(() => { now.current = close; });
  useEffect(() => {
    if (!active) return;
    const f = () => now.current();
    open.push(f);
    return () => void open.splice(open.indexOf(f), 1);
  }, [active]);
}
```

```tsx
// src/help/help.tsx
import { ActionIcon, Anchor, Button, Drawer, Group, Popover, Text } from '@mantine/core';
import { IconArrowLeft, IconExternalLink, IconHelpCircle, IconInfoCircle } from '@tabler/icons-react';
import { createContext, useContext, useMemo, useState, type MouseEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { helpHref, target, type Target } from './docs';
import { useEscape } from './escape';
import { HelpDoc, plainClick } from './HelpDoc';

const Ctx = createContext<{ show: (to: string) => void }>({ show: () => {} });
/** useHelp().show('projects.md#tasks') slides an article out. */
export const useHelp = () => useContext(Ctx);
/** The article about the page or editor around a field, for the link in its (i). */
const Topic = createContext('');
export const HelpTopic = Topic.Provider;

/** The slide-out. Around the whole app, so that it lies over pages and editors. */
export function HelpProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [seen, setSeen] = useState<Target[]>([]);
  const [opened, setOpened] = useState(false);
  const now = seen.at(-1);
  useEscape(opened, () => setOpened(false));
  const api = useMemo(() => ({ show: (to: string) => { setSeen([target(to)]); setOpened(true); } }), []);
  return (
    <Ctx.Provider value={api}>
      {children}
      <Drawer opened={opened} onClose={() => setOpened(false)} position="right" size="lg" closeOnEscape={false} zIndex={900} overlayProps={{ backgroundOpacity: 0.25 }}
        title={
          <Group gap="xs">
            {seen.length > 1 && <ActionIcon variant="subtle" aria-label={t('common.back')} onClick={() => setSeen((s) => s.slice(0, -1))}><IconArrowLeft size={18} /></ActionIcon>}
            <Text fw={600}>{t('nav.help')}</Text>
            {now && <Button component="a" href={helpHref(now)} target="_blank" size="compact-sm" variant="subtle" rightSection={<IconExternalLink size={14} />}>{t('help.newTab')}</Button>}
          </Group>
        }>
        {now && <HelpDoc {...now} onOpen={(to) => setSeen((s) => [...s, to])} />}
      </Drawer>
    </Ctx.Provider>
  );
}

/** Slides out the article about this place. `icon`: only the question mark, for window headers. */
export function HelpLink({ to, icon }: { to: string; icon?: boolean }) {
  const { t } = useTranslation();
  const { show } = useHelp();
  const go = { href: helpHref(target(to)), onClick: (e: MouseEvent) => { if (plainClick(e)) { e.preventDefault(); show(to); } } };
  return icon
    ? <ActionIcon component="a" variant="subtle" aria-label={t('nav.help')} title={t('nav.help')} {...go}><IconHelpCircle size={18} /></ActionIcon>
    : <Button component="a" variant="subtle" size="compact-sm" leftSection={<IconHelpCircle size={16} />} style={{ flexShrink: 0 }} {...go}>{t('nav.help')}</Button>;
}

/** The (i) that explains one field with the text `info.<id>`. It sits inside a <label>, which must not react to it. */
export function Info({ id }: { id: string }) {
  const { t } = useTranslation();
  const { show } = useHelp();
  const topic = useContext(Topic);
  const [opened, setOpened] = useState(false);
  useEscape(opened, () => setOpened(false));
  return (
    <Popover width={300} position="top" withArrow shadow="md" opened={opened} onChange={setOpened} withinPortal>
      <Popover.Target>
        <ActionIcon variant="transparent" size={18} color="gray" className="ui-info" aria-label={t('help.what')} onClick={(e) => { e.preventDefault(); e.stopPropagation(); setOpened((o) => !o); }}><IconInfoCircle size={15} /></ActionIcon>
      </Popover.Target>
      <Popover.Dropdown onClick={(e) => e.stopPropagation()}>
        <Text size="sm" fw={400}>{t(`info.${id}`)}</Text>
        {topic && <Anchor size="xs" href={helpHref(target(topic))} onClick={(e) => { if (plainClick(e)) { e.preventDefault(); setOpened(false); show(topic); } }}>{t('help.more')}</Anchor>}
      </Popover.Dropdown>
    </Popover>
  );
}
/** <TextInput {...info('color', t('f.color'))} /> shows the text `info.color`. */
export const info = (id: string, label: string) => ({ label: <>{label}<Info id={id} /></>, 'aria-label': label });
```

```tsx
// src/help/HelpPage.tsx
import { Anchor, Box, Button, Drawer, Group, NavLink, Paper, ScrollArea, Stack, Text, TextInput } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { useQuery } from '@tanstack/react-query';
import { IconArrowLeft, IconList, IconSearch } from '@tabler/icons-react';
import { useLocation, useNavigate, useRouter } from '@tanstack/react-router';
import { useMemo, useState, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { helpHref, HOME, loadDoc, resolve, searchIndex, sections, type Target } from './docs';
import { HelpDoc, plainClick } from './HelpDoc';

/** The articles that index.md links to, under its headings. */
const contents = (md: string) => sections(HOME, md).slice(1).map((s) => ({
  title: s.heading,
  docs: [...s.text.matchAll(/\[([^\]]+)\]\(([^)#\s]+\.md)\)/g)].flatMap((m) => { const d = resolve(HOME, m[2]).doc; return d ? [{ title: m[1], path: d.path }] : []; }),
})).filter((s) => s.docs.length);

/** The reader: contents on the left, the article, its headings on the right, and search. */
export function HelpPage() {
  const { t } = useTranslation();
  const nav = useNavigate(), router = useRouter(), at = useLocation();
  const name = decodeURIComponent(at.pathname.replace(/^\/help\/?/, ''));
  const path = name ? `${name}.md` : HOME;
  const [q, setQ] = useState(''), [listed, setListed] = useState(false);
  const [wanted] = useDebouncedValue(q.trim(), 150);
  const home = useQuery({ queryKey: ['help', HOME], queryFn: () => loadDoc(HOME), staleTime: Infinity }).data;
  const doc = useQuery({ queryKey: ['help', path], queryFn: () => loadDoc(path), staleTime: Infinity, retry: false }).data;
  const hits = useQuery({ queryKey: ['help-search', wanted], enabled: wanted.length > 1, queryFn: async () => (await searchIndex()).find(wanted) }).data;
  const list = useMemo(() => (home ? contents(home) : []), [home]);
  const heads = useMemo(() => (doc ? sections(path, doc) : []), [doc, path]);
  const open = (to: Target) => { setQ(''); setListed(false); void nav({ href: helpHref(to) }); };
  const link = (to: Target) => ({ href: helpHref(to), onClick: (e: MouseEvent) => { if (plainClick(e)) { e.preventDefault(); open(to); } } });
  const bookmarks = list.map((s) => (
    <div key={s.title}>
      <Text size="xs" c="dimmed" tt="uppercase" px="xs" pt="sm" pb={4}>{s.title}</Text>
      {s.docs.map((d) => <NavLink key={d.path} {...link({ path: d.path, hash: '' })} label={d.title} active={d.path === path} py={4} />)}
    </div>
  ));
  return (
    <Stack>
      <Drawer opened={listed} onClose={() => setListed(false)} title={t('help.contents')} size="xs">{bookmarks}</Drawer>
      <Group wrap="wrap">
        <Button variant="default" size="xs" leftSection={<IconArrowLeft size={14} />} onClick={() => router.history.back()}>{t('common.back')}</Button>
        <Button variant="default" size="xs" hiddenFrom="lg" leftSection={<IconList size={14} />} onClick={() => setListed(true)}>{t('help.contents')}</Button>
        <TextInput size="xs" type="search" flex={1} miw={200} maw={420} leftSection={<IconSearch size={14} />} placeholder={t('help.search')} aria-label={t('help.search')} value={q} onChange={(e) => setQ(e.currentTarget.value)} />
      </Group>
      {wanted.length > 1 && hits && (
        <Paper withBorder p="xs">
          {hits.length === 0 && <Text size="sm" c="dimmed">{t('search.none')}</Text>}
          {hits.map((h) => <NavLink key={h.id} {...link(h)} label={h.heading === h.title ? h.title : `${h.title} › ${h.heading}`} description={h.text.slice(0, 160)} />)}
        </Paper>
      )}
      <Group align="flex-start" wrap="nowrap" gap="xl">
        <Box visibleFrom="lg" w={230} component="nav" aria-label={t('help.contents')} style={{ flexShrink: 0, position: 'sticky', top: 68 }}>
          <ScrollArea.Autosize mah="calc(100dvh - 90px)">
            {bookmarks}
          </ScrollArea.Autosize>
        </Box>
        <Box flex={1} miw={0}><HelpDoc path={path} hash={at.hash} onOpen={open} /></Box>
        {heads.length > 2 && (
          <Stack visibleFrom="xl" gap={4} w={200} style={{ flexShrink: 0, position: 'sticky', top: 68 }}>
            <Text size="xs" c="dimmed" tt="uppercase">{t('help.onThisPage')}</Text>
            {heads.slice(1).map((h) => <Anchor key={h.hash} size="xs" {...link(h)}>{h.heading}</Anchor>)}
          </Stack>
        )}
      </Group>
    </Stack>
  );
}
```

```ts
// src/help/help.test.ts
import { expect, it } from 'vitest';
import { tree } from '../app/tree';
import { editorKinds } from '../kit/EditorStack';
import { allDocs, docExists, HOME, loadDoc, resolve, sections, target } from './docs';
import { EDITOR_HELP, PAGE_HELP } from './topics';

const headings = async (path: string) => new Set(sections(path, await loadDoc(path)).map((s) => s.hash));
const found = async (to: string) => { const { path, hash } = target(to); return docExists(path) && (!hash || (await headings(path)).has(hash)); };

it('has help for every page, tab and editor', () => {
  const pages = tree.flatMap((g) => g.pages).filter((p) => p.id !== 'help').flatMap((p) => p.tabs?.map((t) => `${p.id}/${t.id}`) ?? [p.id]);
  expect(pages.filter((p) => !PAGE_HELP[p])).toEqual([]);
  expect(editorKinds().filter((k) => !EDITOR_HELP[k])).toEqual([]);
});
it('names articles and headings that exist', async () => {
  const missing: string[] = [];
  for (const to of [...Object.values(PAGE_HELP), ...Object.values(EDITOR_HELP)]) if (!(await found(to))) missing.push(to);
  expect(missing).toEqual([]);
});
it('has no dead link or picture', async () => {
  const dead: string[] = [];
  for (const from of allDocs) {
    for (const [, bang, href] of (await loadDoc(from)).replace(/```[\s\S]*?```/g, '').matchAll(/(!?)\[[^\]]*\]\(([^)\s]+)\)/g)) {
      const { doc, url } = resolve(from, href);
      if (bang ? !url : doc ? !(await found(`${doc.path}#${doc.hash}`)) : !url) dead.push(`${from}: ${href}`);
    }
  }
  expect(dead).toEqual([]);
});
it('lists every article in the contents', async () => {
  const home = await loadDoc(HOME);
  expect(allDocs.filter((d) => d !== HOME && !home.includes(`](${d})`))).toEqual([]);
});
```

A server that delivers the built app must answer `/help/…` with `index.html`, like every other address of the app.

### Small parts

```tsx
// src/kit/parts.tsx
import { Box, Group, Progress, Text, TextInput, type TextInputProps } from '@mantine/core';
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

/** An item's colour before its name. */
export const ColorDot = ({ color }: { color?: string }) => (color ? <Box component="span" aria-hidden style={{ display: 'inline-block', width: 10, height: 10, borderRadius: '50%', background: color, flexShrink: 0 }} /> : null);
export const Named = ({ color, children }: { color?: string; children: ReactNode }) => <Group gap={6} wrap="nowrap"><ColorDot color={color} /><span>{children}</span></Group>;

/** A thin bar beside a number. `label` says the same in words. */
export function Bar({ parts, full, label }: { parts: { value: number; color: string }[]; full: number; label: string }) {
  if (full <= 0) return null;
  return <Progress.Root size={8} role="img" aria-label={label} title={label}>{parts.filter((x) => x.value > 0).map((x) => <Progress.Section key={x.color} withAria={false} value={Math.min(100, (100 * x.value) / full)} color={x.color} />)}</Progress.Root>;
}

/** Label left and dimmed, value right: the lines of a status card. */
export const Line = ({ label, children }: { label: string; children: ReactNode }) => <Group justify="space-between" gap="xs" wrap="nowrap"><Text size="sm" c="dimmed">{label}</Text><Text size="sm" ta="right" component="div">{children}</Text></Group>;

/** Answers with a code whose text is `err.<code>`, or '' when the text is fine. */
export type Rule = (v: string) => string;
/** Marks a wrong text once the field was left, and stops as soon as it is right. */
export function CheckedInput({ rule, error, ...p }: Omit<TextInputProps, 'value'> & { rule: Rule; value: string }) {
  const { t } = useTranslation();
  const [left, setLeft] = useState(!!p.value);
  const code = left ? rule(p.value) : '';
  return <TextInput {...p} error={error ?? (code ? t(`err.${code}`) : undefined)} onBlur={(e) => { setLeft(true); p.onBlur?.(e); }} />;
}
```

### Example: three kinds that link to each other

A project has ordered tasks, and a task has a person. This is the pattern for all linking: `registerEditor` for each kind, and `PickLink` or `LinkList` in the forms.

```ts
// src/app/data.ts
import { useSyncExternalStore } from 'react';

// Stands in for your API and react-query. Items hold only the ids of what they link to.
export interface Person { id: string; name: string; email: string }
export interface Task { id: string; name: string; personId?: string }
export interface Project { id: string; name: string; color: string; note: string; state: 'active' | 'waiting'; taskIds: string[] }
export interface Kinds { person: Person; task: Task; project: Project }
export type Kind = keyof Kinds;

let db: { [K in Kind]: Kinds[K][] } = {
  person: [{ id: 'p1', name: 'Sam', email: 'sam@example.com' }],
  task: [{ id: 't1', name: 'Dig beds', personId: 'p1' }, { id: 't2', name: 'Plant trees' }, { id: 't3', name: 'Paint walls' }],
  project: [
    { id: '1', name: 'Garden plan', color: '#2f9e44', note: '', state: 'active', taskIds: ['t1', 't2'] },
    { id: '2', name: 'Kitchen', color: '#1c7ed6', note: '', state: 'waiting', taskIds: ['t3'] },
  ],
};
const watchers = new Set<() => void>();
const change = (next: typeof db) => { db = next; watchers.forEach((f) => f()); };
const useDb = () => useSyncExternalStore((f) => { watchers.add(f); return () => watchers.delete(f); }, () => db);

export const useAll = <K extends Kind>(kind: K) => useDb()[kind];
export const find = <K extends Kind>(kind: K, id: string | null) => (db[kind] as Kinds[K][]).find((x) => x.id === id);
export const put = <K extends Kind>(kind: K, item: Kinds[K]) => change({ ...db, [kind]: [...(db[kind] as Kinds[K][]).filter((x) => x.id !== item.id), item] });
/** The items that link to one. */
export const usesOf = (kind: Kind, id: string) => [
  ...(kind === 'task' ? db.project.filter((p) => p.taskIds.includes(id)).map((p) => ({ kind: 'project', id: p.id, name: p.name })) : []),
  ...(kind === 'person' ? db.task.filter((t) => t.personId === id).map((t) => ({ kind: 'task', id: t.id, name: t.name })) : []),
];
/** Deletes items and the links to them. */
export const drop = (kind: Kind, ids: string[]) => change({
  person: db.person.filter((x) => kind !== 'person' || !ids.includes(x.id)),
  task: db.task.filter((x) => kind !== 'task' || !ids.includes(x.id)).map((t) => (kind === 'person' && t.personId && ids.includes(t.personId) ? { ...t, personId: undefined } : t)),
  project: db.project.filter((x) => kind !== 'project' || !ids.includes(x.id)).map((p) => (kind === 'task' ? { ...p, taskIds: p.taskIds.filter((t) => !ids.includes(t)) } : p)),
});
```

### Shared list, form state and rules

```tsx
// src/kit/ItemList.tsx
import { Button, Group, Stack } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPlus } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { drop, useAll, usesOf, type Kind, type Kinds } from '../app/data';
import { useConfirm } from './Confirm';
import { DataTable, type Column } from './DataTable';
import { useEditor } from './EditorStack';
import { UsedBy } from './Links';

/** The list page of a kind: new, open, delete with question, used by. */
export function ItemList<K extends Kind>({ kind, columns, usedBy = true }: { kind: K; columns: Column<Kinds[K]>[]; /** false: nothing can link to this kind. */ usedBy?: boolean }) {
  const { t } = useTranslation();
  const rows = useAll(kind) as Kinds[K][], editor = useEditor(), confirm = useConfirm();
  const remove = async (gone: Kinds[K][]) => {
    const ok = await confirm({
      title: t(`kind.${kind as Kind}.delete`, { count: gone.length }), body: gone.map((x) => x.name).join(', '),
      list: gone.flatMap((x) => usesOf(kind, x.id)).map((u) => `${u.name} (${t(`kind.${u.kind}.many`)})`), listTitle: t('confirm.removedFrom'),
      confirmLabel: t('common.delete'), danger: true,
    });
    if (!ok) return;
    drop(kind, gone.map((x) => x.id));
    notifications.show({ message: t('common.deleted'), color: 'green' });
  };
  const used: Column<Kinds[K]> = { key: 'used', title: t('links.usedBy'), card: 'line', value: (r) => usesOf(kind, r.id).length, render: (r) => <UsedBy uses={usesOf(kind, r.id)} /> };
  return (
    <Stack>
      <Group justify="flex-end"><Button leftSection={<IconPlus size={16} />} onClick={() => editor.open(kind, null)}>{t(`kind.${kind as Kind}.new`)}</Button></Group>
      <DataTable rows={rows} id={(r) => r.id} columns={usedBy ? [...columns, used] : columns} onOpen={(r) => editor.open(kind, r.id)} onBulkDelete={(r) => void remove(r)}
        actions={[{ label: t('common.delete'), color: 'red', onClick: (r) => void remove([r]) }]} />
    </Stack>
  );
}
```

```tsx
// src/kit/useDraft.tsx
import { notifications } from '@mantine/notifications';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { find, put, type Kind, type Kinds } from '../app/data';
import type { EditorProps } from './EditorStack';

/** The draft of one item: what every editor does the same way. */
export function useDraft<K extends Kind>(kind: K, { id, onClose, onSaved }: EditorProps, blank: Omit<Kinds[K], 'id'>, check: (d: Kinds[K]) => string[] = () => []) {
  const { t } = useTranslation();
  const [start] = useState(() => find(kind, id) ?? ({ ...blank, id: crypto.randomUUID() } as Kinds[K]));
  const [d, setD] = useState(start);
  const [refused, setRefused] = useState(false);
  const noName = d.name.trim() ? '' : 'name';
  const save = () => {
    const wrong = [noName, ...check(d)].filter(Boolean);
    if (wrong.length) {
      setRefused(true);
      notifications.show({ title: t('editor.notSaved'), message: wrong.map((w) => <div key={w}>{t(`err.${w}`)}</div>), color: 'red', autoClose: 10_000 });
      return;
    }
    put(kind, d);
    notifications.show({ message: t('common.saved'), color: 'green' });
    onSaved?.(d.id); // links it in the editor below, if that one asked for a new item
    onClose();
  };
  const set = (x: Partial<Kinds[K]>) => setD((o) => ({ ...o, ...x }));
  return {
    d, set,
    window: { title: d.name || t(`kind.${kind as Kind}.new`), dirty: JSON.stringify(d) !== JSON.stringify(start), onSave: save },
    name: { label: t('f.name'), required: true, 'data-autofocus': true, maxLength: 120, value: d.name, error: refused && noName && t(`err.${noName}`), onChange: (e: { currentTarget: { value: string } }) => set({ name: e.currentTarget.value } as Partial<Kinds[K]>) },
  };
}
```

```ts
// src/kit/rules.ts
import type { Rule } from './parts';

// What may be typed. A rule returns an error code (`err.<code>` in the catalogues), or '' if all is well.
export const email: Rule = (v) => (!v || /^\S+@\S+\.\S+$/.test(v) ? '' : 'email');
```

```md
<!-- docs/ui/components.md -->
# Components

Look here before writing one, and open a source file only to change it. A test fails if something in `src/kit` is missing here. One line each: what it is for, then how it is used.

| Need | Use |
| --- | --- |
| List page of a kind, with New, open, delete, *Used by* | `ItemList` `<ItemList kind="task" columns={[…]} />`; `usedBy={false}` if nothing links to it |
| Any other table | `DataTable` `<DataTable rows id columns onOpen actions onBulkDelete />`. A column: `key, title, value, render?, filter?: 'text' \| 'select', card?: 'title' \| 'badge' \| 'line'` |
| Form state, checks, saving and messages of an editor | `useDraft` `const { d, set, window, name } = useDraft('task', props, blank, check?)`; `name` goes into the name field, `window` into `EditorWindow` |
| Editor window with header, path, help, Save | `EditorWindow` `<EditorWindow {...window} tab? footer?>` |
| Make an editor known to all others | `registerEditor` `registerEditor('task', TaskEditor)`; `editorKinds` lists them |
| Open an editor from anywhere | `useEditor` `useEditor().open('task', id)`; `null` as id makes a new one |
| Holds the open editors (once, in the shell) | `EditorStack` |
| Field for one linked item | `PickLink` `<PickLink kind label value onChange options />` |
| Several linked items | `LinkList` `<LinkList kind value onChange options ordered? extra? />` |
| Where an item is used | `UsedBy` `<UsedBy uses={usesOf(kind, id)} />` |
| Question before deleting or losing something | `useConfirm` `if (await confirm({ title, body, list?, confirmLabel, danger? }))`; `ConfirmProvider` once, in the shell |
| Mark a setting or field for Ctrl+K | `Option` `<Option id="color">…</Option>`, the id also in `tree.tsx`; `WantedOption` carries the one to show |
| (i) on a field | `info` of `src/help/help.tsx`: `<TextInput {...info('email', t('f.email'))} />` |
| **?** that opens an article | `HelpLink` of `src/help/help.tsx`: `<HelpLink to="projects.md#tasks" />` |
| Input that is checked on leaving it | `CheckedInput` `<CheckedInput rule={email} value onChange />` |
| Rules for text | `email` of `src/kit/rules.ts`; add others there |
| Dates and numbers | `useFormat` `const { date, dateTime, number, relative } = useFormat()` |
| Name with its colour dot | `Named` `<Named color={r.color}>{r.name}</Named>`; the dot alone: `ColorDot` |
| Share of a whole | `Bar` `<Bar parts={[{ value, color }]} full label />` |
| Label left, value right, in a card | `Line` `<Line label={t('…')}>value</Line>` |

**Straight from Mantine:** buttons, text fields, `Select`, `Switch`, `Checkbox`, `SegmentedControl`, `Card`, `Fieldset`, `Stack`, `Group`, `SimpleGrid`, `Alert`, `Badge`, `Tabs`, `Menu`. **Not in pages:** `Modal`, `Drawer`, `Table`, `MultiSelect`, `TagsInput`; ESLint refuses them there.
```

```ts
// src/kit/kit.test.ts
import { expect, it } from 'vitest';
import list from '../../docs/ui/components.md?raw';

const code = Object.entries(import.meta.glob(['./*.ts*', '!./*.test.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>);
const names = code.flatMap(([, text]) => [...text.matchAll(/^export (?:function|const) (\w+)/gm)].map((m) => m[1]));

it('lists every shared component in docs/ui/components.md', () => expect(names.filter((n) => !list.includes(`\`${n}\``))).toEqual([]));
```

### Example pages

```tsx
// src/pages/Projects.tsx
import { Badge, ColorInput, Fieldset, SimpleGrid, Stack, Text, Textarea, TextInput } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { useAll } from '../app/data';
import { PALETTE } from '../app/themes';
import { info } from '../help/help';
import { EditorWindow, registerEditor, type EditorProps } from '../kit/EditorStack';
import { ItemList } from '../kit/ItemList';
import { LinkList } from '../kit/Links';
import { Option } from '../kit/Option';
import { Named } from '../kit/parts';
import { useDraft } from '../kit/useDraft';

function ProjectEditor(p: EditorProps) {
  const { t } = useTranslation();
  const tasks = useAll('task'), people = useAll('person');
  const { d, set, window, name } = useDraft('project', p, { name: '', color: '', note: '', state: 'active', taskIds: [] });
  return (
    <EditorWindow {...window}>
      <Stack gap="sm">
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput {...name} />
          <Option id="color"><ColorInput {...info('color', t('f.color'))} swatches={PALETTE} withPicker={false} format="hex" placeholder={t('f.noColor')} value={d.color} onChange={(color) => set({ color })} /></Option>
        </SimpleGrid>
        <Option id="tasks"><Fieldset legend={t('f.tasks')}>
          <Text size="xs" c="dimmed" mb="xs">{t('f.tasksHint')}</Text>
          <LinkList kind="task" ordered value={d.taskIds} onChange={(taskIds) => set({ taskIds })} options={tasks.map((t) => ({ value: t.id, label: t.name, hint: people.find((x) => x.id === t.personId)?.name }))} />
        </Fieldset></Option>
        <Option id="note"><Textarea label={t('f.note')} autosize minRows={1} maxRows={5} value={d.note} onChange={(e) => set({ note: e.currentTarget.value })} /></Option>
      </Stack>
    </EditorWindow>
  );
}
registerEditor('project', ProjectEditor);

export const ProjectList = () => { const { t } = useTranslation(); return <ItemList kind="project" usedBy={false} columns={[
  { key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (r) => r.name, render: (r) => <Named color={r.color}>{r.name}</Named> },
  { key: 'state', title: t('f.status'), card: 'badge', filter: 'select', value: (r) => t(`state.${r.state}`), render: (r) => <Badge variant="light" color={r.state === 'active' ? 'green' : 'yellow'}>{t(`state.${r.state}`)}</Badge> },
  { key: 'tasks', title: t('f.tasks'), card: 'line', value: (r) => r.taskIds.length },
]} />; };
```

```tsx
// src/pages/Tasks.tsx
import { Stack, TextInput } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { find, useAll } from '../app/data';
import { EditorWindow, registerEditor, type EditorProps } from '../kit/EditorStack';
import { ItemList } from '../kit/ItemList';
import { PickLink } from '../kit/Links';
import { Option } from '../kit/Option';
import { useDraft } from '../kit/useDraft';

function TaskEditor(p: EditorProps) {
  const { t } = useTranslation();
  const people = useAll('person');
  const { d, set, window, name } = useDraft('task', p, { name: '' });
  return (
    <EditorWindow {...window}>
      <Stack gap="sm">
        <TextInput {...name} />
        <Option id="person"><PickLink kind="person" label={t('f.person')} placeholder={t('f.nobody')} value={d.personId} onChange={(personId) => set({ personId })} options={people.map((x) => ({ value: x.id, label: x.name }))} /></Option>
      </Stack>
    </EditorWindow>
  );
}
registerEditor('task', TaskEditor);

export const TaskList = () => { const { t } = useTranslation(); return <ItemList kind="task" columns={[
  { key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (r) => r.name },
  { key: 'person', title: t('f.person'), card: 'line', filter: 'select', value: (r) => find('person', r.personId ?? null)?.name },
]} />; };
```

```tsx
// src/pages/People.tsx
import { Stack, TextInput } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { info } from '../help/help';
import { EditorWindow, registerEditor, type EditorProps } from '../kit/EditorStack';
import { ItemList } from '../kit/ItemList';
import { Option } from '../kit/Option';
import { CheckedInput } from '../kit/parts';
import { email } from '../kit/rules';
import { useDraft } from '../kit/useDraft';

function PersonEditor(p: EditorProps) {
  const { t } = useTranslation();
  const { d, set, window, name } = useDraft('person', p, { name: '', email: '' }, (x) => [email(x.email)]);
  return (
    <EditorWindow {...window}>
      <Stack gap="sm">
        <TextInput {...name} />
        <Option id="email"><CheckedInput {...info('email', t('f.email'))} rule={email} value={d.email} onChange={(e) => set({ email: e.currentTarget.value })} /></Option>
      </Stack>
    </EditorWindow>
  );
}
registerEditor('person', PersonEditor);

export const PersonList = () => { const { t } = useTranslation(); return <ItemList kind="person" columns={[
  { key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (r) => r.name },
  { key: 'email', title: t('f.email'), card: 'line', value: (r) => r.email },
]} />; };
```

```tsx
// src/pages/Settings.tsx
import { Card, Select, Stack } from '@mantine/core';
import { useLocalStorage } from '@mantine/hooks';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { THEMES } from '../app/themes';
import { info } from '../help/help';
import { chooseLanguage, chosenLanguage, LANGUAGES } from '../i18n';
import { Option } from '../kit/Option';

/** What a person chooses for themselves; it works at once, without Save. */
export function PersonalSettings() {
  const { t } = useTranslation();
  const [language, setLanguage] = useState(chosenLanguage);
  const [theme, setTheme] = useLocalStorage({ key: 'theme', defaultValue: '', getInitialValueInEffect: false });
  return (
    <Card withBorder>
      <Stack maw={420}>
        <Option id="language"><Select label={t('f.language')} allowDeselect={false} data={[{ value: '', label: t('common.browserLanguage') }, ...LANGUAGES.map((l) => ({ value: l.id, label: l.name }))]} value={language} onChange={(v) => { setLanguage(v ?? ''); chooseLanguage(v ?? ''); }} /></Option>
        <Option id="theme"><Select {...info('theme', t('f.theme'))} allowDeselect={false} data={[{ value: '', label: t('common.deviceTheme') }, ...THEMES.map((x) => ({ value: x.id, label: x.name }))]} value={theme} onChange={(v) => setTheme(v ?? '')} /></Option>
      </Stack>
    </Card>
  );
}
```

```tsx
// src/pages/Dashboard.tsx
import { Button, Card, Group, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { useEditor } from '../kit/EditorStack';
import { useFormat } from '../kit/format';
import { Bar, Line, Named } from '../kit/parts';
import { find, useAll } from '../app/data';

const due = new Date(Date.now() + 3 * 86400_000), REQUEST = 'Sam · Kitchen · 2 × paint';

export function Dashboard() {
  const { t } = useTranslation();
  const fmt = useFormat(), editor = useEditor(), projects = useAll('project'), first = find('project', '1');
  const active = projects.filter((p) => p.state === 'active').length;
  const share = t('dash.active', { n: fmt.number(active), all: fmt.number(projects.length) });
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, xs: 3 }}>
        <Card withBorder><Text size="sm" c="dimmed">{t('nav.projects')}</Text><Title order={2}>{fmt.number(projects.length)}</Title><Bar label={share} full={projects.length} parts={[{ value: active, color: 'green' }]} /><Text size="xs" c="dimmed" mt={4}>{share}</Text></Card>
      </SimpleGrid>
      <Card withBorder>
        <Title order={5} mb="xs">{t('dash.waiting')}</Title>
        <Group justify="space-between">
          <Text size="sm">{REQUEST}</Text>
          <Group gap="xs" wrap="nowrap"><Button size="compact-sm">{t('dash.approve')}</Button><Button size="compact-sm" variant="default">{t('dash.deny')}</Button></Group>
        </Group>
      </Card>
      {first && (
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
          <Card withBorder>
            <Stack gap={6}>
              <Group justify="space-between" wrap="nowrap"><Text fw={600} component="div"><Named color={first.color}>{first.name}</Named></Text><Button size="compact-xs" variant="light">{t('dash.addDay')}</Button></Group>
              <Line label={t('dash.due')}>{fmt.relative(due)}</Line>
              <Bar label={t('dash.used', { n: 4, all: 7 })} full={7} parts={[{ value: 4, color: 'yellow' }]} />
              <Group gap={4}><Button size="compact-xs" variant="subtle" onClick={() => editor.open('project', first.id)}>{t('common.open')}</Button></Group>
            </Stack>
          </Card>
        </SimpleGrid>
      )}
    </Stack>
  );
}
```

### Taking more from Themis

The starter code is a shorter version of the original. If you have the Themis repository (Apache 2.0), these files of `web/src/` hold the rest. Replace the `themis` in `--themis-page`.

| File | Gives you | Tied to |
| --- | --- | --- |
| `kit/KtDataTable.tsx` | Report tables: pages, totals, CSV, bold and fixed rows | `lib/csv.ts`, `Nothing` in `brand/Brand.tsx` |
| `kit/KtFormState.tsx`, `KtFormTabs.module.css` | Editor tabs with changed and error marks, grouped tabs | `lib/problems.ts`, `KtEditorStack` |
| `kit/KtOrderedLinks.tsx`, `entities/forms/ui.tsx` | Links with an action per row, sections, "Add all" | `KtColorBadge` |
| `kit/KtTip.tsx`, `KtFullText.tsx` | Tooltips by touch, cut-off text in full | `lib/press.ts` |
| `kit/KtInput.tsx`, `lib/validate.ts` | Checked inputs and rules | `lib/problems.ts` |
| `entities/define.tsx` | List and editor of a kind from one declaration, for apps with many simple kinds | API shape, locks, help |
| `lib/useEditLock.ts`, `app/live.ts`, `lib/webUpdate.ts` | Edit locks, live updates, updating itself | Server support |

**Don't take** the Themis name, temple logo, hopping-family loader or background pictures. They are that product's brand and aren't covered by its code license. Use your own logo and Mantine's `dots` loader.

## 15. Checklist

Before a page counts as done. The checks (`tsc`, `eslint`, `vitest`) cover what is marked ⚙; look at the rest once.

- [ ] Built from the kit, with no colours, sizes or corners of its own ⚙
- [ ] Nothing is there twice; what two pages share is in `src/kit/` and in `components.md` ⚙
- [ ] One filled button per area, and its label is a verb
- [ ] Looks right in Temple and Nightfall
- [ ] Works at 390 px: cards instead of a table, full-screen editor, no sideways scrolling of the page
- [ ] Empty, loading, error and no-permission states are there
- [ ] Unsaved changes ask on Escape, ✕, Cancel and Back
- [ ] Every delete is confirmed and names what it touches
- [ ] Errors stand at their fields and say what to do
- [ ] Works by keyboard; icon buttons have labels
- [ ] Every field that refers to another item is a `PickLink` or `LinkList`: open and create both work on top of the editor
- [ ] A new item made from inside an editor is linked after Save, and the editor below kept what was typed
- [ ] Three editors deep: the path shows in the header, and Back closes one at a time
- [ ] **? Help** on the page and **?** in the editor slide out the right article at the right heading
- [ ] The article is in the reader's contents, formatted, and found by its search
- [ ] Unclear fields have an (i) with a link to the article
- [ ] On a phone, **Contents** in the help opens the bookmark list
- [ ] Every page, tab, option and kind is on the map ⚙; Ctrl+K finds each and ends at the exact place
- [ ] No text in the code, all four languages complete ⚙; looked at in German at 390 px
- [ ] Texts are short and in sentence case

## 16. Planning and reuse

Most work on an app like this is the same few things again: a kind with a list and an editor. Plan so that each is written once.

### The plan

Write it before coding, show it to the person who asked, and keep it in `docs/ui/plan.md` while the work lasts. This is a whole one:

```
Goal     Lend tools to neighbours and see what is out.
Kinds    tool (name, color, note) · neighbour (name, phone) · loan (tool → 1, neighbour → 1, due)
Links    loan → tool: PickLink · loan → neighbour: PickLink · Used by on both
Pages    Dashboard: due today · Loans · Tools · Neighbours · Settings (exists)
Options  loan: tool, neighbour, due · tool: color, note · neighbour: phone
Reuse    ItemList, useDraft, EditorWindow for all three · Bar and Line on the dashboard
New      DateField in src/kit (due here, later also in reports) · rule "phone" in rules.ts
Help     loans.md, tools.md, neighbours.md
Order    neighbour, tool, loan, dashboard
```

- **Kinds first.** What is it, what does it hold, what does it point to? If two kinds share nearly all fields, they are one kind with a type.
- **Name a component for every part.** What has none stands under *New*, with the second place that will use it. If there is no second place, it stays in its page.
- **Look for the repetition** across the whole plan, not page by page: the same field, card or filter in two places is one component.
- **Order:** what others point to comes first, because linking needs it.
- What isn't clear goes to the person as one question with the plan, not later in the middle of the work.

### Where things live

| Place | Holds | May import |
| --- | --- | --- |
| `src/kit/` | What two or more pages use. Knows no kind by name | Mantine, `app/data.ts` |
| `src/help/`, `src/app/` | Help; shell, map, search, data | kit |
| `src/pages/` | One file per kind or page: columns, fields, checks, nothing else | kit, help, app |

A page over 250 lines is refused by ESLint. Split off what repeats, not just any piece.

### Kit components

- **Small and general:** takes values and callbacks, gets its texts already translated, holds no rules about one kind.
- **A new prop beats a second component**, as long as the prop says one thing (`ordered`, `readOnly`). If a component needs a third switch that only one page uses, let it take `children` or a render function instead.
- **Change it once, for everybody.** When a page needs a different look, ask whether all pages should have it.
- **Not too early.** Two similar pieces that change for different reasons stay apart.

### Building with few tokens

- **One kind from end to end first**, with list, editor, links, texts, map and help. Check it, then make the others after its pattern, several in one go.
- **Write each file once.** With the plan done, page, texts in four languages, map entries and article go in a single step instead of one after the other.
- **Repeated changes by script** (`sed`, a few lines of Node), not by editing twenty files by hand.
- **Let the checks find mistakes.** Run them after a finished step, show only failures (`vitest run --reporter=dot`), and don't read the code again to be sure.
- **Look once:** one picture on a wide screen and one at 390 px in German per page. Not after every change.
- **Stop at the plan.** No settings, variants or abstractions for later.
- For a long job, a commit per kind and a tick in `plan.md`. A new session then needs only the plan and the section it works on.

## Changes

What an app that uses the guide has to do, newest first.

**2026-12-29**

- The arrow keys in Ctrl+K stopped the app in the newest browsers. Take `src/app/Palette.tsx`.
- `ItemList`, `useDraft`, `rules.ts` and `docs/ui/components.md` are new. Replace own list pages and save functions by them.
- ESLint refuses windows, tables and colours made by hand in `src/pages/`.
- Help on phones: **Contents** opens the bookmark list. Take `src/help/HelpPage.tsx`.
- New and required: the map with options and Ctrl+K search, `PickLink`, `LinkList` and `UsedBy`, the Help reader with slide-out, four languages.

**2026-12-27**

- First version.
