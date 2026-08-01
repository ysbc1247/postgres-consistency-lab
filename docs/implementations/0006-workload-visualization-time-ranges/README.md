# Workload Visualization Safety And Dashboard Time Ranges

## Problem And Production-Style Motivation

Starting a bounded workload could replace Workload Studio with the page error
boundary:

```text
Visualization render failure
This view could not be rendered
Cannot read properties of null (reading 'length')
```

The failure occurred during the legitimate interval between workload creation
and the first one-second sample. The Go manager initialized `Samples` as an
empty slice, but `cloneRun` copied a zero-length slice onto `nil`. JSON therefore
encoded the cloned live snapshot as `"samples": null`. The dashboard contract
declared an array, and workload heatmap/state views immediately used array
operations.

The dashboard also had three different notions of time. Overview, Monitoring,
and Experiment Workspace exposed a small window selector, while Workload Studio
and History had no time controls. Histograms, worker states, phase bands,
events, and lock snapshots could therefore show a different interval from the
line chart beside them. Production diagnosis needs one visible, testable time
boundary across all related evidence.

## Goals, Non-Goals, And Acceptance Criteria

### Goals

- Guarantee that live workload API snapshots encode empty samples as `[]`.
- Normalize older or transitional `samples: null` payloads at the dashboard API
  boundary and keep every workload evidence component null-safe.
- Provide recent 1m, 5m, and 15m presets, full retained history, and a custom
  absolute start/end range on every page with chronological evidence.
- Resolve one inclusive interval per page and apply it to charts, phase bands,
  lifecycle events, lock snapshots, latency histograms, worker matrices, and
  hot-target evidence.
- Preserve the shared chart cursor, validate custom ranges inline, persist the
  selected range across page navigation/reload, and keep native date edits
  stable during live refreshes.
- Keep browser retention, chart point counts, responsive layout, and sandbox
  identity boundaries explicit and bounded.

### Non-Goals

- Adding a server-side arbitrary historical monitoring query.
- Presenting current PostgreSQL catalog tables or cumulative run totals as if
  they were sampled historical values.
- Increasing the durable per-workload sample cap of 600.
- Changing workload safety budgets, SQL execution, cancellation, or database
  mutation permissions.
- Replacing Recharts or the existing native PostgreSQL-specific visualizations.

### Acceptance Criteria

1. A bounded workload renders an unavailable/empty evidence state before its
   first sample instead of throwing.
2. Go live-run snapshots marshal empty `samples` as a JSON array.
3. 1m/5m/15m/all presets and valid custom absolute ranges update the shared
   range state and clear an obsolete cursor.
4. Invalid or out-of-retention custom ranges stay unapplied, preserve the draft,
   and display an accessible inline error.
5. The resolved interval filters every chronological evidence family on the
   page, including clipped phase ranges.
6. Switching sandboxes clears browser-only monitoring/event history.
7. The controls fit a 390-pixel viewport without document overflow.
8. Go unit/integration/race checks and dashboard typecheck/test/build pass.

## Architecture And Component Boundaries

```text
internal/workload.Run.Samples
        │ always [] or populated array in JSON
        ▼
dashboard API normalization
        │ legacy null → unavailable empty collection
        ▼
LabProvider shared TimeRange
        │ relative | all | custom absolute
        ▼
page evidence bounds ── resolve one inclusive TimeInterval
        │
        ├─ Recharts series
        ├─ clipped workload/experiment phases
        ├─ lifecycle events and lock snapshots
        ├─ latency histogram and worker-state samples
        └─ hot-target latest sample in range
```

Go owns the transport guarantee. The dashboard client is a compatibility
boundary for already persisted/older payloads. `visualization/model.ts` owns
pure timestamp parsing, bound merging, interval resolution, filtering, phase
clipping, and downsampling. Pages select their available evidence collections
and pass one resolved interval to reusable views. `TimeControls` owns only the
operator interaction and validation presentation; it does not infer data.

