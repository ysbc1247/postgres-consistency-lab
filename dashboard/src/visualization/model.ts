import type { LockSnapshot, MonitoringSnapshot, PhaseRange, TimelineEvent, WorkloadRun, WorkloadSample } from '../domain'

export const palette = {
  mint: '#72e6a1', cyan: '#72d8e8', violet: '#a993f4', amber: '#f1c36d', red: '#ff8178', slate: '#73827a', grid: '#25302a', ink: '#aebdb4',
}

export interface SeriesPoint { at: string; timestamp: number; [key: string]: string | number }

export type TimeRange =
  | { kind: 'relative'; seconds: number }
  | { kind: 'all' }
  | { kind: 'custom'; from: string; to: string }

export interface TimeBounds { from: string; to: string }
export interface TimeInterval { from: number; to: number }

export const defaultTimeRange: TimeRange = { kind: 'relative', seconds: 60 }

export interface PlanNode {
  id: string
  name: string
  relation?: string
  index?: string
  cost?: number
  actualMs?: number
  rows?: number
  loops?: number
  buffers?: number
  children: PlanNode[]
  raw: Record<string, unknown>
}

export function timeBounds<T>(items: readonly T[] | null | undefined, time: (item: T) => string): TimeBounds | undefined {
  const timestamps = (Array.isArray(items) ? items : []).map((item) => Date.parse(time(item))).filter(Number.isFinite)
  if (!timestamps.length) return undefined
  return { from: new Date(Math.min(...timestamps)).toISOString(), to: new Date(Math.max(...timestamps)).toISOString() }
}

export function mergeTimeBounds(...bounds: (TimeBounds | undefined)[]): TimeBounds | undefined {
  const available = bounds.filter((item): item is TimeBounds => Boolean(item))
  if (!available.length) return undefined
  return {
    from: new Date(Math.min(...available.map((item) => Date.parse(item.from)))).toISOString(),
    to: new Date(Math.max(...available.map((item) => Date.parse(item.to)))).toISOString(),
  }
}

export function resolveTimeInterval(range: TimeRange, bounds?: TimeBounds): TimeInterval | undefined {
  if (range.kind === 'custom') {
    const from = Date.parse(range.from)
    const to = Date.parse(range.to)
    return Number.isFinite(from) && Number.isFinite(to) && from <= to ? { from, to } : undefined
  }
  if (!bounds) return undefined
  const from = Date.parse(bounds.from)
  const to = Date.parse(bounds.to)
  if (!Number.isFinite(from) || !Number.isFinite(to)) return undefined
  return range.kind === 'all' ? { from, to } : { from: Math.max(from, to - range.seconds * 1_000), to }
}

export function withinInterval<T>(items: readonly T[] | null | undefined, interval: TimeInterval | undefined, time: (item: T) => string): T[] {
  const available = Array.isArray(items) ? items : []
  if (!interval) return [...available]
  return available.filter((item) => {
    const timestamp = Date.parse(time(item))
    return Number.isFinite(timestamp) && timestamp >= interval.from && timestamp <= interval.to
  })
}

export function validateCustomRange(from: string, to: string, bounds?: TimeBounds): string {
  const start = Date.parse(from)
  const end = Date.parse(to)
  if (!Number.isFinite(start) || !Number.isFinite(end)) return 'Choose both a valid start and end time.'
  if (start >= end) return 'Start time must be earlier than end time.'
  if (bounds && (end < Date.parse(bounds.from) || start > Date.parse(bounds.to))) return 'That range is outside the retained evidence.'
  return ''
}

export function downsample<T>(items: T[], limit: number): T[] {
  if (items.length <= limit || limit < 3) return items
  const result = [items[0]]
  const step = (items.length - 2) / (limit - 2)
  for (let index = 0; index < limit - 2; index += 1) result.push(items[Math.floor(1 + index * step)])
  result.push(items[items.length - 1])
  return result
}

