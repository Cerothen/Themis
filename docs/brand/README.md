# Brand

<img src="logo/horizontal/themis-horizontal-on-light.svg" height="96" alt="The Themis logo: a temple whose columns are two adults and a child">

Themis is the goddess of fair rules. The logo is her temple: two adults and a child are its columns, and the roof sends out Wi-Fi. The [brand guide](brand-guide.pdf) shows all of this in pictures.

How the apps use it, and what each server can replace with its own, is in [the branding spec](../spec/branding.md). The files that the apps are built from are in `shared/brand/`.

## Files

| Folder | What is in it |
| --- | --- |
| [logo/](logo/) | `mark` (temple only), `wordmark` (name only), `horizontal` and `stacked` (both) |
| [icon/](icon/) | The mark on its teal ground: rounded (web, Windows), square (iPhone, stores), circle (older Android), and `small` for 40 px and less |
| [loading/](loading/) | Three loops: `waves` while something starts, `build` for a longer wait, `family` inside a page or button |
| [backgrounds/](backgrounds/) | `hill` and `blocks`, wide and tall; `tile` repeats without a seam |
| [social/](social/) | Link preview (1200 x 630) and repository picture (1280 x 640) |
| [tokens/](tokens/) | The colours as CSS variables and JSON |

`on-light` and `on-dark` name the ground a file is made for; `black` and `white` are for one-colour use. Show the loading files through `<img>`: pasted into one page together, their styles would mix.

## Colours

| Name | Value | For |
| --- | --- | --- |
| Teal | `#0A6B63` | Main colour, buttons, icon ground |
| Deep | `#073F3B` | Wordmark, dark backgrounds |
| Night | `#062B28` | Darkest surface |
| Mint | `#BFE3DC` | Quiet fills |
| Cream | `#F6F1E1` | Light backgrounds, the mark on dark |
| Coral | `#FF8A5C` | The child, and small accents |
| Ink | `#12211F` | Text on light |

Teal on white (6.4:1), cream on teal (5.6:1) and cream on deep (10.4:1) are fine for text. Coral on white is only 2.3:1, so never write in it on a light ground.

## Rules

- Keep the height of the child free on every side of the logo.
- The full mark works from 48 px. Below that use the small icon, which has no waves.
- No stretching, turning, shadows or other colours. On photos use the icon with its ground.
- Headings are set in Outfit SemiBold ([SIL Open Font License](https://github.com/Outfitio/Outfit-Fonts)); the wordmark is the same font turned into outlines.
- The name is written "Themis", and the people behind it "the Themis team".

The code's Apache license doesn't cover the name and logo (its section 6).
