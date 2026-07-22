import { useState } from 'react'
import { api } from '../api/client'
import { Empty } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import { palette } from '../visualization/model'

const families: Record<string, string> = { transaction: 'Transaction anomaly', lock: 'Locks and queues', index: 'Query and index', event: 'Event consistency' }

export function ScenariosPage({ navigate }: { navigate: (page: 'locks' | 'query') => void }) {
  const { scenarios, experiments, activeSandboxId, refreshLive, reportError } = useLab()
  const [busy, setBusy] = useState('')
  const [report, setReport] = useState<unknown>()
  if (!activeSandboxId) return <Empty>Select a sandbox before opening a scenario workflow.</Empty>

  async function run(id: string) {
    setBusy(id); setReport(undefined)
    try { await api.startScenario(activeSandboxId, id); await refreshLive() }
    catch (reason) { reportError(reason) } finally { setBusy('') }
  }
  async function inspect(experimentId: string) {
    try { const artifacts = await api.artifacts(experimentId); setReport(artifacts.find((item) => item.type === 'scenario_report')?.content) }
    catch (reason) { reportError(reason) }
  }

  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Executable failure catalog</p><h1>Scenarios</h1><p>Every entry runs deterministic broken and fixed strategies against the selected sandbox, preserves evidence, and removes its scenario objects.</p></div></section>
    {report !== undefined && <ScenarioReport value={report} close={() => setReport(undefined)} />}
    <section className="scenario-grid">{scenarios.map((item) => {
      const latest = experiments.find((experiment) => experiment.type === 'scenario' && experiment.definitionId === item.id)
      return <article className="panel scenario-card" key={item.id}>
        <div className="pill-row"><span className="pill">{families[item.family] ?? item.family}</span><span className={`pill ${latest?.status ?? item.status}`}>{latest?.status ?? item.status}</span></div>
        <h2>{item.title}</h2><code>{item.id}</code><p>{item.story}</p>
        <div className="notice"><strong>Invariant</strong><span>{item.invariant}</span></div>
        <div><span className="muted">Strategies</span><p>{item.strategies.join(' · ')}</p></div>
        <div><span className="muted">Evidence</span><p>{item.evidence.join(' · ')}</p></div>
        <div className="actions wrap"><button className="primary" disabled={busy !== '' || latest?.status === 'running'} onClick={() => run(item.id)}>{busy === item.id ? 'Starting…' : 'Run comparison'}</button>{latest && <button className="secondary" onClick={() => inspect(latest.id)}>View artifact</button>}{item.family === 'lock' && <button className="secondary" onClick={() => navigate('locks')}>Actor lab</button>}{item.family === 'index' && <button className="secondary" onClick={() => navigate('query')}>Query Lab</button>}</div>
      </article>
    })}</section>
  </div>
}

interface ReportShape { passed?: boolean; cleanup?: string; comparisons?: { strategy?: string; expectedInvariantHolds?: boolean; invariantHolds?: boolean; expectationMet?: boolean; summary?: string; durationMs?: number; retries?: number; sqlstates?: Record<string, number>; metrics?: Record<string, unknown>; evidence?: Record<string, unknown> }[] }

function ScenarioReport({ value, close }: { value: unknown; close: () => void }) {
  const report = value as ReportShape
  const comparisons = report.comparisons ?? []
  const maximum = Math.max(1, ...comparisons.map((item) => item.durationMs ?? 0))
  return <section className="panel compact-panel scenario-report"><header className="panel-title"><div><p className="kicker">Visual comparison artifact</p><h2>{report.passed ? 'Expected failure and fixes reproduced' : 'Comparison needs inspection'}</h2></div><button className="secondary" onClick={close}>Close</button></header><div className="comparison-board">{comparisons.map((item, index) => <article key={item.strategy ?? index} className={item.expectationMet ? 'met' : 'missed'}><header><span className="comparison-order">{index + 1}</span><div><strong>{item.strategy?.replaceAll('_', ' ')}</strong><small>{item.summary}</small></div><span className={`pill ${item.expectationMet ? 'completed' : 'failed'}`}>{item.expectationMet ? 'expectation met' : 'mismatch'}</span></header><div className="invariant-flow"><span className={item.expectedInvariantHolds ? 'holds' : 'breaks'}>expected {item.expectedInvariantHolds ? 'holds' : 'breaks'}</span><i>→</i><span className={item.invariantHolds ? 'holds' : 'breaks'}>observed {item.invariantHolds ? 'holds' : 'breaks'}</span></div><div className="duration-bar"><span style={{ width: `${(item.durationMs ?? 0) / maximum * 100}%`, background: item.invariantHolds ? palette.mint : palette.red }} /><code>{(item.durationMs ?? 0).toFixed(1)} ms · {item.retries ?? 0} retries</code></div><dl className="evidence-dl"><div><dt>SQLSTATE</dt><dd>{Object.entries(item.sqlstates ?? {}).map(([state, count]) => `${state}: ${count}`).join(', ') || 'none'}</dd></div><div><dt>Metrics</dt><dd>{compactObject(item.metrics)}</dd></div><div><dt>Evidence</dt><dd>{compactObject(item.evidence)}</dd></div></dl></article>)}</div><footer className="notice"><strong>Cleanup</strong><span>{report.cleanup ?? 'not reported'}</span></footer><details><summary>Raw comparison evidence</summary><pre className="plan-json">{JSON.stringify(value, null, 2)}</pre></details></section>
}

function compactObject(value?: Record<string, unknown>) {
  if (!value || Object.keys(value).length === 0) return 'none'
  return Object.entries(value).slice(0, 5).map(([key, item]) => `${key}: ${typeof item === 'object' ? JSON.stringify(item) : String(item)}`).join(' · ')
}
