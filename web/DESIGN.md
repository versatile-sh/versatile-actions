# Design of the Mitoshi web app

The interface is calm and monochrome: ink on paper, inverse in the dark theme. Color is kept for data, so the one place it appears in force is a chart, and there every color is a token in `src/ui/tokens.css`. A value that is not a token is not used.

## Chart palette

Eight categorical slots, `--viz-1` to `--viz-8`, stepped separately for each theme. A kind of step reads its color through `--kind-<kind>`, which is an alias of one slot, so a chart never names a hex.

| Slot | Kind | Light | Dark |
| --- | --- | --- | --- |
| `--viz-1` | setup | `#2e78ad` oklch(55% 0.110 244) | `#639df6` oklch(70% 0.145 259) |
| `--viz-2` | checkout | `#673cc3` oklch(49% 0.198 292) | `#814bc0` oklch(53% 0.177 302) |
| `--viz-3` | cache | `#939400` oklch(64% 0.141 110) | `#b69902` oklch(69% 0.141 95) |
| `--viz-4` | install | `#03a19b` oklch(64% 0.110 190) | `#05b4b5` oklch(70% 0.118 195) |
| `--viz-5` | build | `#ae630b` oklch(57% 0.130 61) | `#a2560f` oklch(53% 0.125 56) |
| `--viz-6` | test | `#786efc` oklch(62% 0.204 282) | `#2e6df0` oklch(57% 0.208 263) |
| `--viz-7` | lint | `#913183` oklch(48% 0.161 334) | `#b768a0` oklch(62% 0.123 339) |
| `--viz-8` | upload | `#338550` oklch(55% 0.115 152) | `#1c7b49` oklch(52% 0.117 155) |

The ninth kind, `other`, has no hue: it is a hatch of `--muted` (`--kind-other`), so it can never be mistaken for a slot.

How the slots were chosen, and what the test in `src/ui/palette.test.ts` holds:

- Eight hue families, none of them the failure red. The ones that sit close (setup, test and checkout in the blue to violet range; install and upload in the teal to green range) are kept apart by lightness and chroma, not by hue alone.
- The order is the order steps run in, so colors that touch in a bar differ the most. Neighbours in step order are at least 15 apart in OKLab (x100) in normal vision and at least 8 apart under protanopia and deuteranopia (Machado 2009, severity 1). Achieved: 16.3 and 9.8 in light, 20.0 and 13.1 in dark.
- Any two slots are at least 10 apart in normal vision and 6 apart under protanopia and deuteranopia. Achieved: 11.4 and 6.8 in light, 13.9 and 6.7 in dark. A pair that is not neighbours in the list can still touch in a real bar (cache beside build is the weakest pair, 6.8 in light), so the secondary encodings carry it: a 1 px gap of the panel color between segments, the legend that names every color, the step list and the bar's readout.
- Not tuned for tritanopia: the worst pair under it is about 3.
- Every slot is at least 3:1 against the panel (`--raised`) in both themes, and sits inside OKLCH lightness 0.43 to 0.78 (light) and 0.48 to 0.70 (dark).
- Every slot is at least 12 from `--danger` in normal vision and 6 under color blindness, so the failure ring is never lost against a bar.

The same slots color the series of the other charts, in a fixed order: `--chart-mem` is `--viz-4`, `--chart-io` is `--viz-5`, a balanced shard bar is `--viz-4`. CPU keeps the ink (`--chart-cpu`).

## States of a bar

Color says what a step was. The state of the job is said by shape, never by color alone.

| State | Drawing | Token |
| --- | --- | --- |
| Failed | 2 px ring with a 1 px gap, red duration, a cross in the row | `--bar-fail` (`--danger`) |
| Cancelled | diagonal hatch cut into the bar, dashed outline | `--muted` |
| Running | sheen, a 2 px head at the live edge, the dashed remaining time | `--fg` |
| Queued | flat grey lead segment, or the number left of the bar | `--bar-queue` |
| Skipped, not started | a text note, no bar | `--muted` |
| Critical path | 2 px outline, drawn outside the failure ring when both apply | `--accent-line` |
| Matrix group | thin summary bar with end caps in the accent ink, never grey; red when a shard failed | `--accent-line`, `--bar-fail` |

