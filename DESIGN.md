# design.md — Cardstock & Forest

One visual language for every project. Lightweight type, strict structure, deep green set on thick paper, and a single spark of energy. Apply it to every UI, page, deck, document and dashboard unless a project explicitly overrides it. **All projects are built in React + TypeScript** (see section 10).

## 1. Principles

1. **Paper first.** Cardstock carries the page; forest frames it; spark punctuates it.
2. **Light and strict.** Thin type, hairline rules, an 8px grid, no ornament.
3. **Tactile, not glossy.** Surfaces have grain and a physical edge. Never glass, glow or gradient.
4. **One spark per view.** Energy is rare, so it reads.

## 2. Color

### Ratio (by visible surface area)

| Role | Share | Use |
|---|---|---|
| Cardstock | 50% | Page ground, cards, reading surfaces |
| Forest | 40% | Section fields, headers, footers, primary buttons, code panels |
| Spark | 10% max | Tags, a single call to action, a small mark, a key word on forest |

### Tokens

| Token | Hex | Notes |
|---|---|---|
| `cardstock` | `#E8DFCB` | Primary ground, slightly tan off-white |
| `cardstock-light` | `#F1EBDB` | Raised or inset areas on cardstock |
| `cardstock-deep` | `#D8CCB0` | Paper edge, archive tags, subtle fills |
| `ink` | `#14291D` | All text on cardstock; hairlines |
| `ink-soft` | `#3F5144` | Secondary text on cardstock |
| `forest` | `#1F3D2B` | Primary dark field |
| `forest-deep` | `#12261A` | Darkest field, code panels, page footers |
| `forest-mid` | `#2B5339` | Hover and secondary dark fills |
| `forest-moss` | `#3A6B4A` | Lightest green, charts and illustration only |
| `spark` | `#CDEB3B` | Energy accent |
| `on-forest` | `#E8DFCB` | Text on forest (use cardstock) |
| `on-forest-soft` | `#B9BDA8` | Secondary text on forest |

### Rules

- Never use pure white (`#FFF`) or pure black (`#000`).
- Spark is for **fills** (with ink text on top) and for text **on forest only**. Never use spark as text on cardstock; it fails contrast.
- Contrast: ink on cardstock ≈ 11.6:1, cardstock on forest ≈ 9:1, ink on spark ≈ 11:1. Keep body text at 4.5:1 or better.
- Keep greens dark. Do not introduce mid or light greens beyond `forest-moss`, and use that one sparingly.
- Charts: use forest, moss and cardstock-deep for series, spark for the one highlighted value.

## 3. Typography

- **Family:** Jost (Google Fonts). Fallback: `'Jost', 'Helvetica Neue', Arial, sans-serif`.
- **Mono (code and tokens only):** IBM Plex Mono, weight 300 to 400.
- **Weights:** 200 and 300 for display and body, 400 for labels, 500 only for tiny tags on spark. Never bold above 500. No italics.
- **Case:** sentence case everywhere. Uppercase only for labels.

| Style | Size / weight | Line height | Tracking |
|---|---|---|---|
| Display | 88–148px / 200 | 0.95–1.0 | −3% |
| H1 | 64–68px / 200 | 1.05 | −2% |
| H2 | 44px / 300 (or 200) | 1.1 | −1.5% |
| Body | 18px / 300 | 1.65 | 0 |
| Body small | 16px / 300 | 1.6 | 0 |
| Label | 12px / 400, uppercase | 1.7 | +20% |
| Button | 13px / 400, uppercase | — | +16% |

- Maximum line length: about 62 characters.
- Large type pulls tracking in; small caps push it out.
- Minimum text size is 12px, and only for uppercase labels. Everything else is 15px or larger.

## 4. Surface and texture

Every surface, **including the green**, gets paper grain. The grain is the cardstock.

- **Grain:** fractal noise at high frequency, brown-tinted, blended with `multiply` at about 0.45 layer opacity.
- **Fibers:** a very faint stretched horizontal noise layer, blended with `screen`, at about 0.05 opacity. Keep it barely visible.
- **Edge:** a raised card has a `6px` bottom edge in `cardstock-deep` plus one soft contact shadow, for example `0 22px 30px -18px rgba(0,0,0,.55)`.
- **Hairlines:** `1px` solid ink at 30% (on forest, cardstock at 25–28%).
- **Radius:** 2px at most. Cardstock is cut, not rounded.
- No gradients, glass, glow, blur or heavy drop shadows.

