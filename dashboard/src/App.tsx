import { lazy, Suspense, useEffect, useRef, useState } from 'react'
import { api } from './api/client'
import { useLab } from './hooks/useLab'
import type { PageID } from './domain'
import { ErrorBoundary } from './components/ErrorBoundary'
import { initialPage, navigation, navigationGroups, pageFromHash, pageHref } from './navigation'

const OverviewPage = lazy(() => import('./pages/OverviewPage').then((module) => ({ default: module.OverviewPage })))
const ExperimentWorkspacePage = lazy(() => import('./pages/ExperimentWorkspacePage').then((module) => ({ default: module.ExperimentWorkspacePage })))
const SandboxesPage = lazy(() => import('./pages/SandboxesPage').then((module) => ({ default: module.SandboxesPage })))
const ScenariosPage = lazy(() => import('./pages/ScenariosPage').then((module) => ({ default: module.ScenariosPage })))
const LockLabPage = lazy(() => import('./pages/LockLabPage').then((module) => ({ default: module.LockLabPage })))
const WorkloadPage = lazy(() => import('./pages/WorkloadPage').then((module) => ({ default: module.WorkloadPage })))
const QueryPage = lazy(() => import('./pages/QueryPage').then((module) => ({ default: module.QueryPage })))
const IndexPage = lazy(() => import('./pages/IndexPage').then((module) => ({ default: module.IndexPage })))
const FunctionPage = lazy(() => import('./pages/FunctionPage').then((module) => ({ default: module.FunctionPage })))
const MonitoringPage = lazy(() => import('./pages/MonitoringPage').then((module) => ({ default: module.MonitoringPage })))
const HistoryPage = lazy(() => import('./pages/HistoryPage').then((module) => ({ default: module.HistoryPage })))