Neutral grey is kept for the queue and for the queue series of a trend (`--chart-queue`). A step kind is never a flat grey: `other` is a hatch.

## Lists of failures

A list of failures is a bounded panel of one-line rows (`RunLines`, `src/features/runs/RunLines.tsx`), not a grid of cards. The Failures tab shows the newest 20 in a panel of the default size (`l`) with a sticky head, beside the 22rem Diagnosis column; the two panels of the row share one height. A diagnosis cause is three lines (kind, title and run count; hint; run links), each clipped to one line, and the causes scroll inside their panel. The sidebar stays one column and goes under the list when the page stacks. On a run, failures of one job form a grid of `repeat(auto-fit, minmax(min(100%, 26rem), 1fr))`, so a lone failure takes the full width.

## Stacked tables

A stacked table (`Table stack`, container `dt`) shows its header row only while its container is wider than 52rem. Below that every row folds into a card whose cells carry their own label, and the header row is hidden for sight (`position: absolute`, 1 px box, `clip-path`, `opacity: 0`) but stays in the accessibility tree. `opacity: 0` is what tells the layout audit that nothing of the header is shown, so its cells, sort buttons and tooltip anchors are never measured against a box nobody sees.

On the Repositories table the name keeps priority over the health label. Between 52rem and 80rem the health of a row is the health dot before the name (the meaning is in its tooltip and its accessible name); from 80rem, and in the folded card, it is the label badge after the name. The dot and the badge are never both shown, and the name is a `ClipLink` that ends in an ellipsis instead of collapsing to nothing.

A sortable numeric column is as wide as its label plus the 12 px arrow, and that is the floor of its track: `SUCCESS 7 D` and its arrow take 89 px, so its track in `.rp-table` is at least 6rem (and `OPEN PRS` at least 5rem). A track below that makes the sort button stick out of its header cell, which the layout audit reports as `escapes-container`.

## Panels

A panel (`Cell`) is bounded. Its head stays in view and its body scrolls inside a maximum height, so a long list or a large component can never stretch a card, a row of cards or the page.

| Size | Body maximum | Token | Use |
| --- | --- | --- | --- |
| `s` | 16rem | `--panel-max-s` | one list of six rows, a few tiles |
| `m` | 24rem | `--panel-max-m` | a chart with its axis and readout, a list with a filter |
| `l` (default) | 32rem | `--panel-max-l` | a long list, a table, a form |
| `flow` | none | none | the content of its page; needs `reason`, a sentence of 8 characters or more |

- The cap is on the **body**, never on the section. The head and the border are extra, and the body minimums (`--panel-tile` 4.5rem, `--panel-list` 16rem, `--panel-chart` 12rem) are never taller than `--panel-max-s`, so a minimum can not push a panel past its own cap (`src/ui/Cell.test.tsx` holds it). A `size="s"` list panel is exactly 16rem of body in every state: loading, empty, error and full.
- An unspecified panel is `l`. Pass `size` only to go smaller. A chart body is the plot, the axis, the readout and the padding (about 16rem with the 11rem plot), so a chart panel takes `m` or the default, never `s`. A page that wants more than 32rem splits the panel or pages the list; it does not lift the cap.
- `flow` is for the one panel that is the content of its page (a long table the page itself scrolls). It writes `data-panel-size="flow"` and `data-panel-reason`, lifts the cap and keeps `overflow-y: visible` so a sticky header still sticks to the page. Anything else that needs it is a design to change, not a size to lift.
- The body scrolls with `overflow-y: auto` and no reserved gutter: a panel that fits looks as before. `scroll` keeps the old `scrollbar-gutter: stable both-edges` with the head padded by `--scrollbar`, for a panel whose content flips between short and long. Sticky table headers stick to the body scroller of a panel, and to the page in a `flow` panel. The thumb of a panel body is always painted (`base.css`), so a list that is cut reads as cut.
- A panel in fullscreen has no cap. A feature may cap a panel more tightly with its own `max-block-size` on `.cell` (logs does, through `--logs-card-max`); a cap on the section is read by the guard like the body cap.
- A list shows `LIST_ROWS` (6) rows by default: `capped(items, limit)` returns `{ rows, hidden }`. The way to the rest is the one `seeAll={{ to, label }}` link in the head actions, after `actions` and before the menu, outside the scroller. It is set only when `hidden > 0`. There is no footer link.
- A chart keeps its height from `--chart-plot` (11rem by default, set on `:root`), never from the panel. A feature that needs another plot height sets `--chart-plot` on its own element, which wins over the root value. The plot rows are fixed, so a stretched panel leaves room under the chart instead of stretching it.

