import { Empty, Metric, compact, ms } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import { EvidencePanel, TimeControls, TimeSeriesChart } from '../visualization/Primitives'
import { WaitGraph } from '../visualization/Graphs'
import { mergeTimeBounds, monitoringSeries, palette, phaseBands, resolveTimeInterval, timeBounds, workloadSamples, workloadSeries } from '../visualization/model'

export function OverviewPage() {
  const lab = useLab()
  const { monitoring, workloads, actors, activeSandboxId } = lab
  if (!activeSandboxId) return <Empty>Create or select a sandbox to begin an experiment.</Empty>
  if (!monitoring) return <div className="skeleton page-skeleton" />
  const active = workloads.find((run) => ['warming_up', 'measuring', 'cooling_down', 'cancelling'].includes(run.status))
  const instance = monitoring.instance
  const bounds = mergeTimeBounds(timeBounds(lab.monitoringHistory, (snapshot) => snapshot.collectedAt), timeBounds(active?.samples, (sample) => sample.sampledAt))
  const interval = resolveTimeInterval(lab.timeRange, bounds)
  const samples = workloadSamples(active, interval)
  const databaseSeries = monitoringSeries(lab.monitoringHistory, interval)
  const runSeries = workloadSeries(active, interval)
  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Operational overview</p><h1>PostgreSQL under evidence</h1><p>Current gauges, interval rates, and cumulative counters are labeled separately. Correlation is shown; causation is not inferred.</p></div><span className="timestamp">Sampled {new Date(monitoring.collectedAt).toLocaleTimeString()}</span></section>
    <section className="metric-grid six">
      <Metric label="Active sessions" value={instance.activeSessions} hint="current gauge" />
      <Metric label="Waiting" value={instance.waitingSessions} hint="current gauge" />
      <Metric label="Oldest xact" value={ms(instance.oldestTransactionMillis)} hint="current gauge" />
      <Metric label="Commits/s" value={monitoring.rates.commitsPerSecond.toFixed(1)} hint={`${monitoring.rates.windowSeconds.toFixed(1)} s rate`} />
      <Metric label="WAL/s" value={compact.format(monitoring.rates.walBytesPerSecond)} hint="derived bytes/s" />
      <Metric label="Database size" value={compact.format(instance.databaseSizeBytes)} hint="measured bytes" />
    </section>
    <TimeControls paused={lab.livePaused} setPaused={lab.setLivePaused} range={lab.timeRange} setRange={lab.setTimeRange} bounds={bounds} selectedTimestamp={lab.selectedTimestamp} clearSelection={() => lab.setSelectedTimestamp(undefined)} />
    <section className="evidence-grid two">
      <EvidencePanel eyebrow="Live throughput" title="Transactions and row flow" description="Derived interval rates from consecutive PostgreSQL counter snapshots."><TimeSeriesChart data={databaseSeries} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} series={[{ key: 'commitsPerSecond', label: 'Commits/s', color: palette.mint, kind: 'area' }, { key: 'rollbacksPerSecond', label: 'Rollbacks/s', color: palette.red }, { key: 'rowsPerSecond', label: 'Rows/s', color: palette.cyan, axis: 'right' }]} /></EvidencePanel>
      <EvidencePanel eyebrow="Resource pressure" title="Sessions, waits, and WAL" description="Current gauges and derived byte rates use separate axes."><TimeSeriesChart data={databaseSeries} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} series={[{ key: 'active', label: 'Active', color: palette.cyan }, { key: 'waiting', label: 'Waiting', color: palette.red, kind: 'bar' }, { key: 'walBytesPerSecond', label: 'WAL B/s', color: palette.violet, axis: 'right' }]} /></EvidencePanel>
    </section>
    <section className="split-grid">
      <article className="panel compact-panel">
        <header className="panel-title"><div><p className="kicker">Active experiment</p><h2>{active ? active.preset || 'Custom workload' : 'No workload running'}</h2></div>{active && <span className={`pill ${active.status}`}>{active.status}</span>}</header>
        {active ? <>
          <div className="metric-grid four"><Metric label="Attempted" value={compact.format(active.attempted)} /><Metric label="Succeeded" value={compact.format(active.succeeded)} /><Metric label="p95" value={ms(active.latency.p95Ms)} /><Metric label="Workers" value={active.activeWorkers} /></div>
          <TimeSeriesChart data={runSeries} phases={phaseBands(samples)} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} height={190} series={[{ key: 'throughput', label: 'Succeeded/s', color: palette.mint, kind: 'area' }, { key: 'p95', label: 'p95 ms', color: palette.amber, axis: 'right' }]} />
        </> : <Empty>Start a preset or custom workload to capture baseline, active-load, and recovery evidence.</Empty>}
      </article>
      <article className="panel compact-panel">
        <header className="panel-title"><div><p className="kicker">Managed concurrency</p><h2>{actors.length} actors · {monitoring.locks.edges.length} wait edges</h2></div></header>
        <WaitGraph snapshot={monitoring.locks} />
        <div className="session-strip compact-sessions">
          {actors.map((item) => <div key={item.id}><span className={`state-dot ${item.state}`} /><strong>{item.displayName}</strong><code>PID {item.backendPid}</code><small>{item.state.replaceAll('_', ' ')}</small></div>)}
          {!actors.length && <Empty>Open two actors in Transaction &amp; Lock Lab to create a real blocker chain.</Empty>}
        </div>
      </article>
    </section>
    <section className="metric-grid four">
      <Metric label="Cumulative commits" value={compact.format(monitoring.counters.commits)} hint="since stats reset" />
      <Metric label="Cumulative rollbacks" value={compact.format(monitoring.counters.rollbacks)} hint="since stats reset" />
      <Metric label="Deadlocks" value={monitoring.counters.deadlocks} hint="since stats reset" />
      <Metric label="Temporary bytes" value={compact.format(monitoring.counters.tempBytes)} hint="since stats reset" />
    </section>
  </div>
}