## Exact Files, Packages, Contracts, And Configuration Changed

### Backend contract and test

- `internal/workload/manager.go`
  - `cloneRun` now appends into an allocated zero-length slice, preserving an
    empty JSON array for a live run with no samples.
- `internal/workload/manager_test.go`
  - `TestCloneRunPreservesEmptySamplesArrayContract` checks both non-nil slice
    identity and the exact `"samples":[]` JSON contract.

### Dashboard data and state

- `dashboard/src/api/client.ts`
  - normalizes workload list/start/get/cancel and replay workload samples;
  - normalizes replay collection fields used by visualization code.
- `dashboard/src/hooks/useLab.tsx`
  - replaces `timeWindowSeconds` with the `TimeRange` union;
  - persists a validated preference under `pcl.timeRange`;
  - clears the selected cursor when the range changes;
  - clears browser history when sandbox identity changes;
  - caps monitoring history at 360 snapshots, approximately 18 minutes at the
    nominal three-second refresh interval.
- `dashboard/src/visualization/model.ts`
  - adds `TimeRange`, `TimeBounds`, `TimeInterval`, `timeBounds`,
    `mergeTimeBounds`, `resolveTimeInterval`, `withinInterval`,
    `validateCustomRange`, `workloadSamples`, and
    `phaseRangesWithinInterval`;
  - makes workload phase, histogram, and worker-state transforms tolerate
    absent collections;
  - keeps chart downsampling capped at 180 monitoring or 240 workload points.

### Dashboard interaction and views

- `dashboard/src/visualization/Primitives.tsx`
  - provides accessible 1m/5m/15m/all buttons, custom native
    `datetime-local` inputs, retention readout, cursor readout, inline
    validation, and optional capture pause;
  - leaves in-progress native input values browser-owned so periodic React
    rerenders cannot erase an operator draft.
- `dashboard/src/visualization/EvidenceViews.tsx`
  - accepts the already filtered sample collection for latency, worker, and
    hot-target views and treats legacy null collections as unavailable.
- `dashboard/src/pages/OverviewPage.tsx`
- `dashboard/src/pages/WorkloadPage.tsx`
- `dashboard/src/pages/MonitoringPage.tsx`
- `dashboard/src/pages/ExperimentWorkspacePage.tsx`
- `dashboard/src/pages/HistoryPage.tsx`
  - compute page bounds, resolve one interval, and pass it to chronological
    evidence. Workload Studio labels full-run budgets/latency separately from
    selected-range successes.
- `dashboard/src/styles.css`
  - adds sticky desktop controls, a compact segmented preset group, responsive
    custom-range layout, visible active/focus/error states, and mobile stacking.

### Tests and durable documentation

- `dashboard/src/api/client.test.ts`
- `dashboard/src/visualization/model.test.ts`
- `dashboard/src/visualization/EvidenceViews.test.tsx`
- `dashboard/src/visualization/Primitives.test.tsx`
- `AGENTS.md`
- `README.md`
- `docs/README.md`
- `docs/architecture.md`
- `docs/design/experiment-platform.md`
- `docs/implementations/0005-visual-experiment-observability/README.md`
- `docs/implementations/0006-workload-visualization-time-ranges/README.md`

No endpoint path, database table, index, function, credential, or Docker port
changed.

## Request, Time, Concurrency, And Data Flow

1. Workload start returns a live `Run`. A pre-sample clone now contains a
   non-nil zero-length sample slice, so JSON emits `[]`.
2. The dashboard client normalizes a legacy null to `[]` before it reaches the
   provider or a page.
3. Each chronological page combines the earliest/latest timestamps available
   from its monitoring snapshots, workload samples, replay events, phases, and
   lock snapshots.
4. A relative range anchors to the latest retained timestamp. This makes
   “recent 5m” correct for a historical replay instead of comparing old samples
   with the operator's wall clock.
5. Full retention uses the exact page bounds. A custom range parses local native
   input values into ISO timestamps and must have `from < to` and overlap the
   retained bounds.
