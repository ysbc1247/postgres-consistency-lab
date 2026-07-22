import { useState } from 'react'
import { api } from '../api/client'
import { Empty } from '../components/Metric'
import { useLab } from '../hooks/useLab'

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
    {report !== undefined && <section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Comparison artifact</p><h2>Latest inspected report</h2></div><button className="secondary" onClick={() => setReport(undefined)}>Close</button></header><pre className="plan-json">{JSON.stringify(report, null, 2)}</pre></section>}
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