The grain ships as a React component (`<PaperGrain />`, section 10). Wrap every app, page or slide root in `<Paper>` so no surface is left flat. For non-web outputs (slides, PDFs, print), approximate it with a subtle paper-texture overlay at the same strength.

## 5. Layout

- **Grid:** 8px base unit, 12 columns, generous margins (96px at desktop).
- **Sections** alternate cardstock and forest to keep the 50 / 40 split. A forest section never touches another forest section without a cardstock one between them, unless it is a footer.
- **Section label:** a 14px spark square, then a 12px uppercase tracked label, for example `01 — Color`.
- **Whitespace** does the work that weight would do elsewhere. Prefer space over boxes.
- **Alignment:** left aligned, ragged right. Center only for single short statements.

## 6. Components

**Buttons** — height 48px, padding 0 28px, 13px uppercase, +16% tracking, radius 2px.
- Primary: `forest` fill, `on-forest` text.
- Secondary: transparent, 1px ink border, ink text.
- Spark: `spark` fill, ink text, weight 500. At most one per view.

**Tags** — 11px uppercase, +18% tracking, radius 2px, padding 6–7px × 14px. Final = forest fill; Draft = 1px ink outline; Archive = `cardstock-deep` fill; New = spark fill.

**Fields** — uppercase 12px label above; input has no box, just a 1px ink underline, 18px / 300 text, placeholder in a muted green-grey (`#5A6B5D`).

**Cards** — cardstock fill, 1px hairline, 6px `cardstock-deep` bottom edge, contact shadow, 48px padding, radius 2px.

**Code and token panels** — `forest-deep` fill, 6px `cardstock-deep` bottom edge, IBM Plex Mono 15px / 300, cardstock text.

**Lists and tables** — hairline rules between rows (ink at 25%), 18px padding, no zebra striping, no cell boxes.

## 7. Motion and interaction

- Quiet and short: 150–200ms ease-out opacity or color changes. No bounce, no parallax.
- Hover on forest buttons moves to `forest-mid`. Hover on links underlines.
- Focus: 2px outline in ink on cardstock, in spark on forest, with a 2px offset.
- Respect `prefers-reduced-motion`.

## 8. Do and don't

**Do**
- Let cardstock carry the page and forest frame it.
- Use spark once per view: a tag, a button or a single mark.
- Keep type at weights 200–300, labels at 400.
- Align to an 8px grid and a 12-column frame.

**Don't**
- Use pure white or pure black anywhere.
- Add gradients, glass, glow or heavy drop shadows.
- Spread spark past a tenth of the surface, or use it as text on cardstock.
- Set bold headlines, italics, or corners rounder than 2px.

## 9. Accessibility

- Text contrast 4.5:1 minimum (3:1 for 24px and larger). All approved pairings above pass.
- Use real `<button>`, `<a>`, `<input>` and `<label>` elements. Icon-only buttons need `aria-label`.
- Do not rely on color alone; pair spark highlights with a label, shape or position.
- Touch targets are at least 44px.

## 10. React implementation

**Stack, for every project:** React 18+ with TypeScript, function components and hooks only. Styling is plain CSS with the tokens as CSS variables (CSS Modules or one global `design.css`). No runtime CSS-in-JS. If a project already uses Tailwind, map the tokens into `tailwind.config` and keep everything else here the same.

### Structure

```
src/design/
  tokens.css        // CSS variables (below)
  tokens.ts         // same values for charts and canvas code
  design.css        // component styles
  PaperGrain.tsx
  Paper.tsx         // root surface with grain
  Section.tsx
  Button.tsx
  Tag.tsx
  Field.tsx
  Card.tsx
  CodePanel.tsx
  index.ts
```

### Rules

- Build UI only from these components. Do not hardcode hex values, font sizes or radii in feature code; use the variables or `tokens.ts`.
- Variants are props (`tone`, `variant`), never ad hoc class strings.
- Use real semantic elements (`button`, `a`, `label`, `input`, `section`, `h1`–`h3`). Icon-only buttons need `aria-label`.
- Wrap each app, page or slide root in `<Paper>` so the grain covers everything, including green sections.
- Load fonts once at the app root (`<link>` to Google Fonts, or `@fontsource/jost` and `@fontsource/ibm-plex-mono`).
- Charts (Recharts, visx, d3) take colors from `tokens.ts`: forest, moss and cardstock-deep for series, spark for the one highlighted value.

### tokens.css