### The guard

Two checks keep a panel bounded; both use the layout allowlist and carry the rule name `unbounded-panel`.

- `pnpm check:layout` (`scripts/layoutRules.ts`) reads every stylesheet. It flags, in a rule whose subject is `.cell`, `.cell-body`, `.cell-scroll` or `.cell-body-*`: `max-block-size` or `max-height` of `none`, `unset`, `initial` or `revert`; `overflow` visible on a body; a literal `height`, `block-size`, `min-*` or `max-*` over 32rem. A selector that has `:fullscreen` in it is exempt. A deliberate case goes in `scripts/layoutAllowlist.ts` with a reason, which is how the `flow` rule in `kit.css` is kept.
- `e2e/layoutChecks.ts` (run on every page, theme and width of the layout audit) measures each visible `.cell`: it is reported when neither the section nor its body has a computed `max-block-size`, when it is taller than `max(60vh, its declared maximum)` (the declared maximum is the body cap plus the head and the border, and counts only up to the size of `l`, so a section a grid row stretches past its body is reported), or when a `flow` panel has no reason. A panel inside `[data-layout-ignore]` is skipped, as for every other check.

## Home panels

The home is a dashboard: the main facts are read at a glance, so every panel is bounded and every row is one line.

- Rows of panels are `auto` rows of two columns once the main container is 68.75rem wide (1100 px), one column below. The home no longer stretches its rows to the viewport (`--fit-body-rows: auto auto`, `--fit-body-align: start`); a panel is as tall as its body, and a list body is at least `--panel-list` (16rem), so loading, empty, error and full states keep the same geometry. A panel is about 19rem tall.
- Every table on the home is `.hm-table`: `table-layout: fixed`, `--dt-pad` of `--space-2`, rows of `--row-height`, figures right-aligned in `--text-meta` with tabular numerals. Column widths are the `--hm-*` properties on `.home`; the first column takes what is left.
- Text never wraps: a name, title or branch is a `ClipLink` (`src/ui/ClipLink.tsx`), one anchor that ends in an ellipsis and shows the full text in the kit tooltip on hover and on keyboard focus. The native `title` attribute is not used.
- Optional columns fold by the main container: below 44rem the table keeps the name, the figures that need action and the age; the Runs column of the health table shows between 44rem and 68.75rem, where one column is wide, and again from 90rem.
- Health by repository is six one-line rows (`RepoSummary layout="compact"`): mark, health dot, name, runs, failed in 24 h, success in 7 d, p50, a `--chip-height` sparkline of the last 20 runs and the age of the last run, which links to it. The order stays `homeHealth`: worst health first, then the most recent run, repositories that never ran last. The card layout is kept for the Dashboard view and the Repositories page keeps its stacked table.
- Slowest pipelines and Recent failures show six rows each, with `All pipelines` and `All failures` in the panel head (the second opens Pipelines already filtered to Failed). Recent failures drops the status icon (every row is a failure) and the second pipeline action (the title opens the run).
- The failure-rate chart has a plot of 12.5rem (`--chart-plot` on `.hm-chart`), so its body is as tall as a list body, and no note under it: the panel's `info` carries what it means and what is good. The rate itself is the Failure rate tile above, so the panel head repeats no figure.
- An age in a narrow column is `Age` (`5m`, `3h`, `2d` in a `time` element, spelled out for a screen reader).

## Repository and fleet panels

Every panel of a repository page and of a fleet page follows the panel contract above, and every row is one line.

