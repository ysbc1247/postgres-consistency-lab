import { useEffect, useMemo, useState } from 'react'
import { api } from '../api/client'
import { Empty, Metric, compact, ms } from '../components/Metric'
import type { ExperimentReplay, TimelineEvent } from '../domain'
import { useLab } from '../hooks/useLab'
import { EvidencePanel, MissingEvidence, TimeControls, TimeSeriesChart } from '../visualization/Primitives'
import { ActorLanes, ExperimentTimeline, WaitGraph } from '../visualization/Graphs'
import { BudgetBars, HotKeyBars, LatencyHeatmap, PlanFlame, PlanTree, WorkerStateMatrix } from '../visualization/EvidenceViews'
import { latestLockAt, mergeTimeBounds, palette, parsePlan, phaseBands, phaseRangesWithinInterval, resolveTimeInterval, timeBounds, withinInterval, workloadSamples, workloadSeries, type PlanNode } from '../visualization/model'

export function ExperimentWorkspacePage() {
  const lab = useLab()
  const [experimentID, setExperimentID] = useState('')
  const [replay, setReplay] = useState<ExperimentReplay>()
  const [loading, setLoading] = useState(false)
  const [selectedEvent, setSelectedEvent] = useState<TimelineEvent>()
  const [selectedPlanNode, setSelectedPlanNode] = useState<PlanNode>()
  const experiments = lab.experiments

  useEffect(() => {
    if (!experimentID && experiments[0]) setExperimentID(experiments[0].id)
  }, [experimentID, experiments])
  useEffect(() => {
    if (!experimentID) { setReplay(undefined); return }
    let active = true
    setLoading(true)
    api.replay(experimentID).then((value) => { if (active) setReplay(value) }).catch(lab.reportError).finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [experimentID, lab.reportError, lab.lastEvent?.id])

  if (!lab.activeSandboxId) return <Empty>Select a sandbox to open its experiment workspace.</Empty>
  const run = replay?.workload
  const bounds = mergeTimeBounds(
    timeBounds(replay?.events, (event) => event.occurredAt),
    timeBounds(run?.samples, (sample) => sample.sampledAt),
    timeBounds(replay?.lockSnapshots, (snapshot) => snapshot.collectedAt),
    timeBounds(replay?.phases.flatMap((phase) => [phase.startedAt, phase.finishedAt]), (timestamp) => timestamp),
  )
  const interval = resolveTimeInterval(lab.timeRange, bounds)
  const samples = workloadSamples(run, interval)
  const series = workloadSeries(run, interval)
  const phases = replay?.phases.length ? phaseRangesWithinInterval(replay.phases, interval) : phaseBands(samples)
  const events = withinInterval(replay?.events, interval, (event) => event.occurredAt)
  const lockSnapshots = withinInterval(replay?.lockSnapshots, interval, (snapshot) => snapshot.collectedAt)
  const snapshot = latestLockAt(lockSnapshots, lab.selectedTimestamp) ?? (lab.timeRange.kind === 'custom' ? undefined : replay?.live?.locks ?? lab.locks)
  const planArtifact = replay?.planArtifacts.at(-1)
  const plan = parsePlan(planFromArtifact(planArtifact?.content))
  const selectedExperiment = experiments.find((item) => item.id === experimentID)

  return <div className="page-stack workspace-page">
    <section className="page-heading"><div><p className="kicker">Synchronized evidence</p><h1>Experiment Workspace</h1><p>One cursor aligns lifecycle events, workload metrics, worker states, PostgreSQL waits, and saved plans. Every zero is measured; missing historical evidence is labeled unavailable.</p></div><div className="workspace-picker"><label><span>Experiment</span><select value={experimentID} onChange={(event) => { setExperimentID(event.target.value); setSelectedEvent(undefined); lab.setSelectedTimestamp(undefined) }}><option value="">Select experiment</option>{experiments.map((item) => <option value={item.id} key={item.id}>{item.name} · {item.status}</option>)}</select></label></div></section>
    <TimeControls range={lab.timeRange} setRange={lab.setTimeRange} bounds={bounds} selectedTimestamp={lab.selectedTimestamp} clearSelection={() => lab.setSelectedTimestamp(undefined)} />
    {loading && <div className="skeleton page-skeleton" />}
    {!loading && !replay && <Empty>Select an experiment to load its bounded replay.</Empty>}
    {replay && <>
      <section className="workspace-summary panel"><div><p className="kicker">{replay.experiment.type} replay</p><h2>{replay.experiment.name}</h2><code>{replay.experiment.id}</code></div><div className="pill-row"><span className={`pill ${replay.experiment.status}`}>{replay.experiment.status}</span><span className="pill">PG {replay.postgresqlVersion}</span><span className="pill">{replay.samplingIntervalMs}ms samples</span><span className="pill">{replay.events.length} events</span></div><p>{replay.scope.missingValues}</p></section>
      <EvidencePanel eyebrow="Lifecycle" title="Experiment timeline" description="Phase bands and durable events drive the shared inspection cursor." badge={<span className="timestamp">{new Date(replay.collectedAt).toLocaleString()}</span>}>
        <ExperimentTimeline events={events} phases={phases} selectedTimestamp={lab.selectedTimestamp} onSelect={(timestamp) => { lab.setSelectedTimestamp(timestamp); setSelectedEvent(nearestEvent(events, timestamp)) }} />
      </EvidencePanel>
      {run ? <>
        <section className="metric-grid six"><Metric label="Attempted" value={compact.format(run.attempted)} hint="cumulative run" /><Metric label="Succeeded" value={compact.format(run.succeeded)} hint="cumulative run" /><Metric label="Failed" value={compact.format(run.failed)} hint="cumulative run" /><Metric label="p95 latency" value={ms(run.latency.p95Ms)} hint="retained observations" /><Metric label="Rollbacks" value={compact.format(run.rollbacks)} hint="transactions" /><Metric label="Rows affected" value={compact.format(run.rowsAffected)} hint="bounded total" /></section>
        <section className="evidence-grid two">
          <EvidencePanel eyebrow="Traffic" title="Throughput, failures, and retries"><TimeSeriesChart data={series} phases={phases} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} series={[{ key: 'throughput', label: 'Succeeded/s', color: palette.mint, kind: 'area' }, { key: 'errors', label: 'Failed/s', color: palette.red, kind: 'bar' }, { key: 'retries', label: 'Retries/s', color: palette.amber, kind: 'line' }]} /></EvidencePanel>
          <EvidencePanel eyebrow="Tail latency" title="p50, p95, and p99"><TimeSeriesChart data={series} phases={phases} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} series={[{ key: 'p50', label: 'p50 ms', color: palette.cyan }, { key: 'p95', label: 'p95 ms', color: palette.mint }, { key: 'p99', label: 'p99 ms', color: palette.violet }]} /></EvidencePanel>
          <EvidencePanel eyebrow="Distribution" title="Latency heatmap" description="Each column is one real sample; color is the interval bucket count."><LatencyHeatmap run={run} samples={samples} /></EvidencePanel>
          <EvidencePanel eyebrow="Concurrency" title="Worker-state matrix"><WorkerStateMatrix run={run} samples={samples} /></EvidencePanel>
          <EvidencePanel eyebrow="Safety" title="Budget consumption"><BudgetBars run={run} /></EvidencePanel>
          <EvidencePanel eyebrow="Skew" title="Most selected targets"><HotKeyBars run={run} samples={samples} /></EvidencePanel>
        </section>
      </> : <MissingEvidence>{replay.unavailable.includes('workload metric samples') ? 'This experiment did not produce workload metric samples.' : 'No workload is associated with this experiment.'}</MissingEvidence>}
      <section className="evidence-grid two">
        <EvidencePanel eyebrow="Lock evidence" title="PostgreSQL wait-for graph" badge={<span className="pill">{snapshot?.edges.length ?? 0} edges</span>}><WaitGraph snapshot={snapshot} /></EvidencePanel>
        <EvidencePanel eyebrow="Session lanes" title="Managed actor state"><ActorLanes actors={lab.actors.filter((actor) => actor.experimentId === replay.experiment.id)} snapshot={snapshot} /></EvidencePanel>
      </section>
      {plan ? <section className="evidence-grid two"><EvidencePanel eyebrow="Saved plan" title="Execution-plan tree"><PlanTree root={plan} selectedID={selectedPlanNode?.id} onSelect={setSelectedPlanNode} /></EvidencePanel><EvidencePanel eyebrow="Relative work" title="Plan flame bars"><PlanFlame root={plan} onSelect={setSelectedPlanNode} />{selectedPlanNode && <pre className="plan-json compact-json">{JSON.stringify(selectedPlanNode.raw, null, 2)}</pre>}</EvidencePanel></section> : <MissingEvidence>No query-plan artifact belongs to this experiment.</MissingEvidence>}
      <section className="evidence-grid rail-grid"><EvidencePanel eyebrow="Inspection" title={selectedEvent?.label ?? 'Select a timeline event'}>{selectedEvent ? <><dl className="evidence-dl"><div><dt>Occurred</dt><dd>{new Date(selectedEvent.occurredAt).toLocaleString()}</dd></div><div><dt>Category</dt><dd>{selectedEvent.category}</dd></div><div><dt>Type</dt><dd><code>{selectedEvent.type}</code></dd></div></dl><pre className="plan-json compact-json">{JSON.stringify(selectedEvent.payload, null, 2)}</pre></> : <div className="chart-empty">Choose an event marker to inspect its bounded payload.</div>}</EvidencePanel><EvidencePanel eyebrow="Scope" title="Measurement semantics"><dl className="evidence-dl"><div><dt>Database counters</dt><dd>{replay.scope.databaseCounters}</dd></div><div><dt>Relations</dt><dd>{replay.scope.relationStatistics}</dd></div><div><dt>Unavailable</dt><dd>{replay.unavailable.join(', ') || 'none'}</dd></div><div><dt>Selected status</dt><dd>{selectedExperiment?.status}</dd></div></dl></EvidencePanel></section>
    </>}
  </div>
}

function nearestEvent(events: TimelineEvent[], timestamp: string) {
  const target = Date.parse(timestamp)
  return [...events].sort((a, b) => Math.abs(Date.parse(a.occurredAt) - target) - Math.abs(Date.parse(b.occurredAt) - target))[0]
}

function planFromArtifact(content: unknown) {
  if (content && typeof content === 'object' && 'plan' in content) return (content as { plan?: unknown }).plan
  return content
}
