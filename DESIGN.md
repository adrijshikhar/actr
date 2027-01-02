---
name: actr Design System
description: Dashboard of the actr self-hosted GitHub Actions runner supervisor, in Vercel's Geist, Dark and Light.
---

# actr design system

The system is Vercel's Geist (https://vercel.com/geist). Use Geist token names for colour and type. There are no own colour roles.

This file is the spec of the web dashboard in `web/`. Change it together with the code.

Build what the screens show. Every screen has a Dark and a Light frame. Figures and names on the screens are sample data; 19:30:00 is "now".

## Design concepts

1. **Space goes to content.** Runs, steps, log lines and charts get the height; padding, heads and fixed heights give it up. At 1440×900 the Dashboard shows 13 runs, History 18, a runner log 24 entries, a run 15 steps, and the Vitals charts are 310 high; at 390×844 the whole Dashboard with 5 runs, all four host charts and 11 runs of History (and part of the 12th) are in view.
2. **Roomy where you press or recognise.** The sidebar menu (rows 40, 4 apart), the phone bottom bar, the drawer options and the logo are not tightened. A tap target on the phone stays 44 px when the row or button gets smaller.
3. **A page answers its question on the first screen.** Dashboard: is it running, is anything failing. Runners: who is free, what happened last. Vitals: all four graphs.
4. **One fact, one place.** A page does not repeat a value (the status bar, which is on every page, is the exception): the facts of a run are one compact card on desktop and the second line of the top bar on the phone. The slots ring holds only used/total.
5. **An action sits on what it acts on.** Reload is on the card it reloads, `Start daemon` in the message that says the daemon is stopped, `Add secret` beside the list. Rarely used things, such as the daemon log, are behind Settings.
6. **One line for the eye.** One left and one right edge per page and per card, and text and icon share a centre. The line of the active tab lies on the grey line, and the words of the tabs and the icon of a message bar start on the same edge as the text of the cards below.
7. **Say what is true.** `--` for what is not known, `UTC` beside log times, live icons only for what is live: a Busy runner turns, an Idle one is still.
8. **One system, two layouts.** Phone and desktop share colours, type, words, states and message bars. The phone has its own layout with targets of 44 px, not a squeezed desktop.

## Brand kit

Write **actr** in lowercase in the wordmark, CLI and docs.

**Mark** "Block a": a 5×5 pixel letter a, `viewBox="0 0 5 5"`, flat fills, no stroke.

| Part | Path | Colour |
| --- | --- | --- |
| Body | `M1 0H4V1H1ZM4 1H5V4H4V3H1V2H4ZM0 3H1V4H0ZM1 4H4V5H1Z` | `gray-1000` |
| Bottom right pixel | `M4 4H5V5H4Z` | `blue-700`, both themes |

- Always draw it at a multiple of 5 px, so that every pixel is sharp. Round a size down.
- **Sidebar lockup:** mark 15 px in an outlined tile 32×32 (line 1 px `gray-500`, fill `background-100`, radius 8, Dark and Light from the tokens), 12 px, then `actr` in `heading-16`. No `web` chip. The version (`v0.4.1`, `label-12-mono`, `gray-900`) sits at the right.
- **Space in the tile:** 8 px left and above, 9 px right and below (the line counts). The mark is heavier on its right side, so this looks centred.
- **Tab icon:** the bare mark, 10 of 16 px, 3 px of space on every side. No tile.
- **App icon:** from 24 px up, the outlined tile with the proportions of the sidebar (at 128: line 2, radius 32, mark 60). Under 24 px, the bare mark.
- **Clear space:** around the bare mark, half its height. The tile has its own space.
- Do not stretch, turn, recolour, shadow or crowd the mark. Do not fill the tile with a colour or change its radius or space.
- The phone's top bar shows the page title, never the logo.

Files in `docs/assets/`:

| File | What |
| --- | --- |
| [favicon.svg](docs/assets/favicon.svg) | Tab icon: bare mark, 10 of 16 px, follows the system theme |
| [logo-tile.svg](docs/assets/logo-tile.svg) | Sidebar logo: outlined tile 32, follows the system theme |
| [mark-bare-dark.svg](docs/assets/mark-bare-dark.svg), [mark-bare-light.svg](docs/assets/mark-bare-light.svg) | Bare mark |
| [mark-dark.svg](docs/assets/mark-dark.svg), [mark-light.svg](docs/assets/mark-light.svg) | Filled app icon, 128 px. The old form: the outlined tile replaces it |
| [logo-dark.svg](docs/assets/logo-dark.svg), [logo-light.svg](docs/assets/logo-light.svg) | Mark and outlined wordmark |

**Voice:** plain words (`Runs`, not "Execution history"), sentence case, no slogans, lowercase name.

## Colour roles

Use the Geist tokens directly. The switch for `Light`, `Dark`, `System` (default) is in Settings, General.

| Token | Dark | Light | Use |
| --- | --- | --- | --- |
| `background-200` | `#000000` | `#fafafa` | Page, dialog foot, Settings section list, phone bars |
| `background-100` | `#0a0a0a` | `#ffffff` | Cards, controls, dialogs, toasts, full-screen log |
| `gray-100` | `#1a1a1a` | `#f2f2f2` | Hover, skeletons, disabled fields |
| `gray-200` | `#1f1f1f` | `#ebebeb` | Active and chosen fill, progress track, grey badge |
| `gray-400` | `#2e2e2e` | `#ebebeb` | Every line, ring track, chart grid |
| `gray-500` | `#454545` | `#c9c9c9` | Logo tile line, toast border, floating log tools, `new entries` button |
| `gray-700` | `#8f8f8f` | `#8f8f8f` | Checkbox border, toggle off, disabled text |
| `gray-900` | `#a1a1a1` | `#4d4d4d` | Secondary text and icons |
| `gray-1000` | `#ededed` | `#171717` | Main text, primary button fill |
| `blue-700` | `#0072f5` | `#0072f5` | Logo pixel, CPU line and bar, toggle on, running dot |
| `blue-900` | `#52a8ff` | `#0068d6` | Links, Running text and icon |
| `green-700` | `#45a557` | `#45a557` | Status dot, ring arc, memory line and bar, RX |
| `green-900` | `#62c073` | `#297a3a` | Success text and icon |
| `amber-700` | `#ffb224` | `#ffb224` | Full ring, stopping dot. Never text, never a disk line |
| `amber-900` | `#f2a20d` | `#a35200` | Warning text and icon, disk lines |
| `red-200` | `#3c1618` | `#ffebeb` | Failed log row, tinted red note |
| `red-700` | `#e5484d` | `#e5484d` | Stopped dot |
| `red-800` | `#d93036` | `#da2f35` | Error button fill (text `#ffffff`) |
| `red-900` | `#ff6166` | `#cb2a2f` | Failed text and icon, field error |
| `purple-700` | `#8e4ec6` | `#8e4ec6` | TX line |
| `blue-200`, `green-200`, `amber-200` | | | Chart area fills |
| `blue-300`, `green-300`, `red-300`, `amber-300` | | | Badge fills |
| `blue-400`, `red-400`, `amber-400`, `green-400` | | | Note borders |

- Blue, green, amber and red only for state, links and charts. Text and icons use step 900; dots, bars and lines step 700; tints step 200 or 300.
- Dialog and drawer backdrop: `rgba(1,1,1,.6)`. Toggle knob: `#fefefe`.

## Typography

`Geist` for text and numbers. `Geist Mono` only for run IDs, secret keys, commands, addresses, versions and log lines. The font files ship with the build. Use tabular figures for changing numbers. Sentence case everywhere, no capitals-only labels. Nothing under 12 px. Weight 500 only for the name in a row and table heads (the phone also uses it for the chosen bar item, tab, chip and option).

| Class | Size / line, weight | Use |
| --- | --- | --- |
| `heading-24` | 24/32, 600 | Metric figure, phone free slots |
| `heading-20` | 20/26, 600 | Dialog title |
| `heading-16` | 16/24, 600 | Page title (desktop and phone), wordmark, count figure, runner `N free`, empty state title, Settings and section titles, drawer title |
| `heading-14` | 14/20, 600 | Card title, chart title, runner name, steps head, settings group |
| `button-16`, `button-14`, `button-12` | 16/20, 14/20, 12/16, 500 | Large button; small and medium button; badge |
| `label-18` | 18/20, 400 | Ring text |
| `label-14` | 14/20, 400 | Nav, tabs, metric title, links, Settings names, phone row names |
| `label-13` | 13/16, 400 | Table cells, step rows, details, captions, count titles, field labels, legend, phone row second lines and values |
| `label-12` | 12/16, 400 | Status bar, foot lines, axis, phone bottom bar |
| `copy-16`, `copy-14`, `copy-13` | 16/24, 14/20, 13/18 | Text over several lines (`copy-16`: phone fields) |
| `label-14-mono`, `label-13-mono`, `label-12-mono`, `copy-13-mono` | 14/20, 13/20, 12/16, 13/18 | Mono text |