export function monitoringSeries(history: MonitoringSnapshot[] | null | undefined, interval?: TimeInterval): SeriesPoint[] {
  return downsample(withinInterval(history, interval, (item) => item.collectedAt), 180).map((snapshot) => ({
    at: snapshot.collectedAt,
    timestamp: Date.parse(snapshot.collectedAt),
    active: snapshot.instance.activeSessions,
    waiting: snapshot.instance.waitingSessions,
    idleInTransaction: snapshot.instance.idleInTransaction,
    commitsPerSecond: snapshot.rates.commitsPerSecond,
    rollbacksPerSecond: snapshot.rates.rollbacksPerSecond,
    rowsPerSecond: snapshot.rates.rowsPerSecond,
    walBytesPerSecond: snapshot.rates.walBytesPerSecond,
    tempBytesPerSecond: snapshot.rates.tempBytesPerSecond,
  }))
}

export function workloadSamples(run?: WorkloadRun, interval?: TimeInterval): WorkloadSample[] {
  return withinInterval(run?.samples, interval, (item) => item.sampledAt)
}

export function workloadSeries(run?: WorkloadRun, interval?: TimeInterval): SeriesPoint[] {
  if (!run) return []
  const samples = workloadSamples(run, interval)
  return downsample(samples, 240).map((sample) => ({
    at: sample.sampledAt,
    timestamp: Date.parse(sample.sampledAt),
    phase: sample.phase,
    throughput: sample.succeededDelta ?? 0,
    errors: sample.failedDelta ?? 0,
    retries: sample.retriedDelta ?? 0,
    p50: sample.latency.p50Ms,
    p95: sample.latency.p95Ms,
    p99: sample.latency.p99Ms,
    poolInUse: sample.poolInUse ?? 0,
    poolWaiting: sample.poolWaiting ?? 0,
    walBytes: sample.databaseDelta?.walBytes ?? 0,
    tempBytes: sample.databaseDelta?.tempBytes ?? 0,
  }))
}

export function phaseBands(input: WorkloadSample[] | null | undefined): PhaseRange[] {
  const samples = Array.isArray(input) ? input : []
  if (!samples.length) return []
  const ranges: PhaseRange[] = []
  let phase = samples[0].phase
  let startedAt = samples[0].sampledAt
  samples.slice(1).forEach((sample) => {
    if (sample.phase === phase) return
    ranges.push({ id: `${phase}-${ranges.length}`, label: phaseLabel(phase), kind: phaseKind(phase), startedAt, finishedAt: sample.sampledAt })
    phase = sample.phase
    startedAt = sample.sampledAt
  })
  ranges.push({ id: `${phase}-${ranges.length}`, label: phaseLabel(phase), kind: phaseKind(phase), startedAt, finishedAt: samples[samples.length - 1].sampledAt })
  return ranges
}

export function histogramCells(samples: WorkloadSample[]): { at: string; upperMs: number; count: number }[] {
  return (Array.isArray(samples) ? samples : []).flatMap((sample) => (sample.latencyHistogram ?? []).map((bucket) => ({ at: sample.sampledAt, upperMs: bucket.upperMs, count: bucket.count })))
}

export function workerRows(samples: WorkloadSample[]): { worker: string; states: { at: string; state: string }[] }[] {
  const workers = new Map<string, { at: string; state: string }[]>()
  const available = Array.isArray(samples) ? samples : []
  available.forEach((sample) => Object.entries(sample.workerStates ?? {}).forEach(([worker, state]) => {
    const values = workers.get(worker) ?? []
    values.push({ at: sample.sampledAt, state })
    workers.set(worker, values)
  }))
  return [...workers.entries()].sort(([a], [b]) => Number(a) - Number(b)).map(([worker, states]) => ({ worker, states }))
}

