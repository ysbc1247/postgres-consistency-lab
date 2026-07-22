import { useState } from 'react'
import { api } from './api/client'
import { useLab } from './hooks/useLab'
import type { PageID } from './domain'
import { OverviewPage } from './pages/OverviewPage'
import { SandboxesPage } from './pages/SandboxesPage'
import { ScenariosPage } from './pages/ScenariosPage'
import { LockLabPage } from './pages/LockLabPage'
import { WorkloadPage } from './pages/WorkloadPage'
import { QueryPage } from './pages/QueryPage'
import { IndexPage } from './pages/IndexPage'
import { FunctionPage } from './pages/FunctionPage'
import { MonitoringPage } from './pages/MonitoringPage'
import { HistoryPage } from './pages/HistoryPage'

const navigation: { id: PageID; label: string; glyph: string }[] = [
  { id: 'overview', label: 'Overview', glyph: 'OV' }, { id: 'sandboxes', label: 'Sandboxes', glyph: 'SB' },
  { id: 'scenarios', label: 'Scenarios', glyph: 'SC' }, { id: 'locks', label: 'Transaction & Lock Lab', glyph: 'TX' },
  { id: 'workloads', label: 'Workload Studio', glyph: 'WL' }, { id: 'query', label: 'Query Lab', glyph: 'QL' },
  { id: 'indexes', label: 'Index Studio', glyph: 'IX' }, { id: 'functions', label: 'Function Lab', glyph: 'FN' },
  { id: 'monitoring', label: 'Database Monitoring', glyph: 'DB' }, { id: 'history', label: 'Experiment History', glyph: 'HI' },
]

export default function App() {
  const lab = useLab()
  const [page, setPage] = useState<PageID>(() => (localStorage.getItem('pcl.page') as PageID) || 'overview')
  const [stopping, setStopping] = useState(false)
  const activeSandbox = lab.sandboxes.find((item) => item.id === lab.activeSandboxId)
  const activeRun = lab.workloads.find((run) => ['warming_up', 'measuring', 'cooling_down', 'cancelling'].includes(run.status))
  const navigate = (next: PageID) => { setPage(next); localStorage.setItem('pcl.page', next) }
  async function emergencyStop() {
    if (!window.confirm('Cancel all managed workloads and actor operations, then roll back every managed actor? Unregistered PostgreSQL sessions will not be touched.')) return
    setStopping(true)
    try { await api.emergencyStop(); await lab.refreshLive() } catch (reason) { lab.reportError(reason) } finally { setStopping(false) }
  }
  return <div className="app-shell">
    <aside className="sidebar">
      <div className="brand"><span className="brand-mark">PG</span><div><strong>Consistency Lab</strong><small>failure engineering</small></div></div>
      <nav aria-label="Primary lab navigation">{navigation.map((item) => <button key={item.id} className={page === item.id ? 'active' : ''} onClick={() => navigate(item.id)}><span>{item.glyph}</span>{item.label}</button>)}</nav>
      <div className="sidebar-foot"><span className={`connection-dot ${lab.sseState}`} /> SSE {lab.sseState}<small>Last sequence {lab.lastEvent?.id ?? 0}</small></div>
    </aside>
    <div className="workspace">
      <header className="topbar">
        <label className="sandbox-selector"><span>Active sandbox</span><select value={lab.activeSandboxId} onChange={(event) => lab.setActiveSandboxId(event.target.value)}><option value="">No sandbox selected</option>{lab.sandboxes.map((item) => <option key={item.id} value={item.id}>{item.displayName} · {item.profile}</option>)}</select></label>
        <div className="top-status"><span className={`status-chip ${lab.health?.database?.ready ? 'ready' : 'failed'}`}>API / DB {lab.health?.database?.ready ? 'ready' : 'unavailable'}</span><span className="status-chip">{activeRun ? `${activeRun.phase} · ${activeRun.activeWorkers} workers` : 'No active workload'}</span><span className="status-chip">Budget {activeRun?.safetyLimit ?? 'within limits'}</span><button className="emergency" disabled={stopping} onClick={emergencyStop}>{stopping ? 'Stopping…' : 'Emergency stop'}</button></div>
      </header>
      {lab.error && <div className="error-banner" role="alert"><span>{lab.error}</span><button onClick={lab.clearError}>Dismiss</button></div>}
      <main className="content" data-page={page}>
        {page === 'overview' && <OverviewPage />}
        {page === 'sandboxes' && <SandboxesPage />}
        {page === 'scenarios' && <ScenariosPage navigate={(next) => navigate(next)} />}
        {page === 'locks' && <LockLabPage />}
        {page === 'workloads' && <WorkloadPage />}
        {page === 'query' && <QueryPage />}
        {page === 'indexes' && <IndexPage />}
        {page === 'functions' && <FunctionPage />}
        {page === 'monitoring' && <MonitoringPage />}
        {page === 'history' && <HistoryPage />}
      </main>
      <footer className="context-bar"><span>{activeSandbox ? <><strong>{activeSandbox.schemaName}</strong> · {activeSandbox.kind}/{activeSandbox.profile}</> : 'Create or select a sandbox'}</span><span>PostgreSQL {lab.monitoring?.instance.postgresqlVersion ?? '—'} · loopback only</span></footer>
    </div>
  </div>
}
