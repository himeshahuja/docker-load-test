# Standards

Every project in the portfolio follows the same structure, so any repo reads like the others. This file covers naming, files, the live demo page, the favicon, the demo GIF, the README and the GitHub description. The visual language is in [`DESIGN.md`](DESIGN.md) (Cardstock & Forest). Both files are identical in every repo except the **This repo** section at the end of this one.

Projects in the portfolio: `map-pathfinder`, `neuro-drift`, `raft-consensus`, `ai-minesweeper`, `wordle-solver`, `2048-solver`, `load-balancer`, `maze-solver`, `rubiks-cube`, `limit-order-book`, `coach`, `docker-load-test`, and the portfolio itself, `himeshahuja.github.io`.

## 1. Naming

One name per project, written two ways.

| Where | Form | Example |
|---|---|---|
| Repo, folder, `package.json` `name`, GitHub Pages path | lowercase words joined by hyphens | `raft-consensus` |
| README `# title`, HTML `<title>`, favicon `<title>`, portfolio card | the same words, capitalized as a proper name | Raft Consensus |

- The display name must read back to the slug word for word: no dropped, added or reordered words. `maze-solver` is "Maze Solver", not "Maze Generator and Solver".
- Keep acronyms and numbers as they are spoken: `ai-minesweeper` → AI Minesweeper, `2048-solver` → 2048 Solver, `rubiks-cube` → Rubik's Cube.
- The live site is always `https://himeshahuja.github.io/<slug>/`.
- The one exception is the portfolio repo, which GitHub Pages requires to be named `himeshahuja.github.io`. Its display name is Himesh Ahuja.

## 2. Repo layout

```
<slug>/
  .github/workflows/deploy.yml   test, build, publish to GitHub Pages on push to main
  docs/demo.gif                  README demo (section 4)
  public/favicon.svg             the project icon (section 3)
  src/
    design/                      the design system from DESIGN.md §10
    ...                          project code
  tests/                         Vitest tests
  DESIGN.md                      Cardstock & Forest, unchanged
  STANDARDS.md                   this file
  README.md                      section 5
  index.html  package.json  tsconfig.json  vite.config.ts
```

- **Stack:** React + TypeScript, built with Vite and tested with Vitest (DESIGN.md §10). Node 22 in CI.
- **Scripts:** every `package.json` has the same four: `dev`, `test`, `build` (type check, then `vite build` to `dist/`) and `preview`.
- **Deploy:** every push to `main` runs `npm test` and `npm run build`, then publishes `dist/` to GitHub Pages.
- **Non-web projects** (`limit-order-book` in C++, `docker-load-test` in Go) keep their native build, tests and CI, and add their demo page as a React + TypeScript app in `web/`, with its own `deploy.yml` that publishes `web/dist/`. They still have `docs/demo.gif`, `DESIGN.md`, `STANDARDS.md` and the same README. DESIGN.md applies to that page, the README, the favicon and any charts.

### Live demo page

Every project has a page at `https://himeshahuja.github.io/<slug>/` where anyone can see the project working, in a browser, with nothing to install.