```css
:root {
  --cardstock: #E8DFCB;  --cardstock-light: #F1EBDB;  --cardstock-deep: #D8CCB0;
  --ink: #14291D;        --ink-soft: #3F5144;
  --forest: #1F3D2B;     --forest-deep: #12261A;  --forest-mid: #2B5339;  --forest-moss: #3A6B4A;
  --spark: #CDEB3B;
  --on-forest: #E8DFCB;  --on-forest-soft: #B9BDA8;
  --hairline: rgba(20, 41, 29, .3);
  --hairline-on-forest: rgba(232, 223, 203, .28);
  --radius: 2px;
  --font: 'Jost', 'Helvetica Neue', Arial, sans-serif;
  --mono: 'IBM Plex Mono', monospace;
}
```

### tokens.ts

```ts
export const tokens = {
  cardstock: '#E8DFCB', cardstockLight: '#F1EBDB', cardstockDeep: '#D8CCB0',
  ink: '#14291D', inkSoft: '#3F5144',
  forest: '#1F3D2B', forestDeep: '#12261A', forestMid: '#2B5339', forestMoss: '#3A6B4A',
  spark: '#CDEB3B',
  onForest: '#E8DFCB', onForestSoft: '#B9BDA8',
} as const;
```

### PaperGrain.tsx

```tsx
import { useId } from 'react';

export function PaperGrain() {
  const uid = useId().replace(/:/g, '');
  return (
    <>
      <svg aria-hidden="true" className="grain grain--tooth" xmlns="http://www.w3.org/2000/svg">
        <filter id={`grain-${uid}`} x="0" y="0" width="100%" height="100%">
          <feTurbulence type="fractalNoise" baseFrequency={0.85} numOctaves={3} seed={4} stitchTiles="stitch" />
          <feColorMatrix type="matrix" values="0 0 0 0 .34  0 0 0 0 .28  0 0 0 0 .18  0 0 0 1.5 -.55" />
        </filter>
        <rect width="100%" height="100%" filter={`url(#grain-${uid})`} />
      </svg>
      <svg aria-hidden="true" className="grain grain--fiber" xmlns="http://www.w3.org/2000/svg">
        <filter id={`fiber-${uid}`} x="0" y="0" width="100%" height="100%">
          <feTurbulence type="fractalNoise" baseFrequency="0.008 0.5" numOctaves={2} seed={11} stitchTiles="stitch" />
          <feColorMatrix type="matrix" values="0 0 0 0 .95  0 0 0 0 .91  0 0 0 0 .8  0 0 0 2.2 -1.05" />
        </filter>
        <rect width="100%" height="100%" filter={`url(#fiber-${uid})`} />
      </svg>
    </>
  );
}
```

### Paper.tsx and Section.tsx

```tsx
import type { ReactNode } from 'react';
import { PaperGrain } from './PaperGrain';

export function Paper({ children }: { children: ReactNode }) {
  return (
    <div className="paper">
      {children}
      <PaperGrain />
    </div>
  );
}

type Tone = 'cardstock' | 'forest' | 'forest-deep';

export function Section({ tone = 'cardstock', label, children }:
  { tone?: Tone; label?: string; children: ReactNode }) {
  return (
    <section className={`section section--${tone}`}>
      {label && <div className="label"><span className="label__mark" />{label}</div>}
      {children}
    </section>
  );
}
```

### Button.tsx, Tag.tsx, Field.tsx, Card.tsx, CodePanel.tsx

```tsx
import { useId } from 'react';
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from 'react';

export function Button({ variant = 'primary', ...props }:
  ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'secondary' | 'spark' }) {
  return <button className={`btn btn--${variant}`} {...props} />;
}

export function Tag({ variant = 'outline', children }:
  { variant?: 'final' | 'outline' | 'archive' | 'new'; children: ReactNode }) {
  return <span className={`tag tag--${variant}`}>{children}</span>;
}

export function Field({ label, ...props }: InputHTMLAttributes<HTMLInputElement> & { label: string }) {
  const id = useId();
  return (
    <div className="field">
      <label className="label" htmlFor={id}>{label}</label>
      <input id={id} className="field__input" {...props} />
    </div>
  );
}

export function Card({ children }: { children: ReactNode }) {
  return <div className="card">{children}</div>;
}

export function CodePanel({ title, children }: { title?: string; children: string }) {
  return (
    <div className="code-panel">
      {title && <div className="label label--on-forest"><span className="label__mark" />{title}</div>}
      <pre>{children}</pre>
    </div>
  );
}
```

### design.css

```css
body { margin: 0; font-family: var(--font); font-weight: 300; color: var(--ink); background: var(--cardstock); }

