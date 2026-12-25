# Branding

Logo files, colours and the brand guide for people who write about Themis are in [docs/brand](../brand/README.md). This page is about the apps.

One look for the web app and every device app. It lives in `shared/brand/`:

| File | Holds | Used by |
|---|---|---|
| `look.json` | Name, colours, logo, wordmark, backgrounds | Web, Windows and iPhone pages (`look.ts`), Android (`Brand.kt`) |
| `heading.woff2` | Outfit SemiBold (SIL Open Font License 1.1) for headings; Android has it as `res/font/heading.ttf` | All |
| `name.json` | The wordmark's outlines | `make.mjs` |
| `make.mjs` | Draws the backgrounds and writes `look.json` (`node shared/brand/make.mjs`) | |

Change a colour or shape in `make.mjs`, never in one app. What can't read the file repeats a value: the app icons, Android's `values/look.xml`, the iPhone app's asset catalogue and `ShieldText.swift`, the games' `kit/style.css`, and the palette in `web/src/app/themes.ts`.

## Rules

- **Logo:** a temple whose columns are two adults and a child, with two Wi-Fi waves in the roof. Notification and tab icons use a simpler one without waves.
- **Colours:** teal `#0A6B63` is the main colour, coral `#FF8A5C` the accent. Every other colour of a background or device page is a *role*: the main colour moved towards black, white or cream by a share (`mix`). So one colour set on the server recolours everything; the accent stays.
- **Corners:** 10 px on controls, 16 px on cards and windows.
- **Buttons:** at most a few filled ones (main colour) for what the page is for, tonal or outlined for the rest, plain text for ways out. Labels are semibold. On Android use the ones in `Brand.kt`, not Material's.
- **Backgrounds** only stand behind pages that hold little else: sign-in, setting up a device, who is using it, blocked, time is up, no server for long. The admin web app stays plain, with a quiet strip at the foot of the menu.
- **Waiting:** the waves in the logo light up while something starts or connects (`Waiting`); the family hops for short waits (`Loader`, `BrandWheel`, `Wheel`). Both stand still for people who turned animations off.
- The device apps are dark; the web app has [themes](web-ui.md#themes).

## What a server can replace

Settings › Branding: name, short name, logo, wordmark, colour, sign-in text and the *type* of background (`hill`, `blocks`, `plain`, or `picture` with one of its own). There is no choice per page.

- An own logo also takes the temple out of the backgrounds, and the hopping family becomes dots or a wheel.
- The product's wordmark shows only while the name in use is the product's. Otherwise the server's own wordmark, else the name in the heading font.
- Devices get `device.branding` in the bundle: `name`, `logo`, `wordmark`, `color`, `background` (left out for `hill`) and `picture`. The pictures are named by hash and kept on the device; until one is there the page goes without.
- An app's icon and its name in the system's own menus belong to its package.
