# Dashboard Navigation And Responsive UX

## Problem And Production-Style Motivation

The dashboard had accumulated eleven capable workspaces, but its shell still behaved like an early lab console. Navigation was a flat list with no task grouping or URL state. Refreshing depended on an unchecked `localStorage` value, browser Back did not restore the previous workspace, and the tablet/mobile breakpoint compressed the sidebar to a permanent 72-pixel rail. On a 390-pixel phone that rail consumed scarce content width, clipped the product identity, and left glyphs without visible labels.

This matters in a production-shaped database lab because operators must retain orientation while moving between evidence, experiments, sandbox construction, and emergency controls. Responsive behavior must not hide the active context or reduce access to safety actions. Visual polish is useful only when it preserves the distinction between measured evidence, unavailable evidence, live status, and destructive controls.

## Goals, Non-Goals, And Acceptance Criteria

Goals:

- organize every dashboard workspace around the user intents `Observe`, `Experiment`, and `Build`;
- make the active workspace addressable as `#/<page-id>` and compatible with browser Back and Forward;
- recover safely from stale or invalid persisted page identifiers;
- replace the compressed mobile rail with an explicit off-canvas drawer;
- preserve active-workspace, database-health, sandbox, and emergency-stop context on small screens;
- improve typography, surfaces, forms, touch targets, focus states, and responsive density without changing PostgreSQL evidence;
- provide keyboard skip navigation, drawer focus containment, Escape dismissal, and focus restoration;
- prevent document-level horizontal overflow at desktop and phone widths.

Non-goals:

- changing any Go service, API, SSE, PostgreSQL, workload, scenario, or monitoring contract;
- adding a general-purpose router dependency;
- changing domain measurements, retention, unavailable-evidence semantics, or emergency-stop scope;
- reducing the information shown by existing workspaces;
- inventing data or mock visualizations for presentation.

Acceptance criteria:

1. All eleven unique `PageID` values appear once in labeled navigation groups.
2. A known hash route takes precedence over persisted state; a stale value falls back to `overview`.
3. Navigation writes a stable hash, Back restores the prior page, and the compact mobile context follows the active page.
4. At widths below 980 pixels, the sidebar is off-canvas until opened and does not reserve content width.
5. Drawer focus starts on the active route, remains inside the drawer with Tab, closes with Escape or the backdrop, and returns to the trigger when dismissed.
6. At 1440×900 and 390×844, document width equals viewport width.
7. Existing dashboard tests, typecheck, and production build pass.

## Architecture And Component Boundaries

`dashboard/src/navigation.ts` is the single source of truth for shell navigation metadata. It owns groups, labels, compact labels, glyphs, known-page validation, hash parsing, initial-page selection, and hash formatting. It imports only the domain `PageID` type and has no React, transport, or storage dependency, which keeps routing rules directly unit-testable.

`dashboard/src/App.tsx` remains the dashboard composition shell. It consumes the navigation model, owns the selected page and drawer state, synchronizes browser history and `localStorage`, and renders the existing lazy-loaded workspaces. It does not alter the `LabProvider`, API client, page data flow, or page-specific evidence.

`dashboard/src/styles.css` owns the responsive and visual presentation. Desktop keeps the persistent navigation. At widths below 980 pixels the same semantic navigation becomes a fixed drawer with a backdrop; it is not duplicated into a separate mobile data structure. Wide PostgreSQL graphs remain locally scrollable instead of widening the document.

## Exact Files And Contracts Changed

- `dashboard/src/navigation.ts`
  - adds `NavigationItem` and `NavigationGroup`;
  - exports `navigationGroups` and the flattened `navigation`;
  - validates routes with `isPageID`;
  - parses hashes with `pageFromHash`;
  - resolves startup state with `initialPage`;
  - formats stable destinations with `pageHref`.