6. One `TimeInterval` inclusively filters all chronological collections. Phase
   bands that overlap the range are clipped at its edges.
7. Dense filtered collections are downsampled only after filtering, preserving
   range endpoints.
8. A chart click updates the shared cursor. Selecting a new range clears the
   cursor so an off-range reference line cannot remain visible.
9. Live SSE/poll refreshes may change retained bounds, but custom draft inputs
   are not rewritten. Apply is the only action that changes the shared custom
   range.

No PostgreSQL transaction path changed. Workload workers, one-second sample
collection, budgets, cancellations, and cleanup retain their existing locking
and timeout behavior.

## Invariants And Expected Failure Modes

- Workload `samples` is an array at the Go JSON boundary; compatibility
  normalization still treats legacy null as unavailable evidence.
- Missing evidence never becomes a fabricated numeric zero.
- A page uses one resolved interval for every chronological evidence family.
- Relative ranges anchor to retained evidence, not `Date.now()`.
- Filtering is inclusive and occurs before downsampling.
- A custom range cannot apply if timestamps are invalid, reversed, or entirely
  outside retained evidence.
- Periodic refreshes cannot overwrite a custom range draft.
- Browser history never crosses an active-sandbox change.
- Current-only/cumulative panels retain explicit labels and do not claim
  historical range semantics.

Expected failure states are an empty chart before the first sample, an
“unavailable” heatmap for an older report without buckets, a disabled custom
Apply button before timestamped evidence exists, or an inline range validation
message. None should reach the page error boundary.

## Safety Limits, Timeouts, Cancellation, And Cleanup

- Durable workload samples remain capped at 600 per workload.
- Browser monitoring history is capped at 360 snapshots; SSE event history
  remains capped at 500.
- Rendered monitoring/workload charts remain capped at 180/240 points.
- 15 minutes fits within the nominal 18-minute monitoring buffer; background
  tab throttling can reduce the number of collected points but cannot make the
  buffer unbounded.
- Custom ranges select only already returned evidence. They cannot request
  arbitrary server history or SQL.
- Existing statement, lock, idle-transaction, actor TTL, workload duration,
  row/WAL/temp/operation budget, cancellation, and emergency-stop controls are
  unchanged.
- Runtime acceptance workloads exited naturally or through the configured
  `max_operations` safety limit; workers returned connections and required no
  manual backend termination.

## Test Strategy And Exact Validation Commands

```bash
rtk make test
rtk make test-integration
rtk docker run --rm --add-host=host.docker.internal:host-gateway \
  -e CGO_ENABLED=1 \
  -e DATABASE_URL='postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable' \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v 'pg-consistency-lab-go-build:/root/.cache/go-build' \
  -v "$PWD:/workspace" -w /workspace golang:1.25 \
  go test -race -count=1 -tags=integration ./internal/workload ./internal/api
rtk docker run --rm \
  -v 'pg-consistency-lab-go-mod:/go/pkg/mod' \
  -v 'pg-consistency-lab-go-build:/root/.cache/go-build' \
  -v "$PWD:/workspace" -w /workspace golang:1.25-alpine go vet ./...
rtk make dashboard-typecheck
rtk make dashboard-test
rtk make dashboard-build
rtk git diff --check
```

Browser acceptance uses the loopback dashboard at `http://127.0.0.1:15174`
against the loopback API at `http://127.0.0.1:18082` and real PostgreSQL at
`127.0.0.1:54329`.

## Observed Results