export default function App() {
  const lab = useLab()
  const [page, setPage] = useState<PageID>(() => initialPage(window.location.hash, localStorage.getItem('pcl.page')))
  const [navigationOpen, setNavigationOpen] = useState(false)
  const [stopping, setStopping] = useState(false)
  const navigationRef = useRef<HTMLElement>(null)
  const menuTriggerRef = useRef<HTMLButtonElement>(null)
  const activeSandbox = lab.sandboxes.find((item) => item.id === lab.activeSandboxId)
  const activeRun = lab.workloads.find((run) => ['warming_up', 'measuring', 'cooling_down', 'cancelling'].includes(run.status))
  const activePage = navigation.find((item) => item.id === page)!
  useEffect(() => {
    const syncPage = () => {
      const next = pageFromHash(window.location.hash)
      if (next) {
        setPage(next)
        localStorage.setItem('pcl.page', next)
      }
    }
    window.addEventListener('hashchange', syncPage)
    window.addEventListener('popstate', syncPage)
    return () => {
      window.removeEventListener('hashchange', syncPage)
      window.removeEventListener('popstate', syncPage)
    }
  }, [])
  useEffect(() => {
    if (!navigationOpen) return
    const focusable = Array.from(navigationRef.current?.querySelectorAll<HTMLElement>('a[href], button:not([disabled])') ?? [])
    requestAnimationFrame(() => navigationRef.current?.querySelector<HTMLElement>('[aria-current="page"]')?.focus())
    const containFocus = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setNavigationOpen(false)
        requestAnimationFrame(() => menuTriggerRef.current?.focus())
        return
      }
      if (event.key !== 'Tab' || focusable.length === 0) return
      const first = focusable[0]
      const last = focusable[focusable.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }
    window.addEventListener('keydown', containFocus)
    return () => window.removeEventListener('keydown', containFocus)
  }, [navigationOpen])
  const navigate = (next: PageID) => {
    if (next !== page) window.history.pushState(null, '', pageHref(next))
    setPage(next)
    setNavigationOpen(false)
    localStorage.setItem('pcl.page', next)
    requestAnimationFrame(() => document.querySelector<HTMLElement>('#main-content')?.focus({ preventScroll: true }))
  }
  async function emergencyStop() {
    if (!window.confirm('Cancel all managed workloads and actor operations, then roll back every managed actor? Unregistered PostgreSQL sessions will not be touched.')) return
    setStopping(true)
    try { await api.emergencyStop(); await lab.refreshLive() } catch (reason) { lab.reportError(reason) } finally { setStopping(false) }
  }
  return <div className="app-shell">
    <a className="skip-link" href="#main-content">Skip to workspace</a>
    <button className={`navigation-backdrop ${navigationOpen ? 'visible' : ''}`} aria-label="Close navigation" tabIndex={navigationOpen ? 0 : -1} onClick={() => { setNavigationOpen(false); menuTriggerRef.current?.focus() }} />
    <aside className={`sidebar ${navigationOpen ? 'open' : ''}`} id="primary-navigation" ref={navigationRef}>
      <div className="brand"><span className="brand-mark">PG</span><div><strong>Consistency Lab</strong><small>failure engineering</small></div></div>
      <nav aria-label="Primary lab navigation">{navigationGroups.map((group) => <section className="nav-group" key={group.label} aria-labelledby={`nav-${group.label.toLowerCase()}`}>
        <h2 id={`nav-${group.label.toLowerCase()}`}>{group.label}</h2>
        {group.items.map((item) => <a key={item.id} href={pageHref(item.id)} className={page === item.id ? 'active' : ''} aria-current={page === item.id ? 'page' : undefined} onClick={(event) => { event.preventDefault(); navigate(item.id) }}><span>{item.glyph}</span><strong>{item.label}</strong></a>)}
      </section>)}</nav>
      <div className="sidebar-foot" aria-live="polite"><span className={`connection-dot ${lab.sseState}`} /><span>SSE {lab.sseState}</span><small>Last sequence {lab.lastEvent?.id ?? 0}</small></div>
    </aside>
    <div className="workspace">
      <header className="topbar">
        <div className="mobile-context">
          <button className="menu-trigger" ref={menuTriggerRef} aria-label="Open navigation" aria-controls="primary-navigation" aria-expanded={navigationOpen} onClick={() => setNavigationOpen(true)}><span /><span /><span /></button>
          <div><small>Workspace</small><strong>{activePage.shortLabel}</strong></div>
        </div>
        <label className="sandbox-selector"><span>Active sandbox</span><select value={lab.activeSandboxId} onChange={(event) => lab.setActiveSandboxId(event.target.value)}><option value="">No sandbox selected</option>{lab.sandboxes.map((item) => <option key={item.id} value={item.id}>{item.displayName} · {item.profile}</option>)}</select></label>
        <div className="top-status"><span className={`status-chip ${lab.health?.database?.ready ? 'ready' : 'failed'}`}>API / DB {lab.health?.database?.ready ? 'ready' : 'unavailable'}</span><span className="status-chip">{activeRun ? `${activeRun.phase} · ${activeRun.activeWorkers} workers` : 'No active workload'}</span><span className="status-chip">Budget {activeRun?.safetyLimit ?? 'within limits'}</span><button className="emergency" disabled={stopping} onClick={emergencyStop} title="Cancel lab-owned workloads and actor operations">{stopping ? 'Stopping…' : 'Emergency stop'}</button></div>
      </header>
      {lab.error && <div className="error-banner" role="alert"><span>{lab.error}</span><button onClick={lab.clearError}>Dismiss</button></div>}
      <main className="content" data-page={page} id="main-content" tabIndex={-1}>
        <ErrorBoundary resetKey={page}><Suspense fallback={<div className="skeleton page-skeleton" aria-label="Loading dashboard view" />}>
        {page === 'overview' && <OverviewPage />}
        {page === 'workspace' && <ExperimentWorkspacePage />}
        {page === 'sandboxes' && <SandboxesPage />}
        {page === 'scenarios' && <ScenariosPage navigate={(next) => navigate(next)} />}
        {page === 'locks' && <LockLabPage />}
        {page === 'workloads' && <WorkloadPage />}
        {page === 'query' && <QueryPage />}
        {page === 'indexes' && <IndexPage />}
        {page === 'functions' && <FunctionPage />}
        {page === 'monitoring' && <MonitoringPage />}
        {page === 'history' && <HistoryPage />}
        </Suspense></ErrorBoundary>
      </main>
      <footer className="context-bar"><span>{activeSandbox ? <><strong>{activeSandbox.schemaName}</strong> · {activeSandbox.kind}/{activeSandbox.profile}</> : 'Create or select a sandbox'}</span><span>PostgreSQL {lab.monitoring?.instance.postgresqlVersion ?? '—'} · loopback only</span></footer>
    </div>
  </div>
}
