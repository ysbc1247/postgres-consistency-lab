import type { PlanNode } from './model'
import type { WorkloadRun, WorkloadSample } from '../domain'
import { comparePlans, flattenPlan, histogramCells, palette, workerRows } from './model'

export function LatencyHeatmap({ run, samples: selectedSamples }: { run: WorkloadRun; samples?: WorkloadSample[] }) {
  const samples = (selectedSamples ?? run.samples ?? []).slice(-60)
  const cells = histogramCells(samples)
  if (!cells.length) return <div className="chart-empty">Latency buckets are unavailable for this older run.</div>
  const bounds = [...new Set(cells.map((cell) => cell.upperMs))]
  const maximum = Math.max(1, ...cells.map((cell) => cell.count))
  return <div className="heatmap-scroll"><div className="heatmap" style={{ gridTemplateColumns: `74px repeat(${samples.length}, minmax(8px, 1fr))` }} role="img" aria-label="Latency distribution heatmap over retained workload samples">
    {bounds.map((bound) => <div className="heatmap-row" key={bound} style={{ display: 'contents' }}><span className="heatmap-label">≤ {bound >= 1000 ? `${bound / 1000}s` : `${bound}ms`}</span>{samples.map((sample) => { const count = sample.latencyHistogram?.find((bucket) => bucket.upperMs === bound)?.count ?? 0; return <span key={`${sample.sampledAt}-${bound}`} className="heat-cell" style={{ '--heat': String(count / maximum) } as React.CSSProperties} title={`${new Date(sample.sampledAt).toLocaleTimeString()} · ≤${bound}ms: ${count}`} /> })}</div>)}
  </div></div>
}

export function WorkerStateMatrix({ run, samples: selectedSamples }: { run: WorkloadRun; samples?: WorkloadSample[] }) {
  const samples = (selectedSamples ?? run.samples ?? []).slice(-60)
  const rows = workerRows(samples)
  if (!rows.length) return <div className="chart-empty">Worker-state snapshots are unavailable for this older run.</div>
  return <div className="worker-matrix" role="img" aria-label="Worker state matrix over time">{rows.map((row) => <div className="worker-row" key={row.worker}><code>W{row.worker}</code><div>{row.states.map((point) => <span key={point.at} className={`worker-cell state-${point.state}`} title={`${new Date(point.at).toLocaleTimeString()} · ${point.state}`} />)}</div><small>{row.states.at(-1)?.state.replaceAll('_', ' ')}</small></div>)}</div>
}

export function BudgetBars({ run }: { run: WorkloadRun }) {
  const items = [
    ['Operations', run.attempted, run.config.budgets.maxOperations],
    ['Rows', run.rowsAffected, run.config.budgets.maxRows],
    ['WAL bytes', run.experimentDelta?.walBytes ?? 0, run.config.budgets.maxWalBytes],
    ['Temp bytes', run.experimentDelta?.tempBytes ?? 0, run.config.budgets.maxTempBytes],
  ] as const
  return <div className="budget-bars">{items.map(([label, used, maximum]) => { const ratio = maximum ? Math.min(1, used / maximum) : 0; return <div key={label}><header><span>{label}</span><code>{used.toLocaleString()} / {maximum.toLocaleString()}</code></header><div className="budget-track"><span className={ratio > .85 ? 'danger-fill' : ''} style={{ width: `${ratio * 100}%` }} /></div></div> })}</div>
}

export function PlanTree({ root, selectedID, onSelect }: { root?: PlanNode; selectedID?: string; onSelect: (node: PlanNode) => void }) {
  if (!root) return <div className="chart-empty">No parseable PostgreSQL JSON plan is available.</div>
  const render = (node: PlanNode, depth = 0): React.ReactNode => <div className="plan-branch" key={node.id} style={{ '--depth': depth } as React.CSSProperties}><button className={`plan-node ${selectedID === node.id ? 'selected' : ''}`} onClick={() => onSelect(node)}><span className="plan-node-type">{node.name}</span><strong>{node.relation ?? node.index ?? 'operation'}</strong><small>{node.actualMs == null ? `cost ${display(node.cost)}` : `${display(node.actualMs)} ms`} · {display(node.rows)} rows · {display(node.loops)} loops</small></button>{node.children.length > 0 && <div className="plan-children">{node.children.map((child) => render(child, depth + 1))}</div>}</div>
  return <div className="plan-tree" role="tree" aria-label="PostgreSQL execution plan tree">{render(root)}</div>
}

export function PlanFlame({ root, onSelect }: { root?: PlanNode; onSelect: (node: PlanNode) => void }) {
  const nodes = flattenPlan(root)
  if (!nodes.length) return null
  const maximum = Math.max(1, ...nodes.map((node) => node.actualMs ?? node.cost ?? 0))
  return <div className="plan-flame" aria-label="Relative plan node time or cost bars">{nodes.map((node) => { const value = node.actualMs ?? node.cost ?? 0; return <button key={node.id} onClick={() => onSelect(node)} title={`${node.name}: ${display(value)}`}><span style={{ width: `${Math.max(2, value / maximum * 100)}%`, background: node.actualMs == null ? palette.violet : palette.mint }} /><code>{node.id}</code><strong>{node.name}</strong><small>{display(value)} {node.actualMs == null ? 'cost' : 'ms'}</small></button> })}</div>
}

export function PlanDiff({ before, after }: { before?: PlanNode; after?: PlanNode }) {
  const rows = comparePlans(before, after)
  if (!before || !after) return <div className="chart-empty">Capture two query plans to enable structural and metric comparison.</div>
  return <div className="plan-diff"><header><span>Node</span><span>Before</span><span>After</span><span>Delta</span></header>{rows.map(({ key, before: left, after: right }) => { const l = left?.actualMs ?? left?.cost; const r = right?.actualMs ?? right?.cost; const delta = l != null && r != null ? r - l : undefined; return <div key={key}><strong>{right?.name ?? left?.name}</strong><span>{l == null ? 'missing' : display(l)}</span><span>{r == null ? 'missing' : display(r)}</span><span className={delta != null && delta < 0 ? 'good' : delta != null && delta > 0 ? 'bad' : ''}>{delta == null ? 'not matched' : `${delta > 0 ? '+' : ''}${display(delta)}`}</span></div> })}</div>
}

export function HotKeyBars({ run, samples: selectedSamples }: { run: WorkloadRun; samples?: WorkloadSample[] }) {
  const items = (selectedSamples ?? run.samples ?? []).at(-1)?.hotKeys ?? []
  if (!items.length) return <div className="chart-empty">Hot-target evidence is unavailable for this older run.</div>
  const maximum = Math.max(...items.map((item) => item.count), 1)
  return <div className="hot-key-bars">{items.map((item) => <div key={item.key}><code>{item.key}</code><span><i style={{ width: `${item.count / maximum * 100}%` }} /></span><strong>{item.count.toLocaleString()}</strong></div>)}</div>
}

function display(value?: number) { return value == null ? '—' : value >= 100 ? value.toFixed(0) : value.toFixed(2) }