- **Web projects:** the page is the app itself.
- **Non-web projects:** the page visualizes or showcases the real thing. In order of preference:
  1. Run the real code in the page (for example compiled to WebAssembly).
  2. Run a faithful TypeScript port, checked against the original's own tests or recorded outputs.
  3. Replay real recorded output (benchmark results, a run's metrics) committed as JSON, with the command that produced it.

  Never show numbers that the project did not produce.
- **Built to DESIGN.md**, like every other page, with the same favicon.
- **Linked everywhere:** the README's live-demo badge, the repo's website field on GitHub, and the portfolio card all point to the page.
- **Public repo:** GitHub Pages on the free plan only publishes public repos. A private project needs to be made public, or kept off Pages and out of the portfolio.

## 3. Favicon

Every project has one icon at `public/favicon.svg`, linked from `index.html` and shown at the top of the README.

```html
<link rel="icon" type="image/svg+xml" href="/favicon.svg" />
```

- **Canvas:** `viewBox="0 0 64 64"`, a single SVG file, no raster images, no fonts.
- **Tile:** a full-bleed square in `forest-deep` (`#12261A`) with `rx="2"`. Cut, not rounded (DESIGN.md §4).
- **Mark:** one simple drawing of what the project does, in `cardstock` (`#E8DFCB`) strokes or fills. Stroke widths of 3–4 units so it reads at 16px.
- **Spark:** exactly one small detail in `spark` (`#CDEB3B`), such as the goal node, the leader or the winning tile.
- **Never** gradients, shadows, white, black or text.
- Include `<title>Display Name</title>` as the first child.

## 4. Demo GIF

Every README opens with `docs/demo.gif`, a short recording of the live project doing its main thing.

| Property | Value |
|---|---|
| Path | `docs/demo.gif` |
| Size | 1200 × 750 (16:10), shown at full README width |
| Length | 6–10 seconds, looping seamlessly |
| Frame rate | 15 fps |
| File size | under 5 MB (GitHub stops animating large GIFs) |
| Content | the real app, recorded from the live site, no cursor, no browser chrome |

- Show the moment that explains the project: the search spreading across the map, the leader election, the solver clearing the board.
- Record at 1200 × 750 and `deviceScaleFactor: 1` with Playwright, capturing **lossless PNG frames** through the DevTools screencast (`Page.startScreencast` with `format: 'png'`), not Playwright's video recorder. Video compression turns the static paper grain into noise that changes every frame, which pushes the GIF past 5 MB; lossless frames keep the grain identical between frames, so only the moving parts are encoded (Map Pathfinder: 6.6 MB from video, 1.0 MB from PNG frames).
- Assemble the frames with their real timestamps (ffmpeg `concat` with per-frame `duration`), resample to 15 fps, and convert with a generated palette (`palettegen`, then `paletteuse=dither=bayer:diff_mode=rectangle`) so cardstock and forest stay accurate. Hold the last frame for about 2 seconds before the loop restarts.
- Non-web projects record their CLI or benchmark in a terminal set in the design palette: `forest-deep` background, `cardstock` text, IBM Plex Mono.
- Older still screenshots (`docs/screenshot.jpg`) are replaced by the GIF.

## 5. README

Every README has the same header and the same three sections, in this order: **Usage** (how to use it), **Implementation** (how it works) and **Development** (how to run it yourself). Other sections, such as an algorithm table or benchmark results, go inside one of the three as a `###` subsection, never as a fourth `##`.

### Template

````markdown
<p align="center">
  <img src="public/favicon.svg" alt="" width="72">
</p>

<h1 align="center">Display Name</h1>

<p align="center">One sentence, under 100 characters, saying what it does.</p>

<p align="center">
  <a href="https://himeshahuja.github.io/<slug>/"><img src="https://img.shields.io/badge/live_demo-open-CDEB3B?style=flat-square&labelColor=1F3D2B" alt="Live demo"></a>
  <img src="https://img.shields.io/badge/React-1F3D2B?style=flat-square" alt="React">
  <img src="https://img.shields.io/badge/TypeScript-1F3D2B?style=flat-square" alt="TypeScript">
  <img src="https://img.shields.io/badge/tests-Vitest-3A6B4A?style=flat-square" alt="Tested with Vitest">
</p>

<p align="center">
  <img src="docs/demo.gif" alt="What the GIF shows, in one sentence" width="100%">
</p>

## Usage

- **Control name** does what, in one line.
- Each bullet starts with the control's on-screen name in bold.
- Keyboard shortcuts in `code`.

## Implementation

- **Part of the system:** what it does and why it was built that way, with the file in `code`.
- Three to six bullets. Each starts with a bold label.

### Optional subsection

A table or results that support Implementation, e.g. the algorithm comparison.

## Development

```sh
npm install
npm run dev     # local dev server
npm test        # what the tests cover
npm run build   # type check, then a production build in dist/
```

| Path | What it holds |
| --- | --- |
| `src/...` | one row per important file or folder |
| `src/design/` | the Cardstock & Forest components |

Every push to `main` runs the tests, builds the site and publishes it to GitHub Pages.
````

### Rules

- **Header:** the favicon, title, tagline, badges and GIF are centred. Everything below them is left aligned (DESIGN.md §5: center only short single statements).
- **Badges** use the palette: the live-demo badge is the one spark (`CDEB3B` on a `1F3D2B` label), tech badges are `forest` (`1F3D2B`), and the tests badge is `forest-moss` (`3A6B4A`). No other badge colours, and at most five badges.
- **Headings** in sentence case, exactly `## Usage`, `## Implementation` and `## Development`.
- **Writing:** short, plain sentences. Bold for on-screen control names and bullet labels only. No emoji.
- **Credits** for data or libraries that require it (for example "Map data © OpenStreetMap contributors") go on the last line, after Development.
- Write about what a reader can try first, and keep anything that is only true on your machine out of the README.

## 6. GitHub description

Every repo has a description and a website on GitHub (the **About** box beside the code, or `gh repo edit`), not just a README. They are what people see in search results, on your profile and in link previews, before they open the README.

- **Description:** the README's tagline, word for word. One plain sentence of at most 140 characters that says what the project is and what you can do with it. No emoji, and no "This repo…". Change the tagline and the description together.
- **Website:** the live demo page, `https://himeshahuja.github.io/<slug>/` (the portfolio uses the site root). A project without a demo page yet leaves it empty until the page is live.

```sh
gh repo edit himeshahuja/<slug> --description "<the README tagline>" --homepage "https://himeshahuja.github.io/<slug>/"
```

## 7. New project checklist

- [ ] Repo, folder and `package.json` named with the lowercase hyphenated slug
- [ ] Display name matches the slug in the README, `<title>`, favicon and portfolio card
- [ ] `DESIGN.md` and `STANDARDS.md` copied in unchanged
- [ ] `src/design/` added and the app wrapped in `<Paper>`
- [ ] `public/favicon.svg` drawn to section 3 and linked from `index.html`
- [ ] `docs/demo.gif` recorded to section 4
- [ ] README follows the section 5 template
- [ ] GitHub description set to the README tagline, and the website field to the live demo (section 6)
- [ ] `dev`, `test`, `build`, `preview` scripts and `deploy.yml` in place
- [ ] Live demo page at `https://himeshahuja.github.io/<slug>/` (section 2), linked from the README badge and the repo's website field
- [ ] Added to the `projects` list in the portfolio's `src/content.ts`, with a 640x400 poster from the demo GIF at `public/work/<slug>.webp`, and to its README

## This repo

Checked against this standard on 2026-12-18.

**Already standard**

- **Name:** `docker-load-test` / Docker Load Test in the repo, README, page and favicon. The Go module and binary stay `loadtest`, the command's own name.
- **Public repo** with a live demo page at `https://himeshahuja.github.io/docker-load-test/`.
- **Live demo page:** the non-web case, in `web/`. It runs the real engine compiled to WebAssembly (`cmd/loadtest/wasm.go`), so every number on it is produced by the project's own code. Only the network is simulated: requests go to an in-page server model instead of a real host. `deploy.yml` builds the engine and the page and publishes `web/dist/`.
- **Design:** Cardstock & Forest in `web/src/design/`. The dashboard sits on forest-deep with cardstock series and the all-traffic line as the spark. The bundled Grafana dashboard uses cardstock shades per target and spark for the all-traffic panels.
- **Favicon:** `web/public/favicon.svg` (the page's `public/`, since the repo root is the Go module): four load bars rising to a ceiling; the one that reaches it is topped in spark.
- **Demo GIF:** `docs/demo.gif` runs the Breaking point scenario on the demo page.
- **README:** section 5 template; the config reference sits under Usage, and `.claude/skills/loadtest-config/SKILL.md` keeps the field-by-field reference.
- **Tests and CI:** Go tests for every file under `cmd/loadtest/`, with `gofmt`, `go vet` (also for the WebAssembly build) and `go test -race` in `ci.yml`; `web/tests/` checks the dashboard maths.

**To do**

- [ ] **Repo website field:** set it to the demo page (GitHub → About → Website) if this session's token cannot.
