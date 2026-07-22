import { useState } from 'react'
import { Empty, ms } from '../components/Metric'
import { useLab } from '../hooks/useLab'

export function FunctionPage() {
  const { activeSandboxId, monitoring } = useLab()
  const [selected, setSelected] = useState('')
  if (!activeSandboxId) return <Empty>Select a sandbox to inspect its functions and triggers.</Empty>
  const functions = monitoring?.functions ?? []
  const triggers = monitoring?.triggers ?? []
  const detail = functions.find((item) => `${item.name}(${item.arguments})` === selected) ?? functions[0]
  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Tracked routines</p><h1>Function Lab</h1><p>Source and classifications come from PostgreSQL catalogs; calls and timing come from <code>track_functions=all</code>.</p></div></section>
    <section className="split-grid function-layout"><section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Sandbox routines</p><h2>{functions.length} functions</h2></div></header><div className="stack-list">{!functions.length && <Empty>No sandbox functions.</Empty>}{functions.map((item) => { const id = `${item.name}(${item.arguments})`; return <button className={`function-row ${id === `${detail?.name}(${detail?.arguments})` ? 'selected' : ''}`} key={id} onClick={() => setSelected(id)}><strong>{item.name}</strong><span>{item.language} · {item.volatility} · {item.parallelSafety}</span><code>{item.calls} calls · {ms(item.totalTimeMs)}</code></button> })}</div></section><section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Catalog detail</p><h2>{detail?.name ?? 'No selection'}</h2></div></header>{detail ? <><dl className="detail-grid"><div><dt>Arguments</dt><dd>{detail.arguments || 'none'}</dd></div><div><dt>Returns</dt><dd>{detail.result}</dd></div><div><dt>Owner</dt><dd>{detail.owner}</dd></div><div><dt>Security</dt><dd>{detail.securityDefiner ? 'definer' : 'invoker'}</dd></div><div><dt>Total time</dt><dd>{ms(detail.totalTimeMs)}</dd></div><div><dt>Self time</dt><dd>{ms(detail.selfTimeMs)}</dd></div></dl><pre className="plan-json">{detail.source}</pre><p className="muted">Execute reviewed function calls through Query Lab to retain the same sandbox role, timeout, result, audit, and artifact boundaries.</p></> : <Empty>Select a function.</Empty>}</section></section>
    <section className="panel table-panel"><header className="panel-title"><div><p className="kicker">Trigger wiring</p><h2>{triggers.length} sandbox triggers</h2></div></header>{triggers.length === 0 ? <Empty>No non-internal triggers in this sandbox.</Empty> : <div className="table-scroll"><table><thead><tr><th>Trigger</th><th>Table</th><th>State</th><th>Function</th><th>Definition</th></tr></thead><tbody>{triggers.map((trigger) => <tr key={`${trigger.table}.${trigger.name}`}><td><code>{trigger.name}</code></td><td>{trigger.table}</td><td>{trigger.enabled}</td><td><code>{trigger.function}</code></td><td className="query-cell">{trigger.definition}</td></tr>)}</tbody></table></div>}</section>
  </div>
}