| Check | Fresh observed result |
| --- | --- |
| Go unit suite | all packages passed |
| Real PostgreSQL integration suite | all tagged packages passed |
| Race detector | `internal/workload` passed in 9.342s; `internal/api` passed in 1.197s |
| Go vet | passed with no findings |
| Dashboard typecheck | passed |
| Dashboard tests | 5 files, 15 tests passed |
| Dashboard production build | passed; CSS 31.43 kB / 7.67 kB gzip, initial JS 211.40 kB / 67.11 kB gzip, primitives chunk 413.73 kB / 116.93 kB gzip |
| Pre-first-sample browser state | Workload Studio remained mounted, one time-control bar rendered, no error boundary |
| Normal workload `wrk_698852b679da767d452e0397` | completed; 8,151 attempted, 8,148 succeeded, 3 failed, 10 samples |
| Normal workload `wrk_8420c7078633e4d1094365c0` | completed; 8,181 attempted, 8,177 succeeded, 4 failed, 10 samples |
| Safety workload `wrk_4a179e711cca2da8a23bbb01` | stopped at `max_operations`; 20,003 attempted, 20,002 succeeded, 1 failed, 27 samples |
| Preset controls | 15m and All exposed the correct single pressed state and readout |
| Custom range | valid range applied; reversed range showed `Start time must be earlier than end time.` and preserved the draft |
| Live custom draft | native start/end values remained unchanged across a 3.5-second refresh interval |
| Responsive browser | 390px viewport, 390px document scroll width; controls 294px and form 272px wide, no horizontal overflow |
| Clean browser reload | no render failure and no console warnings/errors |

These results demonstrate the local contract, filtering behavior, safety stop,
and responsive interaction. They do not prove long-term monitoring durability,
production browser performance, production capacity, or exact workload
attribution for cluster-wide PostgreSQL counters.

## Design Decisions, Alternatives, And Trade-Offs

1. **Fix the producer and defend the consumer.** Backend-only correction would
   still leave persisted/older payloads capable of crashing the dashboard.
   Frontend-only null coalescing would leave the API contract dishonest.
2. **One discriminated range type.** Separate seconds/from/to fields allow
   contradictory states. `relative | all | custom` makes the active mode
   explicit and serializable.
3. **Anchor relative time to retained evidence.** `Date.now()` would empty every
   historical replay. The latest page timestamp supports live and replay views.
4. **Filter before downsampling.** Downsampling a full run first can erase both
   endpoints of a narrow custom range.
5. **Native datetime inputs with browser-owned drafts.** Controlled inputs were
   vulnerable to periodic parent renders and synthetic date-input behavior.
   Reading native values on Apply preserves in-progress operator intent.
6. **A bounded 360-snapshot buffer.** At three-second polling it provides a
   modest cushion over 15 minutes without introducing server persistence or
   unbounded memory.
7. **No false historical cards.** Current catalog tables and cumulative run
   summaries remain labeled current/full-run rather than being silently
   recomputed from incomplete samples.
8. **Shared page control instead of per-chart controls.** One sticky selector
   makes comparisons coherent and avoids repetitive control chrome.

## Known Limitations And Operational Risks

- Live monitoring history remains browser-memory-only and begins when the app
  is open. Durable experiment replay is the historical source of truth.
- A 15-minute preset cannot recover monitoring samples that the browser never
  captured because it was closed, suspended, or heavily throttled.
- Custom ranges are limited to evidence already returned to the page; there is
  no server-side monitoring history query.
- Current PostgreSQL catalog tables, active actors, and cumulative workload
  budgets do not have full sampled history. They remain explicitly current or
  full-run while chronological panels follow the range.
- The provider's capture-pause behavior intentionally creates a browser-history
  gap; resume does not fabricate missed samples.
- Native datetime presentation follows the operator's browser locale/timezone,
  while stored range values use ISO timestamps.
- Recharts remains the largest lazy dashboard chunk.

## Concrete Next Steps

1. Add a bounded server-side monitoring history contract if durable custom DBM
   ranges become a requirement.
2. Persist periodic lock snapshots for full-range actor/wait replay.
3. Add explicit selected-range aggregate summaries when the backend provides
   valid interval histogram aggregation semantics.
4. Add browser interaction tests with a supported DOM runtime if native date
   controls become part of automated CI acceptance.
5. Measure background-tab sampling drift before increasing the 360-snapshot
   limit.