- `dashboard/src/navigation.test.ts`
  - proves page uniqueness and group order;
  - covers known and unknown hashes;
  - covers deep-link precedence, valid persisted state, stale-state fallback, and href format.
- `dashboard/src/App.tsx`
  - adds `#/page` navigation and history synchronization;
  - adds a skip link and focusable main workspace;
  - renders grouped links with `aria-current="page"`;
  - adds the mobile context, menu trigger, drawer backdrop, Escape close, focus containment, and focus restoration;
  - preserves the existing active sandbox, health, workload, budget, error, emergency-stop, page, and footer flows.
- `dashboard/src/styles.css`
  - adds shared surface, line, text, mint, warning, and danger tokens;
  - refines visual hierarchy and interaction states;
  - replaces the 72-pixel responsive rail with an off-canvas drawer;
  - adapts the top bar, content, metrics, forms, tables, and actions for phone widths;
  - preserves reduced-motion handling.
- `AGENTS.md`
  - records the navigation source-of-truth and responsive-shell invariant.
- `docs/README.md`
  - indexes this implementation record.

No endpoint, tool, table, index, function, database configuration, credential, or container contract changed.

## Request, Navigation, And Data Flow

On startup, the shell parses `window.location.hash`. A known route wins over `pcl.page`; otherwise a known persisted value is used, followed by `overview`. Selecting a navigation link prevents the browser's default hash jump, pushes `#/<page-id>` into history, updates React state and persisted state, closes the drawer, and moves focus to the main workspace.

`hashchange` and `popstate` listeners parse the location again so browser navigation restores the corresponding lazy-loaded page. Unknown hashes never become a `PageID`.

Opening the mobile drawer focuses the active navigation link. Tab and Shift+Tab wrap between the drawer's first and last focusable controls. Escape closes the drawer and restores focus to the menu trigger. Selecting a route closes the drawer and focuses the main workspace instead. The backdrop provides a pointer-accessible dismissal path and also restores trigger focus.

All page data continues to flow from `LabProvider` through the existing hooks and API/SSE services. The shell only changes orientation and presentation.

## Invariants And Expected Failure Modes

- Navigation metadata must contain each domain page exactly once.
- Hash and persisted values are untrusted strings until `isPageID` accepts them.
- A navigation change must not mutate the selected sandbox or lab data.
- Emergency stop remains continuously reachable and continues to require its existing confirmation dialog.
- The mobile drawer must not reserve document width while closed.
- Missing historical evidence remains `unavailable`; visual styling must never convert it to a numeric zero.

If a future page is added to `PageID` without navigation metadata, it will not be user-reachable through the shell. The navigation test guards uniqueness and count, while TypeScript guards known values; contributors must update the metadata and test together. If a future control is added outside the drawer while it is open, focus containment prevents keyboard focus from escaping but does not apply the HTML `inert` attribute to the background. That limitation is recorded below.

## Safety Limits, Timeouts, Cancellation, And Cleanup

This implementation introduces no database mutation, actor, workload, timeout, cancellation, or cleanup behavior. Existing operation limits and emergency-stop semantics are unchanged.

Client listeners are bounded to the mounted shell and are removed by their React effect cleanup functions. Drawer focusables are collected only when the drawer opens. No polling, animation loop, or new retained history is introduced. Existing `prefers-reduced-motion` rules reduce the new drawer and interaction transitions to near-zero duration.

## Test Strategy And Exact Validation Commands

Static and unit validation:

```bash
rtk make test
rtk make test-integration
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
rtk git diff --check
```

Live validation used the already-running loopback-only API and dashboard with the real sandbox state:

```text
http://127.0.0.1:15174/#/workspace
```

Browser checks:

- desktop viewport 1440×900;
- phone viewport 390×844;
- closed and open drawer screenshots;
- accessible menu trigger and unique Query Lab link;
- Escape dismissal;
- Query Lab selection and `#/query` URL;
- browser Back to Experiment Workspace and `#/workspace`;
- computed document, body, content, and sidebar bounds;
- visible alerts and browser console errors.