Long names (workflow, repository, runner, step, key) take one line with an ellipsis and the full text in a tooltip. Never cut a figure, a status or a button. On the phone, log lines wrap.

## Spacing and radii

| What | Desktop | Phone |
| --- | --- | --- |
| Spacing steps | 4, 8, 12, 16, 24, 32 | same |
| Page padding | 16 | 16 |
| Between blocks | 16 | 12 |
| Between cards in a row | 16 | 12 |
| Card padding | 16 | 12 16 |

- Borders are inside every height. A line on one side of a bar or row moves its content half a pixel: put 1 px of padding on the other side.
- Radius 4: switch option, checkbox, keycap. Radius 6: cards, buttons, inputs, notes, tooltip, nav items. Radius 8: logo tile, large buttons and fields (phone). Radius 12: dialogs, toasts, drawer top, badges (pill).
- Lines 1 px `gray-400`. No shadows, no gradients. No card inside a card.
- One left and one right edge per card: titles, figures, icons, bars and cells start and end on them.

## Widths

| Window | Layout |
| --- | --- |
| width from 1280 | Sidebar fixed 256; four metric cards, four counts, four runner cards in a row; charts 2×2; run detail left column 360 |
| width 768 to 1279 | Sidebar fixed; cards, counts and runner cards two in a row; charts one per row; run detail left column 312 |
| width below 768 | Phone layout: top bar, bottom bar, no sidebar, no status bar |

In the 768 to 1279 row, History search keeps at least 200 px, `Recent runs` uses the column rules of History, and the status bar leaves out `Refreshed` when it does not fit. This row is not drawn. A low window keeps the count tiles. Lists, charts and logs take the height that is left and end 16 px above the status bar. Drawn and checked at 1440×900, 1280×720 and 390×844.

## States

| State | Rule |
| --- | --- |
| Hover | Fill `gray-100` on rows, buttons, nav items, tabs and options. Links: underline |
| Active or chosen | Fill `gray-200`, text and icon `gray-1000` |
| Focus (keyboard) | Fields: 2 px `gray-1000` border, the text does not move. Other controls (not drawn): 2 px `blue-700` line, 2 px outside |
| Disabled | Buttons 50 % opacity. Fields and selects: fill `gray-100`, text `gray-700`. No hover. Say why nearby when it is not obvious |
| Pending | `loader-circle` in place of the icon, text with … (Starting…), same width, no second click |
| Field error | 2 px `red-900` border and one `label-13` line in `red-900` under the field |
| Loading | Skeletons: fill `gray-100`, radius 5, in the place and size of the content. The reload button is disabled |
| Page error (not drawn) | One error boundary around the page, with a `Reload` button |
| Missing or unknown value | Two hyphens `--`. Never a long dash, never 0. A skeleton while loading |

## Icons

Lucide, line 1.5 px, default colour `gray-900`. 16 px on desktop, 20 px in phone bars and icon buttons, 24 px in the floating button, 12 px `command` in a keycap.

| Use | Lucide name |
| --- | --- |
| Nav | `layout-dashboard`, `activity`, `server`, `history`, `key-round`, `circle-question-mark`, `settings` |
| Status | `loader-circle`, `circle-check`, `circle-x`, `circle-minus`, `circle-slash`, `clock`; runners also `circle-dot`, `wifi-off` |
| Levels | `info`, `triangle-alert`, `circle-x` |
| Figures | `power`, `cpu`, `memory-stick`, `hard-drive`, `network`, `info` |
| Actions | `refresh-cw` (reload), `search`, `copy`, `maximize-2`, `minimize-2`, `x`, `plus`, `trash-2`, `arrow-left`, `arrow-right`, `arrow-down`, `external-link`, `pause`, `play`, `rotate-cw` (restart), `eye`, `sliders-horizontal`, `chevron-left`, `chevron-right`, `chevron-down`, `check` |
| Other | `boxes`, `terminal`, `layers`, `list`, `lock`, `download`, `keyboard`, `command` |

- `activity` stands for Vitals and Active jobs. It never means a status.
- A link arrow is the `arrow-right` icon, 16 px, 4 px after the text; `[arrow]` in this file means that. The ⌘ key is the `command` icon. Do not type either character: Geist lacks them.

## Motion