.paper { position: relative; isolation: isolate; overflow: hidden; background: var(--cardstock); }
.grain { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; z-index: 10; }
.grain--tooth { mix-blend-mode: multiply; opacity: .45; }
.grain--fiber { mix-blend-mode: screen; opacity: .045; }

.section { padding: 96px; }
.section--cardstock { background: var(--cardstock); color: var(--ink); }
.section--forest { background: var(--forest); color: var(--on-forest); }
.section--forest-deep { background: var(--forest-deep); color: var(--on-forest); }

.label { display: flex; align-items: center; gap: 14px; font-size: 12px; font-weight: 400; letter-spacing: .2em; text-transform: uppercase; }
.label__mark { width: 14px; height: 14px; background: var(--spark); }
.section--cardstock .label__mark { border: 1px solid var(--ink); }
.label--on-forest { color: var(--on-forest-soft); }

h1, h2, h3 { font-weight: 200; margin: 0; }
h1 { font-size: 148px; line-height: .95; letter-spacing: -.03em; }
h2 { font-size: 64px; line-height: 1.05; letter-spacing: -.02em; }
h3 { font-size: 44px; line-height: 1.1; letter-spacing: -.015em; }
p  { font-size: 18px; line-height: 1.65; max-width: 62ch; }

.btn { height: 48px; padding: 0 28px; border: 0; border-radius: var(--radius); font: 400 13px var(--font); letter-spacing: .16em; text-transform: uppercase; cursor: pointer; transition: background-color .18s ease-out; }
.btn--primary { background: var(--forest); color: var(--on-forest); }
.btn--primary:hover { background: var(--forest-mid); }
.btn--secondary { background: transparent; color: var(--ink); border: 1px solid var(--ink); }
.btn--spark { background: var(--spark); color: var(--ink); font-weight: 500; }
.btn:focus-visible { outline: 2px solid var(--ink); outline-offset: 2px; }
.section--forest .btn:focus-visible, .section--forest-deep .btn:focus-visible { outline-color: var(--spark); }

.tag { display: inline-block; padding: 7px 14px; border-radius: var(--radius); font-size: 11px; font-weight: 400; letter-spacing: .18em; text-transform: uppercase; }
.tag--final { background: var(--forest); color: var(--on-forest); }
.tag--outline { padding: 6px 13px; border: 1px solid var(--ink); }
.tag--archive { background: var(--cardstock-deep); }
.tag--new { background: var(--spark); font-weight: 500; }

.field__input { display: block; width: 100%; box-sizing: border-box; margin-top: 8px; padding: 10px 0; background: transparent; border: 0; border-bottom: 1px solid var(--ink); border-radius: 0; font: 300 18px var(--font); color: var(--ink); outline: none; }
.field__input::placeholder { color: #5A6B5D; opacity: 1; }
.field__input:focus-visible { border-bottom-width: 2px; }

.card { box-sizing: border-box; padding: 48px; background: var(--cardstock); color: var(--ink); border: 1px solid var(--hairline); border-bottom: 6px solid var(--cardstock-deep); border-radius: var(--radius); box-shadow: 0 22px 30px -18px rgba(0, 0, 0, .55); }

.code-panel { padding: 44px 48px; background: var(--forest-deep); color: var(--on-forest); border-radius: var(--radius); border-bottom: 6px solid var(--cardstock-deep); }
.code-panel pre { margin: 28px 0 0; font: 300 15px/1.9 var(--mono); white-space: pre-wrap; }

@media (prefers-reduced-motion: reduce) { * { transition: none !important; } }
```

### Usage

```tsx
import { Paper, Section, Button, Tag, Card } from './design';

export default function App() {
  return (
    <Paper>
      <Section label="Foundation">
        <h1>Project title</h1>
        <Button variant="spark">One spark per view</Button>
      </Section>
      <Section tone="forest" label="01 — Section">
        <h2>Forest frames the page</h2>
      </Section>
    </Paper>
  );
}
```

## 11. Quick prompt for any project

> Build in React + TypeScript using design.md (Cardstock & Forest): wrap the app in `<Paper>` (grain on every surface), compose pages from `Section`, `Card`, `Button`, `Tag`, `Field` and `CodePanel`, and take every color and radius from `tokens.css` / `tokens.ts`. Jost at weights 200/300 with 12px uppercase tracked labels; 50% cardstock, 40% forest, 10% spark used once per view; hairline rules; 2px corners; 8px grid; no gradients, glass or bold type.
