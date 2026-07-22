import { Empty, Metric, compact, ms } from '../components/Metric'
import { Sparkline } from '../components/Sparkline'
import { useLab } from '../hooks/useLab'

export function OverviewPage() {
  const { monitoring, workloads, actors, activeSandboxId } = useLab()
  if (!activeSandboxId) return <Empty>Create or select a sandbox to begin an experiment.</Empty>
  if (!monitoring) return <div className="skeleton page-skeleton" />
  const active = workloads.find((run) => ['warming_up', 'measuring', 'cooling_down', 'cancelling'].includes(run.status))
  const instance = monitoring.instance
  const samples = active?.samples ?? []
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
    <section className="split-grid">
      <article className="panel compact-panel">
        <header className="panel-title"><div><p className="kicker">Active experiment</p><h2>{active ? active.preset || 'Custom workload' : 'No workload running'}</h2></div>{active && <span className={`pill ${active.status}`}>{active.status}</span>}</header>
        {active ? <>
          <div className="metric-grid four"><Metric label="Attempted" value={compact.format(active.attempted)} /><Metric label="Succeeded" value={compact.format(active.succeeded)} /><Metric label="p95" value={ms(active.latency.p95Ms)} /><Metric label="Workers" value={active.activeWorkers} /></div>
          <Sparkline values={samples.map((sample) => sample.latency.p95Ms)} label="Workload p95 latency over retained samples" />
          <div className="timeline-legend"><span className="baseline">Baseline</span><span className="during">Active</span><span className="recovery">Recovery</span></div>
        </> : <Empty>Start a preset or custom workload to capture baseline, active-load, and recovery evidence.</Empty>}
      </article>
      <article className="panel compact-panel">
        <header className="panel-title"><div><p className="kicker">Managed concurrency</p><h2>{actors.length} actors · {monitoring.locks.edges.length} wait edges</h2></div></header>
        <div className="session-strip">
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