- Sizes. A page-primary list or form (Repositories, the repository picker, fleet and repository Pipelines, fleet and repository Pull requests, the Workflows of a pull request, Audit events, Policy rules, the Access bindings editor, Alert thresholds, a local directory's runs) is `flow` with a reason, so the page scrolls and a sticky head sticks to the page. The two panels of the repository overview are `m`; the aside of a pull request (Top findings, Failing checks) is `s`; the charts of Trends are `m`; everything else is the default `l`. Panels that share a grid row share a size, so a row never stretches one past its own cap. A `flow` panel shares a row with a capped one only when the capped panels sit in a column whose rows do not stretch: on a pull request the Workflows panel is beside an aside of two `s` panels, and `.pr-aside` keeps `align-content: start` so they stay at their own height.
- A preview panel shows a fixed number of rows and links to the page that lists them all. The repository overview shows seven recent runs (`capped(runs, 7)`, `seeAll` to Pipelines only when more exist) and, in Needs attention, three failures and three slowest workflows under two group rows, so the two panels of the row are both about 18rem of body and share the row height. The overview does not stretch to the viewport (`--fit-body-rows: auto`, `--fit-body-align: start` on `.scope`).
- A table whose columns cannot fold into a stacked card (Access providers, bindings and people, Policy rules) is `sticky="wide"`: its head is pinned while the page container is wider than 56rem, and below that the table scrolls sideways inside its own wrapper (`.is-sticky-wide`, `parts.css`) and the head scrolls with it. A plain `sticky` table lets the table overflow its wrapper, so it must fit at every width where it is used.
- A table in a capped panel is `sticky` so its head stays, and sits first in the body so nothing scrolls above it. The sticky head only works when the table is the first child of the cell body (or of `.tr-slot` on Trends, which has its own rule).
- One-line rows are a `.ln-table` (`src/features/bounded.css`: `table-layout: fixed`, `--row-height` rows, `--dt-pad` of `--space-2`, figures in `--text-meta`). `RunLines` (`src/features/runs/RunLines.tsx`) is the runs table in that form. Optional columns drop by the page container: Duration below 40rem, Findings below 48rem, Workflow below 72rem. Group rows (`.dt-group`) head a section inside one table.
- Text is clipped with an ellipsis and the full text opens in the kit tooltip: `ClipLink` for a link, `ClipText` (`src/features/fleet/ClipText.tsx`) for plain text, `tabbable={false}` inside a link or a button. The native `title` attribute is not used for text; a plain cell with an explanation uses `Tip`.
- A grid that holds a table or a code block (`.al-sections`, `.al-section`, the `.collapse` of a YAML snippet) declares `grid-template-columns: minmax(0, 1fr)`. An implicit `auto` column takes the widest min-content of its items (the 520 px of a YAML line), so the whole section grows past its panel; `minmax(0, 1fr)` pins the track to the panel and the table or the code scrolls inside its own box.
- A log row keeps the count of hidden lines (`(+6 lines)`) as its own `lg-more` item beside the ellipsized first line (`lg-first`), never inside it, so the count is always shown and is not a child that sticks out of a clipped parent.
- A list inside a card that has other content (the followed repositories of Settings, the sources of an integration) takes the class `bound-list`: `--panel-max-s` tall, scrolling inside.
- An insight is a one-line row (severity, detector, title, yield) that opens in place to what happened, the evidence, why it matters and the fix. The first one is open; the rest are closed. The list keeps `scroll` (a stable scrollbar gutter) because opening a row can push its body past the cap, and the rows must not move sideways when the scrollbar appears.
- Two panels in one row share the row height (grid stretch, no `align-items: start`); the shorter one keeps its rows at the top and does not stretch its content.
- Settings cards sit in a grid of `repeat(auto-fill, minmax(min(26rem, 100%), 1fr))`, so one card is one track, never the full width; a card that sits alone in the panel is at most `--st-card-max` (48rem) wide.

## Run panels

The run page and the Logs page follow the panel contract above: every `Cell` has a size, and the list or chart inside it never sets the height of the panel.

| Panel | Size | What holds the height |
| --- | --- | --- |
| Summary: Jobs, Top insights | `s`, list body | 16rem exactly; the two panels of a row end together. Jobs scrolls under its sticky header; Top insights shows six rows (`LIST_ROWS`) and `seeAll` opens the Insights tab |
| Jobs tab: the list | `l` | the kit body scrolls; the header stays |
| Pipeline: Timeline | `l` | `.tl-scroll` holds 11 job rows and a sticky axis (`--run-tl-rows`); the legend and the keys stay under it, and the three together fit the 32rem body, so the body never scrolls a second time |
| Pipeline: job detail | `l` | the kit body scrolls the facts, links and steps |
| Jobs tab: steps and footprint | `flow`, with a reason | the steps table scrolls in `.steps-box` (11 control heights) with a sticky header; the footprint chart is 200 px at any width. Both are capped inside the panel, which is the content of the tab |
| Failures: why it failed | `l` | the kit body scrolls the failure cards; an excerpt is cut at 12rem |
| Failures and Jobs: log | `flow`, with a reason | the viewer scrolls in its own box, tied to the screen height (`clamp(14rem, 100dvh - 22rem, 60rem)`), so the toolbar and the first lines stay in view |
| Shards: one set | `m` | the kit body scrolls the bars |
| Logs: Fields, Lines | `l`, `--panel-max` set by `.logs-root` | `min(60vh, 32rem)`, and `min(40vh, 22rem)` for Fields while it is above Lines; the list inside each scrolls |

- **One scroller per panel.** The kit body is the scroller. A feature adds an inner scroller only when part of the body must stay in view (the Timeline legend, the log toolbar), and then the inner scroller plus what stays outside it must fit the body cap. A feature never lifts the cap: a panel that needs more is `flow` with a reason, or a design to change.
- **A summary row is a brief row, not a card.** Top insights is `InsightBrief`: severity, the title cut to one line, and the saving (`saves ~12 min`), in rows of `--control-height` under a header row. The sentence of the finding is the row's kit tooltip; the full card (comparison bars, the fix, the details) lives on the Insights tab, where each group shows three cards and a `Show N more` button.
- **No native title.** A cut job name, step, finding, link or log line shows its full text in the kit `Tooltip` (focus and hover, 600 ms, one at a time), and the dot, the ratio flag and the saturation badge use the kit `Tip` or an accessible name. The `title` of `PanelHead`, `StatusIcon` and `Badge` is the kit's own and is not touched here.
- **A chart has a fixed height.** The footprint chart is measured for its width (`useElementSize`) and drawn 200 px tall, so it does not grow with its column. The job grid takes two columns (steps and a 26rem chart) from 84rem of the run container, one column below.
- **Run title.** The run title is cut at two lines; the kit tooltip carries the whole title when it is long.

## Flaky, queue, cost and webhook panels

- Flaky tests is `flow` with a reason (the ranking is the page); Quarantined, the Queue panels and the cost tables are `m`; the Price table form is `flow` with a reason; the loading, error and defaults cards are `s`. Rows are one line: `ClipText` or `ClipLink` with the extra facts (suite, file, reason, repository) in the kit tooltip.
- The cost tables and the queue lists show at most 15 and 12 rows (`capped`) with a note that says how many are left out. They have no `seeAll` because no other page lists more; the CSV holds every cost row.
- The repository list of the webhook health card takes `bound-list`.
- `PanelHead`, `StatusIcon`, `Badge` and `KeyValueList` use the kit tooltip, not the native `title`. The panel title and the key open it only when they are cut; `StatusIcon` keeps its `aria-label`; a `Badge` with a `title` is a `Tip`, so it is also reachable by keyboard.

## First-run setup

The setup page (`#/setup?token=...`, `src/features/setup`) is the first thing a person sees on a new team server. It lives outside the shell, like sign-in, and reuses the login frame (`.lg-page`, `.lg-card`, the mark and the wordmark); only the card is wider (`min(100%, 32rem)`, `.ghs-card`).

- One bounded card, three steps: Choose the owner, Create the GitHub App, Finish. The first two are the person's; the third is reached by the server state (`app_created`, `done`), never by a button. A server that has the app always shows the third step, whatever the person had open.
- The progress is three bars (`.ghs-bars`, `--line-strong`, `--accent-line`) and a caption in words, `Step 2 of 3: Create the GitHub App`. The state is never color alone: the current bar is drawn twice as thick (`transform: scaleY(2)`), the list is an `ol` with `aria-current="step"`, and every item carries its name and `(done)` for a screen reader. A step is a heading (`h2`, focusable) and focus moves to it when the person moves between steps, not on first load.
- Fixed geometry. The card has the same parts in every state: the progress row, a body that is at least `--panel-list` (16rem) tall, and a footer line. Loading, a bad link, a failed call and every step keep that box (the progress row and the footer are reserved with a no-break space and hidden while empty), so the card does not jump when the answer arrives. The actions sit at the foot of the body; a step with one button right-aligns it. A failure of the create call replaces the facts of the step in place (the kit `ErrorState`, compacted to `--space-3` of padding), it never adds a row.
- Primitives, no new ones: `Segmented` for organization or personal account, `TextField` (mono) for the organization with its hint and error linked by `aria-describedby`, `KeyValueList` for what will be created, `Button` and `LinkButton` for actions, `Banner` for the reason of a failed return, `GuidedEmpty` for a link that does not work, `ErrorState` for a server that does not answer, `Skeleton` for the wait. `LinkButton` gained `variant` (ghost by default) so a link can be the primary action of a state.
- Copy says what happens and what is never shown: the app key stays on the server, the facts show the owner, the organizations, the server address and a read-only access line. The expiry of the link is one muted line under the card (`This setup link works until 14:32.`).
- The organization is prefilled with the first one the server lists. A personal account has no field: GitHub creates the app under the account signed in there and the server ignores any owner, so the step says so and the create call sends none. Switching to a personal account drops the typed organization and switching back restores the server's. The error of the organization shows only after Continue, and focus goes to the field.
- Motion: a step enters with the existing `view-in` keyframes (opacity and translate) and the bars scale on transform; the global reduced-motion rule removes both. The Create button spins its refresh icon with the existing `is-spinning` while it prepares and while it opens GitHub, and says so in a polite status line.
- After the return from GitHub the card says what is left, in order: install the app (a link when the server gives one), restart the server. `Check again` is the one action. A check that finds the same state says so in a reserved line; a server that does not answer says it may be restarting; a check that gets no setup back (404, or something that is not a setup) turns the card into `Mitoshi is ready` with `Sign in` only when the config of a normal server answers, and into the expired link state otherwise (the link lasts one hour and the server may still be in setup mode).
- Never shown: the token (it lives in the hash, is sent only with the status call and the create call and is not written to any text or log), the manifest, any key, secret or id GitHub returns. The reader keeps a fixed set of fields, so a field the server adds cannot reach the page.
- A server that has no configuration yet may not answer `GET /api/config`; on a setup link the app then boots with an empty team config instead of the unreachable page, and the setup page names what is wrong. A link the server opens as a path (`/setup?token=`, after GitHub) is rewritten at boot to `#/setup?token=` in the same folder.

## Empty states of a team server

A team server says why a person sees no repository (`empty_reason` of `GET /api/config`), and `NoFollowedRepos` is the one place that turns it into a state, so Home, the repository picker, Repositories, Flaky and Integrations all agree. A reason this build does not know falls back to the generic text, and a local server ignores the reason.

| Reason | Title | Action |
| --- | --- | --- |
| `signed_out` | Sign in to see your repositories | Sign in (primary, `#/login`) |
| `no_github_access` | No repository to show: your GitHub account can't read any repository of `<org>`, ask an org admin for access, and `Signed in as <login>` | Switch account (ends the session, opens sign-in) |
| `nothing_followed` | No repository followed yet: an administrator sets `org:` in the server configuration and restarts it | Read the configuration reference |
| `not_linked` | Link your GitHub account | Link GitHub account (primary, `/auth/link`) |

- The organization is `org` of the config, else the first owner of `repos`, else `this organization`. The login line is left out for `sso` (a company identity that is not linked) and for nobody.
- An empty state never opens a repository for the person: it only explains, and offers the one action that fixes it.
- The state is one `GuidedEmpty` in the body of the panel that is empty, so the panel keeps its minimum height (`--panel-list`) and its geometry.