Motion comes from Animate UI (https://animate-ui.com, `@animate-ui/react` with `motion`). Use its Radix primitives, animated Lucide icons and number effects. Do not write own key frames for something it has. `AnimateUIProvider` wraps the app: `tempo={0.8}`, `reducedMotion="user"`, `checkAnimation="draw"`.

Motion shows what changed or what a control does. It never delays a click, never moves text that is being read, and nothing moves only for decoration.

| Where | Motion |
| --- | --- |
| Page change | New page fades in, 150 ms. No slide, nothing waits for the old page |
| Dialog, confirmation, tooltip | Animate UI `dialog`, `tooltip` |
| Drawer (phone) | `dialog` with `data-side="bottom"`: slides up; the backdrop fades |
| Tabs, switch of a few options, Settings sections | `tabs`: the underline or fill glides to the chosen one |
| Sidebar | The active fill glides to the new item (`effects/highlight`). The phone bottom bar has no fill, only the colour changes |
| Toggle, checkbox, progress bars | `switch`, `checkbox` (the tick is drawn), `progress` (the bar glides to the new value) |
| Slots ring | The arc glides to the new value, 300 ms |
| Counts (slots in use, free slots, active jobs, failed, runners, runs) | `texts/sliding-number`: only the digits that change roll. Not on the first load, not for CPU, memory, rates, times or durations |
| Icons in buttons and nav items | The icon plays once when the control is hovered (`AnimateIcon animateOnHover asChild`), where Animate UI has the icon. The rest stay still |
| Copy | `copy` turns into a drawn `check` for 2 seconds |
| Reload | The icon turns while it loads and finishes its turn |
| Live state | Running and Busy: `loader-circle` turns. Idle: `circle-dot`, still. `Live` dot: still |
| Status change of a run (running to succeeded or failed) | The new icon is drawn once |
| New row in Recent runs, History, Runner log, Daemon log | Fades in, 200 ms, its tint fades out. Rows never slide; loaded older rows do not animate |
| Toast | Slides in from the right (phone: from below) and fades out; the others glide to their place |
| Skeleton to content | Fade, 150 ms |

Not used: backgrounds, ripple, magnetic, shine, tilt, cursor and typing effects, count-up from zero. Charts do not animate: they get new points every few seconds.

With reduced motion only fades stay. Status words, figures and results are there at once, never only at the end of an animation.

## Words and status

- Always "daemon". Pages: `Dashboard`, `Vitals`, `Runners`, `History`, `Secrets`. Sidebar foot: `Help`, `Settings`. Buttons: `Stop daemon`, `Start daemon`.
- A run screen is titled with the workflow name. It has no nav entry; `History` stays active.
- Times: 24-hour clock. Durations: 48s, 2m 14s, 3d 4h. Running runs count from `started_at`. A running step shows a duration only when the server sends its start.

| API status | Word | Colour | Icon |
| --- | --- | --- | --- |
| `queued` | Queued (not sent by the server today) | `amber-900` | `clock` |
| `running`, `in_progress` | Running | `blue-900` | `loader-circle`, one turn per second; stands still with reduced motion |
| `success` | Succeeded | `green-900` | `circle-check` |
| `failed` | Failed | `red-900` | `circle-x` |
| `cancelled`, `canceled` | Cancelled | `gray-900` | `circle-slash` |
| `interrupted` | Interrupted | `gray-900` | `circle-minus` |
| step not started | Waiting | `gray-900` | `clock` |
| runner idle (listening for jobs) | Idle | `green-900` | `circle-dot`, still |
| runner with a job | Busy | `blue-900` | `loader-circle`, one turn per second, linear |
| daemon stopped | Offline | `red-900` | `wifi-off`, still |

Runner states are live icons, not badges: 16 px on desktop cards, 20 px on phone cards. With reduced motion none of these three moves.

Skipped steps are not drawn: word `Skipped`, `gray-900`, `circle-slash`.

**Status column.** Run tables show the icon alone, header `Status`. The word is the tooltip of the icon and its accessible name (`role="img"`, `aria-label="Failed"`). The run head keeps the badge with the word. Runner cards and phone run rows show the icon alone, with the word as tooltip and accessible name.

## Components

In the design file, components are on the pages `Components` and `Components, phone`. Layers are named `Group / Variant, state`. Groups: Button, Input, Select, Checkbox, Toggle, Switch, Badge, Keycap, Top bar, Nav item, Status bar, Tab, Settings item, Pager, Metric card, Count tile, Runner card, Chart card, Table header, Run row, Secret row, Step row, Log line, Runner log line, Daemon log line, Command, Note, Toast, Dialog, Tooltip, Empty state, Logo. Phone groups start with `Phone`. The frames `Design system, desktop` and `Design system, phone` show the parts. Sizes are px.

| Part | Rule |
| --- | --- |
| Button | Heights: small 32 (padding 0 12), medium 36 (0 16), large 40 (0 20, radius 8, `button-16`). Icon to text 6 (large 8). Primary: fill `gray-1000`, text `background-100`. Secondary: `background-100`, line `gray-400`. Tertiary: no fill. Error: `red-800`, white |
| Icon button | Square, Secondary (outlined). 28×28 in card heads of 40 and rows of 40, else 32 on desktop. Only the crosses of dialogs, toasts, Settings and the log view are plain |
| Link | `label-14`, weight 500, `blue-900`, then `[arrow]` or `external-link` |
| Input, Select | Small 32, medium 36 (`label-14`), large 40 (radius 8, `copy-16`). Padding 0 11, line `gray-400`, fill `background-100`. Select ends with `chevron-down`. Native `<select>` stays, styled |
| Checkbox | 16×16, radius 4. On: `gray-1000` with tick |
| Toggle | 28×16, knob 12. On `blue-700`, off `gray-700` (3:1 on white) |
| Switch (one of a few) | 32 high, padding 3, line `gray-400`. Chosen option `gray-200`, radius 4. `label-13` weight 500 |
| Keycap | 24 high, min width 24, radius 4, `label-12` |
| Command | 40 or 32 high, line `gray-400`, mono text, `copy` icon at the right. A click copies |
| Badge | 24 high (small 20), padding 0 12 (0 8), radius 12, `button-12`, no border, no dot. Running: `blue-300` / `blue-900`. Succeeded: green. Failed: red. Interrupted, Cancelled: `gray-200` / `gray-1000`. Warning: amber |
| Note | Line in the tone's 400 step, radius 6, side padding 16, so that the icon starts on the line of the card text below. Above and below 12 with a title and lines, 8 with one line. Icon 16, `copy-14` in the tone's 900 step. Tinted (fill 200 step) only for what stops the work. A button sits at the right; with one line the right padding is then 8 (desktop). Same on the phone |
| Card | Line `gray-400`, radius 6, `background-100`. Head 48 high, padding 0 16, `heading-14`, line under it. Body padding 16 |
| Table | Head 32, `label-13` weight 500 `gray-900`. Rows 36 (secrets 40), `label-13`, line between. Column gap 16, padding 0 16 |
| Pager | 40 high, padding 0 16, line above. Left `1 to 25 of 142 runs`, right `Page 1 of 6` and two arrow buttons (28) |
| Tabs | 40 high (phone 44), text in the middle, gap 24, `label-14`, others `gray-900`. The grey line goes from edge to edge, the words start at 16. The 2 px `gray-1000` line of the active tab is as wide as the word and lies on the grey line |
| Progress | 4 high, radius 6, track `gray-200` |
| Tooltip | Fill `gray-1000`, text `background-100`, radius 6, padding 8 12, `label-13`. Explanation: 360 wide, `copy-13`, 8 below its icon |
| Dialog | 540 wide, radius 12. Body padding 20, gap 20; title `heading-20`; text `copy-14`. Foot 56, `background-200`, line above: `Cancel` left, action right |
| Empty state | Centred, padding 64 24, gap 16: 48×48 bordered box with a 20 px icon, title `heading-16`, text `copy-14` `gray-900`, then the action |
| Toast | See Toasts |

### Slots ring

Geist Gauge. Size 64 on the Dashboard; size 40 without the number on runner cards, where the text beside it says `2 free of 4 slots`.

- Inside size 64 only `used/max` (`3/8`), `label-18` weight 500. No percent, no words.
- Stroke 10 % of the size, round ends. Arc `green-700` from 12 o'clock, clockwise; the rest of the track is `gray-400`, with a gap of 18° on both sides of the arc.
- Nothing in use: full `gray-400` track. Full: whole ring `amber-700`. Unknown: full `gray-400` track with `--`.
- The free count is beside the ring, never inside.
- Free = the smaller of: slots of all runners minus slots in use; `max_concurrent_jobs` minus running jobs.
- Busy = runners with `active_slots` > 0; idle = the others.

## Shell

Desktop:

| Part | Size | Content |
| --- | --- | --- |
| Sidebar | 256 wide, right line, on `background-200` | Brand row 56 (padding 0 24, line under it): lockup, server switch at the right (see "Server switch"). Nav padding 16 12, gap 4. Foot (line above, padding 12): `Help`, `Settings` |
| Nav item | 40 high, padding 0 12, gap 12, radius 6 | Icon 16, `label-14`. Active: `gray-200`, `gray-1000`. Marks at the right: Runners count (`label-12`); History 8 px `blue-700` dot while jobs run; Settings 8 px `blue-700` dot when an update is available |
| Top bar | 56 high, padding 0 16, gap 12, line under it | Page title `heading-16`. Only Vitals has controls here. No reload |
| Content | padding 16 | Blocks 16 apart |
| Status bar | 32 high, padding 0 16, gap 16, line above, `label-12` `gray-900` | Left: 8 px dot + `Daemon running`; `clock` `Up 3d 4h`; `cpu` `CPU 22.0%`; `memory-stick` `Memory 15.4 of 24 GB`. Right: `3 active jobs` (or `No active jobs`); `Refreshed 19:30:00` |

Status bar states: **Stopped**: red dot `Daemon stopped`, no uptime, no job count. **Stopping**: `amber-700` dot `Daemon stopping`. **Loading**: skeletons. **No access**: only `lock` `Not authorized`.

The dot and word come from `GET /api/service`. When the bar is too narrow, `Refreshed` goes first (under about 752 px), then `Up`; it never makes the page wider than the window. `Help` opens Settings at Help; `Settings` opens it at General.

**Roles.** A key with the role `observer` may only look. Every control stays where it is: one that the key may not use is disabled, with the tooltip `Needs an admin key`. Nothing is hidden. The role counts for the chosen server; the list of servers needs the role `admin` on this computer.

**Server switch.** One dashboard can show several servers. This computer is always called `host`.

- Desktop: a button in the brand row, 32 high, at most 145 wide, name `label-14` weight 500 and `chevron-down` 16. It opens a menu, 264 to 384 wide, radius 12: first `host` / `Runs this dashboard` (52 high), then the saved servers (40 high). At the right of each row the runner version (`label-12-mono`) and a check mark at the chosen one (`gray-200`). Under a line `Manage servers` (`settings`; Settings at Servers), under another line `This dashboard` with the version of the dashboard.
- Phone: the same button in the top bar, with a `gray-400` border, at most 160 wide. It opens a drawer `Servers` with the same rows, 68 and 52 high. Not on detail pages.
- While a version is asked: a skeleton. If there is none, the row says why: `Wrong key`, `Too old` or `No answer`.
- The tab title and questions such as "Stop the daemon?" name the chosen server.

Notes above the page when the chosen server has a problem. On the phone their button stands full width and large under the note.

| Problem | Note | Button |
| --- | --- | --- |
| No answer | Red tinted: `<name> does not answer` / `Is it switched on, and are you in the same network? Has its address changed? Edit it in Settings > Servers.` | `Try again` |
| Wrong key | Red tinted: `<name> does not accept the saved key` / `Change it in Settings > Servers.` | `Edit server` |
| Not logged in on this computer | Amber: `Run actr web to log in` with the command box | `Try again` |
| Not in the list | Amber: `<name> is not in your list` | `Open host` |
| Newer actr there | Blue: `<name> has a newer actr. Update this machine to see everything.` | none |

**Reload** is a Secondary icon button (`refresh-cw`, accessible name `Reload`) on the card that it reloads: Recent runs, Runner log, History filters, run log, Secrets, and the Daemon log view. Vitals has no reload.

Phone: see Phone.

## Screens

Page names are as in the design file, which is not in this repository. Frames are `<screen> / Dark` and `<screen> / Light`.

### 1  Overview: Dashboard

Frames `Dashboard` (1440×900, 13 runs) and `Dashboard, small laptop` (1280×720, 8 runs, count tiles stay).

1. Four metric cards, 150 high, gap 16. Title row 20 high: `label-14` `gray-900`, icon at the right. 8 below, figure `heading-24` (32 high), unit `label-14`. Caption `label-13` `gray-900` (16 high). At the bottom: bar (at least 8 under the caption), 8, then a foot row (20 high, `label-12` left, link right).

| Title | Figure and caption | Bar | Foot |
| --- | --- | --- | --- |
| `Slots` + info icon; ring 64 at 16 from the right, 40 from the top | `5` `free` / `on 4 runners` | none | `2 busy · 2 idle`, `Runners` [arrow] |
| `Daemon`, `power` | `Running` / `actr v0.4.1` | none | green dot `Up 3d 4h`, `Manage` [arrow] (Settings at Daemon) |
| `Host CPU`, `cpu` | `22.0` `%` / `All cores, live` | `blue-700` | `78.0% idle`, `Live graph` [arrow] |
| `Host memory`, `memory-stick` | `15.4` `GB of 24 GB` / `In use now` | `green-700` | `64% used`, `Live graph` [arrow] |

2. Four count tiles, gap 16, 48 high, one line, padding 0 16: icon 16, 8, title `label-13` `gray-900`, figure `heading-16` at the right. `Active jobs` (`activity`), `Failed in 24 hours` (`circle-x`), `Runners` (`server`), `Runs in history` (`history`). Failed above 0: figure and icon `red-900`. It counts runs with status failed that ended in the last 24 hours; a click opens History with that filter.
3. Card `Recent runs`. Head right: `View all` [arrow] (History), then reload (gap 12). As many rows as fit, up to 20; the card takes the height that is left and always ends 16 above the status bar, with whole rows. Rows open the run. A narrow card drops columns, here and in History, and never scrolls sideways: under 860 px `Run ID`, under 700 `Driver`, under 560 `Repository`.

Run table columns (Dashboard and History): `Status` 56, `Run ID` 96 (`label-13-mono`, `gray-900`), `Workflow` 2fr (weight 500), `Repository` 1fr, `Driver` 88 with info icon, `Duration` 88, `Started` 88, `chevron-right` 16 with no header.

Info icons (desktop only): after `Slots` and in the `Driver` header. The tooltip shows on hover and keyboard focus; `Esc` closes it. Frame `Tooltip open` (page `7 Settings`).

| Icon at | Tooltip text |
| --- | --- |
| Slots | One slot runs one job. The config file sets the slots for each runner and a limit for all of them. |
| Driver | host runs the steps on this computer. docker runs them in a container. |

### 2  Vitals

Frames `Vitals` and `Vitals, no job running`.

1. Top bar controls: range select (small, 180 wide, `clock`, `Last 5 minutes`), interval select (small, 92 wide, `refresh-cw`, `5s`), pause/play icon button, gap 8. Options and behaviour stay as now.
2. Four cards, 128 high:
   - `Host CPU`: `22.0` `%`, `Load 1.44 over 1 minute`, `blue-700` bar.
   - `Host memory`: `15.4` `GB of 24 GB`, `8.6 GB free`, `green-700` bar.
   - `Disk write`: `18` `MB/s`, `186 GB of 494 GB used on disk`.
   - `Network`: `14.3` `MB/s` (RX + TX), `RX 12 MB/s · TX 2.3 MB/s`.
3. Charts 2×2 filling the rest (310 high each at 1440×900), gap 16, card padding 16. Head 20 high, 12 under it: `heading-14` title, current value or legend (`label-13`) at the right. Y labels in a 56 px column, six times under the plot, line 1.5, grid `gray-400`.

| Title | Line / fill | Y axis |
| --- | --- | --- |
| `CPU over time` | `blue-700` / `blue-200` | 0 to 100% |
| `Memory over time` | `green-700` / `green-200` | 0 B to host total |
| `Disk writes over time` | `amber-900` / `amber-200` | from 0 B/s |
| `Network over time` | RX `green-700`, TX `purple-700`, no fill, legend `RX` `TX` with values | from 0 B/s |

Disk and network are measured only while a job runs. Without a job: card figure `--` and `Measured while a job runs`; chart value `--` and the same text centred in place of the plot. Never show 0.

On open, fill the charts from `GET /api/metrics/history`; do not start empty.

### 3  Runners

Frame `Runners`, and `Runners, older log entries` (filtered and scrolled up).

1. Top bar: beside the title, on its baseline, gap 16, `label-13` `gray-900`: `3 of 8 slots in use` and `2 busy · 2 idle`. There is no summary card.
2. Runner cards, four columns, gap 16, 102 high. Name `heading-14` and the state icon (16) at the right, in one row of 20. 8 below: ring 40, then, 16 to its right, `2 free` (`heading-16`) and `of 4 slots` (`label-13`) in one line, gap 6, and under it the repository (`label-13`, its name without the owner; the tooltip has both). No label chips.
3. `Runner log` card to 16 above the status bar. At least 240 high; when it does not fit, the page scrolls.

With the daemon stopped (not drawn): the `Offline` icon, an empty ring, free count `--`, and the top bar says `Daemon is stopped`.

### 3  Runners: Runner log

It shows what the runners and the daemon did, in plain words. Job output stays in Run detail.

Toolbar 48 high, padding 0 16, gap 8:

- `Runner log` (`heading-14`), 12 gap, 8 px green dot + `Live` while the stream is connected and the daemon runs (otherwise neither), 12 gap, `UTC` or `Local` (`label-13`, `gray-900`) as the setting `Log times` says.
- Right: search (220, `Search entries`), runner select (200; `All runners`, each runner, `daemon`), level select (160; `All levels`, `Info`, `Warning`, `Error`), reload, copy, full screen (icon buttons with tooltip and accessible name). Copy takes the loaded entries as text.

A level matches exactly that level. `Warning` does not include errors.

Entries, newest at the bottom, 24 high (list padding 8 0), padding 0 16, gap 12, `label-13-mono`: time (64 wide, `gray-900`; 120 with a date, `31 Dec 01:10:12`), level icon, runner (168 wide, `gray-900`), text (cut with …, full text as tooltip), count at the right (`14 times`, `label-13`, empty for one). Info: icon `gray-900`, text `gray-1000`. Warning: icon and text `amber-900`. Error: icon and text `red-900`, row `red-200`. Times follow the setting `Log times`.

| Level | Text | When |
| --- | --- | --- |
| info | `Connected to GitHub` | A session is made for the first time, or again after a problem |
| info | `Job started: Release (v0.4.0)` | The runner has the job |
| info | `Job finished: Release (v0.4.0), succeeded after 2m 14s` | The job ended: `succeeded after`, `failed after`, `cancelled after`, `interrupted after`. Info in every case: the runner did its work |
| info | `Settings loaded again: at most 8 jobs at once` | The config file was read again (`daemon`) |
| info | `Daemon started, version 0.4.1`, `Daemon stopped` | (`daemon`) |
| warning | `GitHub closed the session, connecting again` | Today's `broker session invalid` |
| warning | `1 run was interrupted when the daemon stopped` | Found at the next start (`daemon`) |
| error | `Cannot reach GitHub: TLS handshake timeout` | No session could be made. After the colon the short reason only |
| error | `Could not take the job: connection reset` | Acknowledging or acquiring failed |
| error | `The runner did not start: <reason>` | Worker start failed |

**Repeats.** If the newest warning or error of a runner has the same text and is less than 3 hours old, raise its count. Write no new entry, and no new `Connected to GitHub`. The entry keeps its place and its first time; the tooltip on the count gives the last time.

Scrolled up: a Secondary button `3 new entries` (`arrow-down`, border `gray-500`), 120 from the right, 16 above the bottom of the card.

States, not drawn:

| State | What shows |
| --- | --- |
| Loading | Skeleton lines, toolbar usable |
| No entries at all | `No entries yet` / `Entries appear when a runner connects or runs a job.` |
| Filters find nothing | `No entries match these filters.` and Secondary button `Clear filters` |
| Request failed | `The runner log could not be loaded.` and Secondary button `Try again`; loaded entries stay, except after a change of the filter |
| Daemon stopped | Entries stay readable, no `Live` |
| End of the log reached | One line at the top, `gray-900`: `The runner log keeps up to 50,000 entries for up to 30 days.` |

Accessibility: the list is `role="log"` with `aria-live="off"` and can take the focus, so that the arrow and page keys scroll it. Level icons have the names `Info`, `Warning`, `Error`.

### 3  History

Frames `History` and `History, no results`.

1. Filter row, gap 8, no card, 12 above the table card: search (fills; `Search by workflow or run ID`), status select (180; `All statuses`), repository select (220; `All repositories`, filled from the known repositories, sends the exact name), reload. When there is no room for one line (windows 768 to 1279), the row wraps; the search keeps at least 200.
2. Table card to 16 px above the status bar, columns as on the Dashboard (18 runs in view at 1440×900). Rows scroll inside it.
3. Pager at the bottom of the card. Page size 25.
4. No results: `boxes`, `No runs found`, `No runs match these filters.`, Secondary button `Clear filters`, centred in the card. No pager.

Status options: `All statuses`, `Running`, `Succeeded` (sends `success`), `Failed`, `Cancelled`, `Interrupted`. After the click on `Failed in 24 hours`, the filter row also has a Secondary button that clears the limit: `Last 24 hours`. After `View runs` in a toast it says `Since last visit` or `Since 14:02:11` (not drawn).

### 4  Run detail

Frames `Run detail, running`, `Run detail, failed`, `Run detail, metrics`.

1. Top bar: back icon button (`arrow-left`), workflow name `heading-16`, status badge.
2. Tabs `Logs`, `Metrics` across the full width, starting at the line of the top bar: 40 high, padding 0 16.
3. 16 below the tabs, two columns, gap 16, 16 from both sides and above the status bar: left 360 from a window of 1280 on, 312 below; right the rest.

Left, in both tabs:

- Details card, padding 7 16, rows 24 high, label left (`label-13` `gray-900`), value right (`label-13`): `Duration`, `Started`, `Repository`, `Driver`, `Run ID` (mono).
- Steps card: head 40, `Steps` (`heading-14`) left, `3 steps` (`label-13` `gray-900`) right. List padding 8, gap 2. Rows 32 high, padding 0 8, radius 6, gap 8: status icon (`layers` for `All steps`), name `label-13`, duration `label-13` `gray-900` at the right (`--` if none). `All steps` shows the line count (`1,204 lines`) once no step runs or waits, the same number as over the log. Chosen row `gray-200`. The card ends after its last step; when it reaches the bottom, the list scrolls (15 steps in view at 1440×900) and a fade of 24 px at its lower edge, in the card's colour, shows that more steps follow. At the end of the list the fade is gone.

Right, `Logs`:

- Failed run: tinted red note `Failed at step 4 of 4, exit code 1`.
- Log card. Head 40, padding 0 16: at the left, gap 16: `Live` with green dot (only while streaming), the chosen step's name (`label-13` weight 500; left out for All steps), `21 lines` (`label-13` `gray-900`), `UTC` or `Local` (`label-13` `gray-900`). At the right, gap 8: search, reload, copy, full screen (28).
- Lines 20 high (list padding 8 0), `label-13-mono`: 16 of space, then the number, right-aligned in a column as wide as the longest number, then 12, time (`gray-900`), 12, a 16 px mark column, 8, text. The mark column holds `chevron-down` for a group line or `✓` (`green-900`, from the log itself) for a passed line, else it is empty, so that all text starts at the same x. Failed lines: row `red-200`, text `red-900`. `##[endgroup]` lines are not shown.

Right, `Metrics`:

- Four cards, 112 high: `Peak CPU` `78.5` `%` (`All cores`), `Peak memory` `275` `MB` (`of 24 GB`), `Disk written` `386` `MB` (`Whole computer`), `Network` `235` `MB` (`Whole computer`). Docker runs show `--` for disk.
- CPU of a run adds up cores: divide by the number of cores so that 100 % is the whole computer.
- Two charts stacked, gap 16, filling the rest, card padding 16; title `heading-14`, legend with latest values under it (`label-13`). Lines only, no fills.
  - `CPU and memory`: `CPU` `blue-700` (left axis 0 to 100%), `RSS` `green-700` (right axis, fits the run: 512 MB for a 275 MB peak).
  - `Disk and network`: `Disk` `amber-900`, `RX` `green-700`, `TX` `purple-700`, all on one axis.

### 5  Secrets

Frame `Secrets`. One card with no fixed height. Head: `4 secrets` (`1 secret` for one); right: reload and Primary `Add secret` (`plus`), gap 8. Table: `Key` 2fr (`key-round` + `label-13-mono`), `Stored in` 3fr (`gray-900`, `macOS Keychain`), 28 px with a `trash-2` icon button. Rows 40. No scope, no date (the keychain returns none). While loading the head shows `--` and the card a skeleton; after a failed read both show `--`. Never `0 secrets` when the number is not known.

### 5  Secrets: dialogs

Frames `Add secret`, `Replace secret`, `Delete secret`.

| Dialog | Content | Buttons |
| --- | --- | --- |
| `Add secret` | `Key name *` (mono field 36, placeholder `NPM_TOKEN`, help `No spaces and no equals sign.`, focused on open); `Secret value *` (96 high, placeholder `Paste the value`, eye toggle; multi-line, keeps line breaks) | `Cancel`, `Save secret` (disabled until both are filled) |
| `Replace secret` | When the name exists: `triangle-alert` and `This name exists. Saving replaces its value.` in `amber-900` under the name | `Cancel`, `Replace secret` |
| `Delete secret` | Key name (mono, weight 500); `It will be deleted for good. Runs that use it may fail.` | `Cancel`, `Delete secret` (Error) |
| `Stop the daemon?` | `3 running jobs will be interrupted.` (weight 500); `Live log streams will disconnect.` It opens over Settings > Daemon (frame `Settings, Stop daemon`) | `Cancel`, `Stop daemon` (Error) |

After `Stop daemon` the section shows `Stopping`. Ask `GET /api/service` until it says stopped. Runs that were cut off show `Interrupted`.

### 6  States

All are the Dashboard. Sizes are those of the normal screen.

| Frame | When | Differences |
| --- | --- | --- |
| `Empty` | no runs | Ring `0/8`, `8 free`, `0 busy · 4 idle`; counts `0` except Runners; Recent runs head has no link and no reload; empty state `No runs yet`, `Push to a connected repository, or start a workflow that has runs-on: self-hosted` (the last part mono), link `Get started` [arrow] (Settings at Help) |
| `First start` | no runner yet | No banner. Slots `--`, `No runners`, ring `--`, no foot. Daemon `Stopped`, red dot `Not running`. Counts `--`, `0`, `0`, `0`. Nav Runners count `0`. Empty state (`terminal`): `Connect a repository`, `Run this in the folder of the repository:`, command `actr register` 320 wide, `Get started` [arrow] |
| `Loading` | before the first response | Skeletons in brand version, cards, counts, run rows (13 at 1440×900) and status bar. Nav marks hidden. Reload disabled |
| `Daemon offline` | `daemon_connected` is false | Red tinted banner with Primary `Start daemon`. Slots `--`, ring `--`, foot `No jobs run`. Daemon `Stopped`, red dot `Not running`, `Manage` [arrow]. `Active jobs` `--`. CPU, memory, other counts and past runs stay; runs that were cut off show `Interrupted`. With the banner, 10 run rows fit at 1440×900. No History dot |
| `Update waiting` | an update is waiting | Blue banner (not tinted) with Secondary `Cancel update` |
| `Not logged in` | API returns 401 | The login page in place of the whole dashboard, see "Login" |

Banner texts (Note, first line weight 500):

- `Daemon is stopped` / `Jobs will not run. Start it here, or run actr runner start`
- `Update to v0.4.2 is waiting` / `It starts when 3 running jobs finish. New jobs wait.`

Commands and addresses are mono, `gray-1000`, and the text wraps. Take the address from the browser location, never a fixed 127.0.0.1.

**Login** (only when others can reach the dashboard): page `background-200`, everything centred, gap 24. Logo tile 32 and `actr` in `heading-16`. Card 360 wide, padding 16, groups 16 apart: `Log in to actr` (`heading-16`) with the address of the browser under it (`label-13-mono`, `gray-900`); field `Access key` with an eye toggle; help `Lost it? Run actr keys list, then actr keys rotate <name> on that computer.`; Primary `Log in`, full width, `Logging in…` while it waits. Errors under the field, in red: `This key does not work here.`, `No answer. Is the server switched on?` Without HTTPS, and while `allow_http` is off, an amber note above the field: `This connection is not encrypted` / `Others in this network can read your access key. Use an HTTPS address, or set allow_http in web.yaml if you trust the network.`

### 7  Settings: Settings dialog

Frames: `Settings, General`, `Settings, Daemon`, `Settings, Stop daemon`, `Settings, Daemon stopped`, `Settings, Daemon stopping`, `Settings, Daemon did not start`, `Settings, Updates`, `Settings, Update waiting`, `Settings, Storage`, `Settings, Storage, separate caches`, `Settings, Storage, scrolled down`, `Settings, Shortcuts`, `Settings, Help`, `Tooltip open`.

**Dialog:** 840×640, radius 12, over the current page with the backdrop. Left column 200, `background-200`, padding 0 12: `Settings` (`heading-16`, row 64), then items 36 high, gap 4: `General` (`sliders-horizontal`), `Servers` (`network`), `Daemon` (`server`), `Updates` (`download`, blue dot when available), `Storage` (`hard-drive`), `Access keys` (`key-round`), `Shortcuts` (`keyboard`), `Help` (`circle-question-mark`). Right: head 64, padding 0 16 0 24, section name `heading-16`, plain close cross. Both titles sit 24 from the top and 24 from the left; the cross has 16 on both sides. Pane padding 8 24 24, groups 24 apart. A group has a `heading-14` title and rows with a line between them (no box); rows 48, or 64 with a caption: name `label-14` weight 500, caption `copy-13` `gray-900`, one control at the right. The button of a group (`Clean up`, `Save changes`) stands 16 below what is above it: the line under the rows, or the input fields, and then without a line between them. Its text is at the left, centred with it. On the phone the text stands 16 below and the button, full width, 12 below the text. Storage is the one section that scrolls.

Theme, log times and alerts apply at once, with no Save button. Only the storage limits have `Save changes`.

| Section | Content |
| --- | --- |
| General | `Theme` / `System follows this device.` (switch `Light`, `Dark`, `System`). `Log times` / `Runners write log times in UTC.` (switch `Local`, `UTC`; `UTC` is the default). `Alert me when a run fails` / `Shows a browser notification when this page is in the background.` (toggle, off by default). Ask for permission only when it is turned on. If the browser blocks it: the toggle stays off, text `Blocked in the browser settings.` in `amber-900`. When a login is needed: `This browser` / `Logged in for up to 30 days.`, Secondary `Log out` |
| Daemon | Status row: dot, `Running` / `3 jobs running on 2 of 4 runners`; Secondary `Restart` (`rotate-cw`), `Stop daemon` (`power`). Then `Daemon log` / `What the daemon writes, without the output of jobs.`, link `View log` [arrow] (opens the Daemon log view). Group `Connected to`: `GitHub` / `4 repositories`, `Runners` [arrow]; `This dashboard`, command box `http://127.0.0.1:18490`; `Daemon socket`, `~/.actr/daemon.sock` (boxes 260×32). Group `Version`: `actr v0.4.1` / `v0.4.2 is available.`, `Updates` [arrow] |
| Daemon stopped | Red dot, `Stopped` / `Jobs will not run.`, Primary `Start daemon` (`power`). `GitHub` / `Not connected`, no link. The `Daemon log` row stays |
| Daemon stopping | `amber-700` dot, `Stopping` / `This can take up to 30 seconds.`, both buttons disabled |
| Daemon did not start | Stopped, button `Try again`. In place of the `Daemon log` row a red tinted note `It started and then stopped. The daemon log shows the cause.` with Secondary `View log`. If the start command itself failed (not drawn): `The start command failed. The cause is in ~/.actr/web.log`, no `View log` |
| Updates | `actr v0.4.2 is available` / `This computer runs v0.4.1. Updating restarts the daemon.`, link `What's new` (external). `3 jobs are running` / `Update now interrupts them.`, Secondary `Update now`, Primary `Update when jobs finish`. Under the group, right: `Update when jobs finish: new jobs wait until then.` Waiting: `Update to v0.4.2 is waiting` / `Starts when 3 running jobs finish. New jobs wait.`, `Cancel update`. Group `Automatic updates`: `Install updates` / `Looks for a new version once a day.`, select 200: `Ask me first` (default), `When no jobs run`, `Every night at 03:00` |
| Storage | Group `Clean up files`, `4.1 GB in use` at the right. Rows with checkbox and size: `Job folders` / `Code and build files of finished jobs.` (on, 2.2 GB); `Downloaded actions` (310 MB) and `Tools` (1.5 GB) / `Not while jobs run.` (disabled, off); `Daemon log` / `Shows why the daemon failed. Deleted for good.` (off, 117 MB). When no job runs, the two rows are enabled with the captions `Downloaded again when a job needs them.` and `Node, Go and others. The next job has to download them.` Last row: `Running jobs keep their files.`, Secondary `Clean up 2.2 GB` (`trash-2`; sum of the checked rows). Group `Keep at most`, at the right `Above a limit, the oldest runs are deleted.`: three fields `Runs` (unit `runs`), `Logs` (`MB`), `Metrics` (`days`). Then the warning `Saving deletes the 39 oldest runs with their logs.` (`amber-900`) and Primary `Save changes`. Running runs are never deleted and do not count. Ask the server for the number; do not calculate it in the browser. Build caches, between the two groups: `Separate build caches for jobs` / `Jobs use your own Go, npm and pnpm caches. When on, the first job takes longer.` (toggle); when on `New jobs use their own Go, npm and pnpm caches, not yours.` The toggle applies at once. When on, `Keep at most` has a fourth field `Build caches` (`GB`, empty shows `No limit`; below 1024 px two fields in a row), its text is `Above a limit, old runs or whole caches are deleted.`, and the warning is `Saving deletes some or all build caches when no job runs.` `Clean up files` has the row `Build caches` / `Downloads and build results of Go, npm and pnpm. The next job takes longer.` (off; `Not while jobs run.` and disabled while a job runs) as soon as there are any |
| Servers | `3 servers` and Primary `Add server` (`plus`). Rows 64: `host` / `Runs this dashboard`; then name over address (`label-13-mono`), state with dot (`Connected` green, `Wrong key` and `No answer` red, `Checking…`), Secondary `Edit` and `Remove`. `Add server` asks for `Address`, `Access key` and `Name`. The name comes from the server; you can change it |
| Access keys | The keys of the chosen server. `2 keys` and Primary `New key` (`plus`). Rows at least 64: name, badge `This key` on the one in use, caption with the expiry and the last use; role; Secondary `Rotate` and `Revoke`. The key in use has no `Revoke`. None: empty state (`key-round`) `No keys yet`. A new key is shown one time, in the dialog `Key for <name>` with a copy button; only `Done` closes it |
| Shortcuts | `Everywhere`: `Open Help` `?`; `Close a dialog, the search or full screen` `Esc`. `Run logs`: `Search` `⌘` `F`; `Next match` `Enter`; `Previous match` `Shift` `Enter`; `Full screen` `Z`. Note: `On Windows and Linux, use Ctrl for the first key.` |
| Help | `Get started`, numbered rows: `Connect a repository` / `Run this in its folder. For a second repository, see Documentation.` `actr register`; `Install the background service` `actr runner install`; `Start the daemon` `actr runner start`; `Send jobs to this computer` / `Add this to the workflow file.` `runs-on: self-hosted`. `Something is wrong?`: `A job stays queued` / `All slots are in use, no runner has its labels, or the daemon is stopped.`, `Runners` [arrow]; `Check this computer` / `Looks for Git and Node.js.` `actr doctor`; rows `Documentation`, `Report a problem` (external) |

States described only (not drawn):

| State | Show |
| --- | --- |
| Service `not installed` | In place of `Start daemon`: `actr runner install` with copy |
| Up to date | `actr v0.4.1 is up to date`, button `Check now`. No blue dot |
| Updating | Progress; update buttons disabled |
| Update failed | Say that it failed and that the old version keeps running. Button `Try again` |
| Clean-up running | Progress; button disabled |
| Clean-up done | The freed size |
| Nothing to clean | Button disabled |
| Limits unchanged | `Save changes` disabled |
| Limit lowered | Warning with the number of runs that will be deleted |
| `Running, started in a terminal` | `Stop it there with Ctrl C.`, no buttons, when the daemon runs but the service does not |

**Confirmations:** when jobs are running, `Stop daemon`, `Restart` and `Update now` ask first. The confirmation sits above Settings. For one job write `1 running job will be interrupted.`

### 7  Settings: Daemon log

Frames `Daemon log` and `Daemon log after a failed start`. A full-screen view that covers the sidebar, top bar and status bar, on `background-100`.

It opens only with `View log`: in Settings > Daemon, and in the red note and the toast after a failed start. The cross goes back to where it was opened. It has no nav entry and is not on the Runners page.

- Head 56 high, padding 0 16, gap 8, line under it: `Daemon log` (`heading-16`), 16 gap, then `Live` with a green dot while lines stream, or a red dot and `Daemon stopped` (no `Live`), 16 gap, `UTC` or `Local` (`label-13`, `gray-900`). Right: search (280, `Search lines`), level select (160; `All levels`, `Info`, `Warning`, `Error`), reload, copy, plain cross. No runner select. No full screen button: the view is full screen already.
- Lines 24 high (list padding 8 0), padding 0 16, gap 12, `label-13-mono`: time (64, `gray-900`), level icon, message, then 12 gap and the fields in `gray-900`, cut at the right edge. Levels are coloured as in the Runner log; in an error row the fields are `red-900` too.
- The file is what `~/.actr/daemon.log` holds, without job output. It also works while the daemon is stopped, because the web server reads the file.
- Same paging, buffer, new-entries button and states as the Runner log (texts say "lines"). No repeat count. Nothing from the Runner log table applies to the texts.

### 8  Toasts

Frames `Toasts, on open`; `Toast, run failed`; `Toast, clean-up done`; `Toast, action failed`.

| Form | Use when |
| --- | --- |
| Toast | Something happened |
| Banner | Something is still wrong (daemon stopped, no access) |
| Dialog | A decision is needed |
| Field error | One field is wrong; show it next to the field |

Never show the same thing as a banner and a toast.

**Place:** 16 from the right, 16 above the status bar, 420 wide, 12 between toasts, above dialogs and their backdrop. Phone (not drawn): 16 from both sides, 16 above the bottom bar, one at a time. Newest at the bottom. At most 3 (phone 1); the rest wait in line. Connection lost first, then errors, progress, the rest. An error never waits behind a success. On the phone it also waits while a drawer is open. A toast never covers an open dialog: if it would, hold it until the dialog closes and show the result of the dialog's own action as one line inside the dialog.

**Look:** `background-100`, border `gray-500`, radius 12, padding 16, gap 12. Icon 16. Title `copy-14` weight 500, text `copy-14` `gray-900`, 2 below. At most one action link, 8 below; the retry toast has two small Secondary buttons instead. Plain `x` at the top right.

| Kind | Icon, colour | Stays |
| --- | --- | --- |
| Success | `circle-check`, `green-900` | 5 s |
| Info | `info`, `blue-900` | 10 s |
| Error | `circle-x`, `red-900` | until closed |
| Warning | `triangle-alert`, `amber-900` | until solved |
| Progress | `loader-circle`, `gray-900`; no Close | until solved |

The timer stops on hover, while focus is inside, and while the tab is hidden.

**When the dashboard opens:** at most two toasts. First visit ever: none. Store the last visit time and the last announced version in the browser.

| Toast | Title / text | Action |
| --- | --- | --- |
| Error: runs failed since the last visit (one toast for all) | `2 runs failed since your last visit` / `Integration tests (#891) and CI (#317)`. With interrupted runs: `3 runs failed or were interrupted` / `Integration tests (#891), Deploy (preview) and 1 more` (drawn). One run: use the live text | `View runs` [arrow]: History with clean filters, the time limit and the status that all these runs share (`Failed` or `Interrupted`; mixed: all statuses). One run: `View run` [arrow] |
| Info: new version, once per version | `actr v0.4.2 is available` | `See update` [arrow]: Settings at Updates |

Count interrupted runs too: `3 runs failed or were interrupted`.

**While it is open**

| Event | Toast | Title / text | Action |
| --- | --- | --- | --- |
| A run failed | Error | `Test (web-ui) failed` / `aim, after 3m 24s` | `View run` [arrow] |
| Several fail within a few seconds | Error, one toast | as for failures on open | `View runs` [arrow] |
| Connection lost | Warning, until back | `Connection lost` / `Trying again. The figures may be old.` | none |
| Connection back | Success, replaces the warning | `Connected again` | none |

No toast for runs that succeed, start or get queued.

**After an action**

| Action | Toast |
| --- | --- |
| Daemon started, stopped, restarted | Success |
| Clean-up done | Success: `2.2 GB freed` |
| Limits saved; secret saved or deleted | Success |
| Updated | Success: `actr was updated to v0.4.2`, action `Reload` |
| Started and then stopped | Error: `It started and then stopped` / `The daemon log shows the cause.`, buttons `View log`, `Try again` |
| Other failed action | Error with `Try again`, for example `The start command failed` / `The cause is in ~/.actr/web.log` |
| Long work (for example `Updating to v0.4.2` / `The dashboard comes back by itself.`) | Progress, then Success or Error in the same place |

Copy buttons use no toast: the icon turns into `check` for 2 seconds.

**Browser notification:** `Alert me when a run fails` controls only this. It is used when the tab is in the background. When the tab is visible, only the toast shows. Never both for one failure.

**Accessibility:** Error has `role="alert"`, the others `role="status"`. A toast never takes focus. Toasts are reachable by keyboard; `Esc` closes the focused one. `F8` moves the focus to the newest toast; closing it returns the focus. Targets are 24 px on desktop and 44 px on a phone (the hit area may be larger than the drawing). With reduced motion, fade only.

## Phone

Frames are 390×844, on page `9 Phone`. The phone has its own layout, not a squeezed desktop.

| Part | Rule |
| --- | --- |
| Top bar | 56 high, `background-200`, line under it, title `heading-16`. Page: title at 16, then 44 px buttons reload (`refresh-cw`) and `settings`. Detail: back arrow, title, reload. A detail page may have a second line under the title: title `heading-14`, 2 apart, `label-12` `gray-900`, one line, cut with an ellipsis |
| Bottom bar | 56 high plus a line. Five sections, equal width: icon 20 + `label-12`: Dashboard, Vitals, Runners, History, Secrets. Active: `gray-1000`, weight 500. Blue 8 px dot on History while jobs run. No menu drawer |
| Page | Padding 16, gap 12. A page that is one list goes edge to edge |
| Rows, two lines | 56 high: status icon, in the middle of the first line; name `label-14` weight 500 over `label-13` `gray-900`, gap 2; at the right `label-13` `gray-1000` over `label-13` `gray-900`. No tables |
| Rows, one line | 44 high, name `label-14` weight 500 |
| Card head | 44 high, `heading-14`; link `label-13` weight 500 |
| Search and filter | Large field (40) with `search`, beside it a 40×40 `sliders-horizontal` button, 12 above and below. A filter in use is a chip (32, radius 16, `gray-200`, `x`) under it, with the result count at the right |
| Drawer | From the bottom, radius 12 at the top, backdrop. Head 52: title `heading-16`, close. Body padding 4 16 20, gap 20. Foot (`background-200`): large buttons, Secondary 1 part, main 2 parts |
| Filter options | Label `label-13`; options 40 high, radius 8, wrapping, gap 8. Chosen: `gray-200` with `gray-1000` border |
| Floating plus | Round 56, `gray-1000`, `plus` 24, 16 from the right, 16 above the bottom bar. Only on Secrets. Lists end with 88 px free. Failure messages sit above it |
| Floating log tools | Pill 48 high, radius 24, border `gray-500`, `search` and `copy`, 16 from the right, 16 above the bottom bar. The log ends with 80 px free |
| Message bars | The desktop Note: side padding 16, above and below 12 with several lines and 8 with one, radius 6 |
| Touch | Every control has a 44 px hit area, also when drawn at 40 or 32. Fields use 16 px text |
| Safe area | Add `env(safe-area-inset-top)` to the top bar and `env(safe-area-inset-bottom)` to the bottom bar, floating buttons and drawers |

Settings on the phone is not drawn: full screen, the same content, sections as tabs at the top, no Shortcuts. Help is reached there. Frames not listed below (for example secret replace) are not drawn: use a drawer.

### Phone: Dashboard and states

- `Phone, dashboard`, all in view without scrolling:
  - Slots card, 90 high, padding 12 16: ring 64; `Slots` (`label-13`), `5 free` (`heading-24`), `on 4 runners · 2 busy` (`label-13`), no gap between them; chevron. It opens Runners.
  - Two count tiles in a row, gap 12, 48 high, as on desktop (padding 0 16; icon, 8, `label-13`, figure `heading-16` at the right): `Active jobs` (`activity`), `Failed in 24 h` (`circle-x` `red-900`, figure red; opens History). No chevron.
  - Card `Recent runs` with `View all` [arrow], 5 run rows.
  - Card with three rows: `Daemon` (`power`, dot, `Running`; 44 high), `CPU` `22.0%` and `Memory` `15.4 of 24 GB` (56 high: line 20, 6, bar 4). Names `label-14` weight 500, values `label-13`.
  - Last line `Refreshed 19:30:00`. The counts stay at any height.
- `Phone, daemon stopped`: tinted note `Daemon is stopped` / `Jobs will not run until you start it.`, full-width large Primary `Start daemon` (`play`). Slots card `Not running`, `on 4 runners`, ring `--`. `Active jobs` `--`. Daemon row `Stopped`, red dot. No History dot.
- `Phone, loading`: skeletons of the same blocks, in the size of the real content.
- Settings, Servers and Access keys: rows 68 high. A server opens its edit drawer, with `Remove` at the end. A key opens a drawer with `Role`, `Expires`, `Last used`, and `Rotate` and `Revoke` in the foot. `Add server` and `New key` stand full width under the list.
- `Phone, not logged in`: the login page, see "Login" in "6  States". Field and button are large.
- `Phone, first start`: card with `terminal`, `Connect a repository`, `Run this on the computer, in the folder of the repository:`, command `actr register` full width.

### Phone: run

Frames `Phone, run` (failed), `Phone, run steps`, `Phone, run running`, `Phone, run metrics`.

- Top bar: back, workflow name, reload, and the facts of the run as second line: `web-app · docker · 8m 0s · 38m ago`, while running `actr · host · started 48s ago`. Bottom bar: History active.
- Under the bar, padding 12 16 8. Failed: only the tinted note `Failed at step 4 of 4, exit code 1`. Running: only the badge `Running`, green dot `Live`, duration at the right. Any other end: only its badge (not drawn).
- Tabs `Logs`, `Metrics`, 44 high. On `Logs`, `UTC` or `Local` (`label-13` `gray-900`) at the right end of the tabs row.
- Step bar 44: status icon, chosen step, duration, `chevron-down`. A tap opens the drawer `Steps`: the head has `Steps` and, 8 to its right, `4 steps` (`label-13` `gray-900`). Rows 44 high, name `label-14` weight 500, `label-13` at the right: `All steps` `1,204 lines` (once no step runs), then the steps; chosen row `gray-100`. A failed run opens with the failed step chosen.
- Log: no line numbers; `HH:MM:SS` and text in `label-12-mono`, gap 8, padding 1 16, 4 above the first line, lines wrap; failed rows `red-200` / `red-900`. Opens at the end. Floating log tools.
- Metrics: cards two in a row, about 92 high, padding 12 16, no gap inside: name `label-13`, figure `heading-24` with unit, caption `label-12` (`Peak CPU`, `Peak memory`, `Disk written`, `Network`, captions as desktop; docker disk `--`). Then `CPU and memory`, padding 12 16: title `heading-14` and legend (`CPU 71.7%`, `Memory 352 MB`) in one line if it fits, else the legend under it; 0 to 100% left, 0 to 500 MB right. The plot fills the screen to 16 above the bottom bar, but is never higher than 240. No disk and network chart is drawn.

### Phone: History

`Phone, history` (scrolls): search `Search runs` and filter button, then the run rows edge to edge, 11 and part of the 12th in view. `Phone, history filters`: drawer `Filter runs`: `Status` (`All`, `Running`, `Succeeded`, `Failed`, `Cancelled`, `Interrupted`), `Repository` (`All` and each); buttons `Clear`, `Show 2 runs`. `Phone, history filtered`: chip `Failed`, `2 runs`. `Phone, no results`: chips `Failed`, `binsight`, `0 runs`, `No runs found`, `No runs match these filters.`, large `Clear filters`. Paging on the phone is not drawn: load more at the end of the list.

### Phone: Secrets

`Phone, secrets`: rows `KEY_NAME` (`label-13-mono`, weight 500) over `macOS Keychain`, with a 44 px `trash-2` button; floating plus (`Add secret`). `Phone, add secret`: drawer `Add secret` with `Key name *` (placeholder `For example API_KEY`, help `No spaces and no equals sign.`), `Secret value *` (96 high, `Paste the value`, eye); `Cancel`, `Save secret`. `Phone, delete secret`: drawer with the key and the desktop text; `Cancel`, `Delete secret` (Error).

### Phone: Runners and logs

- `Phone, runners`: `3 of 8 slots in use`; one card per runner, 66 high, padding 12 16: ring 40; beside it the name (`label-14` weight 500) and `2 free of 4 slots · actr` (`label-13`), gap 2; state icon 20 at the right. Then a card `Runner log` with `View all` [arrow] and the newest 4 entries, oldest first, as in the log but with the text in one line with an ellipsis. Only the Runner log is reached from here. All runners and the newest entries are in view.
- `Phone, runner log`: detail bar `Runner log`, second line `Times in UTC` (or `Local times`); search `Search entries` and filter button. Entries, padding 8 16, gap 2, line between (52 plus the line): time (`label-12-mono`), level icon, runner, count at the right, in a line 16 high; text `copy-13` under it, wrapping. Newest at the bottom.
- `Phone, runner log filters`: drawer `Filter entries`: `Level` (`All levels`, `Info`, `Warning`, `Error`), `Runner` (`All runners`, each runner, `daemon`); `Clear`, `Show 15 entries`.
- `Phone, daemon log`: opened from Settings > Daemon; the back arrow goes back there; no bottom bar section is active. Detail bar `Daemon log`, second line `Times in UTC`; search `Search lines` and filter button (level only, drawer not drawn). Entries spaced as in the runner log: time and level icon; message `copy-13-mono`; fields under it in `gray-900`. Lines wrap.

### Phone: Vitals

`Phone, vitals`: range select (large) and pause button; no interval select. Four chart cards, about 152 high, all in view without scrolling. Padding 12 16. One block 34 high: at the left the name (`label-14` weight 500) over the caption (`label-12`), at the right the figure (`heading-24`) with unit. 8 below, the plot, three times under it.

| Card | Value, caption | Line |
| --- | --- | --- |
| `CPU` | `22.0` `%`, `Load 1.44 over 1 minute` | `blue-700` |
| `Memory` | `15.4` `GB`, `8.6 GB free of 24 GB` | `green-700` |
| `Disk write` | `18` `MB/s`, `186 of 494 GB used` | `amber-900` |
| `Network` | `14.3` `MB/s`, `RX 12 · TX 2.3 MB/s` | one line for RX + TX, `purple-700` |

## Long lists: pages and buffer

The user must never wait at the end of a page. Load more than what is asked for, and load the next part before it is needed.

| | Runner log and Daemon log | History |
| --- | --- | --- |
| Page | 50 entries | 25 runs |
| First request | 150: the page on screen and two more | 75: the page on screen and two more |
| Buffer | Always two pages ahead in the direction of scrolling | One page back, two pages ahead |
| Loads more when | Fewer than 100 loaded entries are left in that direction | The page changes |
| Kept in the browser | At most 2,000 entries; drop the far end and load it again when needed | The pages next to the current one |
| Position | By position in the log (`before`, `after`), never by row count from the newest | `limit` and `offset` |

- Draw only the rows on screen plus 15 above and below, as the run log does (`components/LogViewer.tsx`).
- One request at a time in each direction. A new filter cancels the running request, keeps the old rows until the answer is there, and starts at the newest entry. Search waits 250 ms after the last key.
- Filters and search run on the server over all entries, not only over the loaded ones.
- Adding older entries at the top must not move the lines on screen.
- At the bottom, new entries scroll into view. Scrolled up, nothing moves: the `new entries` button counts them and jumps to the newest.
- Open the stream only while the view is on screen. After a break, load the gap from the last entry and then go on.
- If the scroll is faster than the network, show skeleton lines of the right height, never an empty area.
- History: `Next` and `Previous` show the buffered page at once. Poll only the page on screen.
- Run log: it draws only the visible lines and loads the last 5,000, up to 20,000. Keep that.

## Interaction (not drawn)

- Settings and confirmations: `Esc` closes only the top dialog and returns focus to its trigger. A confirmation focuses `Cancel` first.
- `?` opens Settings at Help, when focus is not in a text field.
- Dialogs and drawers: trap focus, close on Escape, return focus to the trigger. Delete and stop focus `Cancel` first.
- The Daemon log view: `Esc` does the same as the cross.
- Run rows open with Enter and show the focus ring.
- `Cmd/Ctrl+F` opens log search only when focus is in the log panel.

**Not drawn: keep the current behaviour, restyle with the parts above:** log search bar, full screen, `Resume autoscroll`, truncated-log notice, log empty and loading messages; secret add and delete error messages (success is a toast); empty Secrets and Runners; other request errors (banner `Failed to communicate with actr daemon: …`; a lost connection is a toast instead); run not found.
