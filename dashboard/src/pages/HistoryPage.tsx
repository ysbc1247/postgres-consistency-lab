import { useState } from 'react'
import { api } from '../api/client'
import { Empty, compact } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import type { Artifact, ExperimentReplay } from '../domain'
import { ExperimentTimeline, WaitGraph } from '../visualization/Graphs'
import { TimeControls, TimeSeriesChart } from '../visualization/Primitives'
import { mergeTimeBounds, palette, phaseRangesWithinInterval, resolveTimeInterval, timeBounds, withinInterval, workloadSeries } from '../visualization/model'

export function HistoryPage() {
  const lab = useLab()
  const { activeSandboxId, experiments, reportError, refreshLive } = lab
  const [selected, setSelected] = useState('')
  const [artifacts, setArtifacts] = useState<Artifact[]>([])
  const [replay, setReplay] = useState<ExperimentReplay>()
  const bounds = mergeTimeBounds(
    timeBounds(replay?.events, (event) => event.occurredAt),
    timeBounds(replay?.workload?.samples, (sample) => sample.sampledAt),
    timeBounds(replay?.lockSnapshots, (snapshot) => snapshot.collectedAt),
    timeBounds(replay?.phases.flatMap((phase) => [phase.startedAt, phase.finishedAt]), (timestamp) => timestamp),
  )
  const interval = resolveTimeInterval(lab.timeRange, bounds)
  const events = withinInterval(replay?.events, interval, (event) => event.occurredAt)
  const phases = phaseRangesWithinInterval(replay?.phases, interval)
  const lockSnapshots = withinInterval(replay?.lockSnapshots, interval, (snapshot) => snapshot.collectedAt)
  if (!activeSandboxId) return <Empty>Select a sandbox to inspect experiment history.</Empty>
  async function inspect(id: string) { setSelected(id); try { const [nextArtifacts, nextReplay] = await Promise.all([api.artifacts(id), api.replay(id)]); setArtifacts(nextArtifacts); setReplay(nextReplay) } catch (reason) { reportError(reason) } }
  async function cancel(id: string) { try { await api.cancelExperiment(id); await refreshLive() } catch (reason) { reportError(reason) } }
  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Durable control plane</p><h1>Experiment History</h1><p>Configurations, state transitions, SQLSTATE summaries, invariant results, database deltas, plans, and bounded reports survive UI refreshes.</p></div></section>
    <section className="split-grid history-layout"><section className="panel table-panel"><div className="table-scroll"><table><thead><tr><th>Experiment</th><th>Type</th><th>Status</th><th>Started</th><th>Error</th><th /></tr></thead><tbody>{experiments.map((item) => { const cancellable = ['created', 'running', 'cancelling'].includes(item.status) && ['workload', 'query'].includes(item.type); return <tr key={item.id} className={selected === item.id ? 'selected-row' : ''}><td><strong>{item.name}</strong><code className="block">{item.id}</code></td><td>{item.type}</td><td><span className={`pill ${item.status}`}>{item.status}</span></td><td>{new Date(item.startedAt ?? item.createdAt).toLocaleString()}</td><td>{item.safeErrorCode ?? '—'}</td><td><div className="inline-actions"><button className="secondary small" onClick={() => inspect(item.id)}>Replay</button>{cancellable && <button className="danger small" onClick={() => cancel(item.id)}>Cancel</button>}</div></td></tr> })}</tbody></table></div></section><section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Artifacts</p><h2>{artifacts.length} bounded records</h2></div></header>{!selected ? <Empty>Select an experiment.</Empty> : artifacts.length === 0 ? <Empty>No artifacts saved for this experiment.</Empty> : <div className="stack-list">{artifacts.map((item) => <article className="artifact-card" key={item.id}><div><span className="pill">{item.type}</span><strong>{item.label}</strong><small>{compact.format(item.contentBytes)} bytes · {new Date(item.createdAt).toLocaleString()}</small></div><details><summary>Inspect JSON evidence</summary><pre className="plan-json">{JSON.stringify(item.content, null, 2)}</pre></details></article>)}</div>}</section></section>
    {replay && <><TimeControls range={lab.timeRange} setRange={lab.setTimeRange} bounds={bounds} selectedTimestamp={lab.selectedTimestamp} clearSelection={() => lab.setSelectedTimestamp(undefined)} /><section className="history-replay evidence-grid two"><section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Visual replay</p><h2>{replay.experiment.name}</h2></div><span className="pill">{events.length} events in range</span></header><ExperimentTimeline events={events} phases={phases} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} />{replay.workload && <TimeSeriesChart height={190} data={workloadSeries(replay.workload, interval)} phases={phases} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} series={[{ key: 'throughput', label: 'Succeeded/s', color: palette.mint, kind: 'area' }, { key: 'p95', label: 'p95 ms', color: palette.amber, axis: 'right' }]} />}</section><section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Historical lock evidence</p><h2>{lockSnapshots.length} snapshots in range</h2></div></header><WaitGraph snapshot={lockSnapshots.at(-1)} />{replay.unavailable.length > 0 && <div className="notice"><strong>Unavailable</strong><span>{replay.unavailable.join(', ')}</span></div>}</section></section></>}
  </div>
}
