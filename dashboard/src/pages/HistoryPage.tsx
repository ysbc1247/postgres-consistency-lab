import { useState } from 'react'
import { api } from '../api/client'
import { Empty, compact } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import type { Artifact } from '../domain'

export function HistoryPage() {
  const { activeSandboxId, experiments, reportError, refreshLive } = useLab()
  const [selected, setSelected] = useState('')
  const [artifacts, setArtifacts] = useState<Artifact[]>([])
  if (!activeSandboxId) return <Empty>Select a sandbox to inspect experiment history.</Empty>
  async function inspect(id: string) { setSelected(id); try { setArtifacts(await api.artifacts(id)) } catch (reason) { reportError(reason) } }
  async function cancel(id: string) { try { await api.cancelExperiment(id); await refreshLive() } catch (reason) { reportError(reason) } }
  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Durable control plane</p><h1>Experiment History</h1><p>Configurations, state transitions, SQLSTATE summaries, invariant results, database deltas, plans, and bounded reports survive UI refreshes.</p></div></section>
    <section className="split-grid history-layout"><section className="panel table-panel"><div className="table-scroll"><table><thead><tr><th>Experiment</th><th>Type</th><th>Status</th><th>Started</th><th>Error</th><th /></tr></thead><tbody>{experiments.map((item) => { const cancellable = ['created', 'running', 'cancelling'].includes(item.status) && ['workload', 'query'].includes(item.type); return <tr key={item.id} className={selected === item.id ? 'selected-row' : ''}><td><strong>{item.name}</strong><code className="block">{item.id}</code></td><td>{item.type}</td><td><span className={`pill ${item.status}`}>{item.status}</span></td><td>{new Date(item.startedAt ?? item.createdAt).toLocaleString()}</td><td>{item.safeErrorCode ?? '—'}</td><td><div className="inline-actions"><button className="secondary small" onClick={() => inspect(item.id)}>Evidence</button>{cancellable && <button className="danger small" onClick={() => cancel(item.id)}>Cancel</button>}</div></td></tr> })}</tbody></table></div></section><section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Artifacts</p><h2>{artifacts.length} bounded records</h2></div></header>{!selected ? <Empty>Select an experiment.</Empty> : artifacts.length === 0 ? <Empty>No artifacts saved for this experiment.</Empty> : <div className="stack-list">{artifacts.map((item) => <article className="artifact-card" key={item.id}><div><span className="pill">{item.type}</span><strong>{item.label}</strong><small>{compact.format(item.contentBytes)} bytes · {new Date(item.createdAt).toLocaleString()}</small></div><details><summary>Inspect JSON evidence</summary><pre className="plan-json">{JSON.stringify(item.content, null, 2)}</pre></details></article>)}</div>}</section></section>
  </div>
}