## Observed Results

On 2026-07-28 KST:

- `rtk make test` passed across the Go packages.
- `rtk make test-integration` passed against the real loopback PostgreSQL lab after the idempotent control-plane bootstrap.
- `rtk make dashboard-typecheck` passed.
- `rtk make dashboard-test` passed: 6 files and 18 tests.
- `rtk make dashboard-build` passed with Vite 8.1.4; 612 modules transformed.
- `rtk git diff --check` passed.
- At 1440×900, viewport width, document width, and body width were all 1440 pixels; the persistent sidebar measured 248 pixels and the Experiment Workspace loaded without a rendered alert.
- At 390×844, viewport width, document width, body width, and the content right edge were all 390 pixels.
- The settled closed drawer was fully off-canvas at `left: -304.5px`; opening set `aria-expanded="true"`, `sidebar open`, and a visible backdrop.
- Escape returned the drawer to `aria-expanded="false"`.
- Selecting Query Lab produced `#/query`, the compact label `Queries`, and one active `QLQuery Lab` link.
- Browser Back restored `#/workspace`, compact label `Workspace`, and the Experiment Workspace active link.

These results prove the checked shell behavior at the two named viewports and the tested navigation paths. They do not prove correctness on every browser, assistive technology, zoom level, localization, or future page composition. They also do not re-prove PostgreSQL isolation, locking, workload, or measurement behavior because those contracts were not changed.

## Design Decisions, Alternatives, And Trade-Offs

### Hash routing instead of a router dependency

The dashboard needs only eleven in-process workspaces and no nested server routes. A small validated hash contract provides deep links and history behavior without adding a routing dependency or changing server fallback configuration. A full router would add abstractions and migration work without a current requirement.

### One semantic navigation, two responsive presentations

The desktop sidebar and mobile drawer use the same DOM and metadata. Duplicating mobile navigation would risk divergent labels, order, active state, and accessibility behavior. The trade-off is that CSS controls when the drawer becomes fixed.

### Intent groups instead of implementation order

`Observe`, `Experiment`, and `Build` describe what an operator is trying to do. This makes the eleven destinations scan faster than a flat feature inventory. It also keeps monitoring and history near overview, while sandbox and SQL construction tools remain together.

### Compact emergency control on phones

The control remains visually red, visible in the first header row, and labeled `STOP` at phone width. Its full accessible name and confirmation behavior remain `Emergency stop`. This preserves safety access while leaving room for current workspace and health context.

### Preserve density rather than simplify evidence

The task changes shell hierarchy, spacing, and responsive composition but does not remove measured fields or charts. Dense database evidence remains available, with wide graphs and tables confined to local scrolling surfaces.

## Known Limitations And Operational Risks

- The drawer implements focus containment and restoration but does not mark the background workspace `inert`; screen-reader virtual navigation may still discover background content while the drawer is open.
- Hash routing is client-side and intentionally does not provide clean path URLs or server-rendered route metadata.
- The breakpoint is viewport-based rather than container-query-based.
- The phone QA covered 390×844. The stylesheet supports a 320-pixel minimum, but that exact width was not visually inspected in this implementation.
- Existing individual workspace tables and PostgreSQL-specific SVGs may require local horizontal scrolling; the invariant is that they must not widen the document.
- The visual system keeps the existing dark theme only; a light theme was not requested.

## Concrete Next Steps

1. Add a browser-level accessibility suite when the repository adopts a maintained DOM browser test environment.
2. Validate screen-reader behavior and consider applying `inert` to the background workspace while the mobile drawer is open.
3. Add automated viewport overflow checks for 320, 390, 768, 980, and 1440 pixels.
4. Keep future navigation entries in `dashboard/src/navigation.ts` and extend `navigation.test.ts` with any new `PageID`.