export function phaseRangesWithinInterval(phases: PhaseRange[] | null | undefined, interval?: TimeInterval): PhaseRange[] {
  const available = Array.isArray(phases) ? phases : []
  if (!interval) return available
  return available.flatMap((phase) => {
    const startedAt = Date.parse(phase.startedAt)
    const finishedAt = Date.parse(phase.finishedAt)
    if (!Number.isFinite(startedAt) || !Number.isFinite(finishedAt) || finishedAt < interval.from || startedAt > interval.to) return []
    return [{ ...phase, startedAt: new Date(Math.max(startedAt, interval.from)).toISOString(), finishedAt: new Date(Math.min(finishedAt, interval.to)).toISOString() }]
  })
}

export function parsePlan(value: unknown): PlanNode | undefined {
  let root = value
  if (typeof root === 'string') {
    try { root = JSON.parse(root) } catch { return undefined }
  }
  if (Array.isArray(root)) root = root[0]
  if (!record(root)) return undefined
  const candidate = record(root.Plan) ? root.Plan : root
  return planNode(candidate as Record<string, unknown>, '0')
}

function planNode(raw: Record<string, unknown>, id: string): PlanNode {
  const plans = Array.isArray(raw.Plans) ? raw.Plans.filter(record) : []
  const shared = number(raw['Shared Hit Blocks']) + number(raw['Shared Read Blocks']) + number(raw['Local Hit Blocks']) + number(raw['Local Read Blocks'])
  return {
    id,
    name: String(raw['Node Type'] ?? 'Unknown node'),
    relation: optional(raw['Relation Name']),
    index: optional(raw['Index Name']),
    cost: optionalNumber(raw['Total Cost']),
    actualMs: optionalNumber(raw['Actual Total Time']),
    rows: optionalNumber(raw['Actual Rows'] ?? raw['Plan Rows']),
    loops: optionalNumber(raw['Actual Loops']),
    buffers: shared || undefined,
    children: plans.map((child, index) => planNode(child, `${id}.${index}`)),
    raw,
  }
}

export function flattenPlan(root?: PlanNode): PlanNode[] {
  if (!root) return []
  return [root, ...root.children.flatMap(flattenPlan)]
}

export function planFingerprint(node: PlanNode): string {
  return [node.name, node.relation ?? '', node.index ?? ''].join('|')
}

export function comparePlans(before?: PlanNode, after?: PlanNode) {
  const left = new Map(flattenPlan(before).map((node) => [planFingerprint(node), node]))
  const right = new Map(flattenPlan(after).map((node) => [planFingerprint(node), node]))
  const keys = [...new Set([...left.keys(), ...right.keys()])]
  return keys.map((key) => ({ key, before: left.get(key), after: right.get(key) }))
}

export function latestLockAt(snapshots: LockSnapshot[], timestamp?: string): LockSnapshot | undefined {
  if (!timestamp) return snapshots[snapshots.length - 1]
  const target = Date.parse(timestamp)
  return [...snapshots].reverse().find((snapshot) => Date.parse(snapshot.collectedAt) <= target) ?? snapshots[0]
}

export function timelineBounds(events: TimelineEvent[], phases: PhaseRange[]): [number, number] {
  const values = [...events.map((event) => Date.parse(event.occurredAt)), ...phases.flatMap((phase) => [Date.parse(phase.startedAt), Date.parse(phase.finishedAt)])].filter(Number.isFinite)
  if (!values.length) return [0, 1]
  const min = Math.min(...values)
  const max = Math.max(...values)
  return [min, max === min ? min + 1 : max]
}

function phaseLabel(value: string) { return value === 'warmup' ? 'Warm-up' : value === 'measurement' ? 'Measurement' : value === 'cooldown' ? 'Recovery' : value }
function phaseKind(value: string) { return value === 'cooldown' ? 'recovery' : value }
function record(value: unknown): value is Record<string, unknown> { return Boolean(value) && typeof value === 'object' && !Array.isArray(value) }
function optional(value: unknown): string | undefined { return value == null ? undefined : String(value) }
function number(value: unknown) { return typeof value === 'number' ? value : 0 }
function optionalNumber(value: unknown): number | undefined { return typeof value === 'number' ? value : undefined }
