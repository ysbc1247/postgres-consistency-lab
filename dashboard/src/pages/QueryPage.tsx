import { FormEvent, useEffect, useState } from 'react'
import { api } from '../api/client'
import { Empty, Metric, compact } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import type { QueryRequest, QueryResult } from '../domain'
import { PlanDiff, PlanFlame, PlanTree } from '../visualization/EvidenceViews'
import { parsePlan, type PlanNode } from '../visualization/model'

export function QueryPage() {
  const { activeSandboxId, refreshLive, reportError } = useLab()
  const [input, setInput] = useState<QueryRequest>({ sandboxId: activeSandboxId, mode: 'read', sql: 'select order_id, status, total_amount, created_at\nfrom orders\nwhere tenant_id = 1\norder by created_at desc\nlimit 20', explain: true, analyze: false, rowLimit: 200, byteLimit: 262144, statementTimeoutMs: 10000, lockTimeoutMs: 2000 })
  const [result, setResult] = useState<QueryResult>()
  const [busy, setBusy] = useState(false)
  const [plans, setPlans] = useState<QueryResult[]>([])
  const [planView, setPlanView] = useState<'tree' | 'flame' | 'diff' | 'json'>('tree')
  const [selectedNode, setSelectedNode] = useState<PlanNode>()
  useEffect(() => setInput((current) => ({ ...current, sandboxId: activeSandboxId })), [activeSandboxId])
  if (!activeSandboxId) return <Empty>Select a sandbox before executing a bounded statement.</Empty>
  const update = <K extends keyof QueryRequest>(key: K, value: QueryRequest[K]) => setInput((current) => ({ ...current, [key]: value }))

  async function run(event: FormEvent) {
    event.preventDefault(); setBusy(true); setResult(undefined)
    try {
      const started = await api.startQuery({ ...input, sandboxId: activeSandboxId })
      setResult(started)
      let current = started
      while (!current.finishedAt) { await new Promise((resolve) => window.setTimeout(resolve, 120)); current = await api.query(started.id); setResult(current) }
      if (current.plan) setPlans((items) => [...items.slice(-3), current])
      await refreshLive()
    } catch (reason) { reportError(reason) } finally { setBusy(false) }
  }

  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Role-isolated SQL</p><h1>Query Lab</h1><p>PostgreSQL parses exactly one extended-protocol statement under this sandbox’s non-login role. Transaction mode, timeouts, rows, and bytes are bounded.</p></div>{result && !result.finishedAt && <button className="danger" onClick={() => api.cancelQuery(result.id).catch(reportError)}>Cancel query</button>}</section>
    <section className="split-grid query-layout">
      <form className="panel form-panel" onSubmit={run}>
        <div className="form-row three"><label>Mode<select value={input.mode} onChange={(event) => update('mode', event.target.value as QueryRequest['mode'])}><option>read</option><option>write</option><option>ddl</option><option>maintenance</option></select></label><label>Statement ms<input type="number" value={input.statementTimeoutMs} onChange={(event) => update('statementTimeoutMs', Number(event.target.value))} /></label><label>Lock ms<input type="number" value={input.lockTimeoutMs} onChange={(event) => update('lockTimeoutMs', Number(event.target.value))} /></label></div>
        <label>One PostgreSQL statement<textarea className="code-input" value={input.sql} onChange={(event) => update('sql', event.target.value)} spellCheck={false} /></label>
        <div className="form-row"><label>Row limit<input type="number" min="1" max="1000" value={input.rowLimit} onChange={(event) => update('rowLimit', Number(event.target.value))} /></label><label>Byte limit<input type="number" min="1024" max="1048576" value={input.byteLimit} onChange={(event) => update('byteLimit', Number(event.target.value))} /></label></div>
        <div className="form-row"><label className="check"><input type="checkbox" checked={input.explain} onChange={(event) => { update('explain', event.target.checked); if (!event.target.checked) update('analyze', false) }} /> EXPLAIN JSON + SETTINGS</label><label className="check"><input type="checkbox" disabled={!input.explain} checked={input.analyze} onChange={(event) => update('analyze', event.target.checked)} /> Execute with ANALYZE, BUFFERS, WAL, timing</label></div>
        <button className="primary" disabled={busy || !input.sql.trim()}>{busy ? 'Running…' : input.explain ? 'Capture query plan' : 'Execute bounded statement'}</button>
      </form>
      <section className="panel compact-panel query-result"><header className="panel-title"><div><p className="kicker">Saved evidence</p><h2>{result ? result.status : 'Awaiting query'}</h2></div>{result && <span className={`pill ${result.status}`}>{result.executedPlan ? 'executed plan' : result.estimatedPlan ? 'estimated plan' : result.mode}</span>}</header>
        {!result ? <Empty>Results and plans are bounded and preserved as experiment artifacts.</Empty> : <>
          <div className="metric-grid four"><Metric label="Rows affected" value={result.rowsAffected ?? 0} /><Metric label="Result bytes" value={compact.format(result.resultBytes ?? 0)} /><Metric label="WAL delta" value={compact.format(result.databaseDelta?.walBytes ?? 0)} /><Metric label="SQLSTATE" value={result.sqlstate ?? '—'} /></div>
          {result.safeError && <div className="error inline-error">{result.safeError}</div>}
          {result.plan && <PlanEvidence result={result} plans={plans} view={planView} setView={setPlanView} selectedNode={selectedNode} setSelectedNode={setSelectedNode} />}
          {result.rows?.length > 0 && <div className="table-scroll"><table><thead><tr>{result.columns.map((column) => <th key={column}>{column}</th>)}</tr></thead><tbody>{result.rows.map((row, rowIndex) => <tr key={rowIndex}>{row.map((value, index) => <td key={index}>{String(value)}</td>)}</tr>)}</tbody></table></div>}
          <footer className="artifact-footer"><code>{result.sqlDigest?.slice(0, 20)}…</code><span>{result.sqlPreview}</span></footer>
        </>}
      </section>
    </section>
  </div>
}

function PlanEvidence({ result, plans, view, setView, selectedNode, setSelectedNode }: { result: QueryResult; plans: QueryResult[]; view: 'tree' | 'flame' | 'diff' | 'json'; setView: (view: 'tree' | 'flame' | 'diff' | 'json') => void; selectedNode?: PlanNode; setSelectedNode: (node?: PlanNode) => void }) {
  const root = parsePlan(result.plan)
  const previous = plans.length > 1 ? parsePlan(plans[plans.length - 2].plan) : undefined
  return <div className="plan-workbench"><div className="segmented plan-tabs" role="tablist">{(['tree', 'flame', 'diff', 'json'] as const).map((item) => <button type="button" role="tab" aria-selected={view === item} className={view === item ? 'active' : ''} key={item} onClick={() => setView(item)}>{item}</button>)}</div>
    {view === 'tree' && <PlanTree root={root} selectedID={selectedNode?.id} onSelect={setSelectedNode} />}
    {view === 'flame' && <PlanFlame root={root} onSelect={setSelectedNode} />}
    {view === 'diff' && <PlanDiff before={previous} after={root} />}
    {view === 'json' && <pre className="plan-json">{JSON.stringify(result.plan, null, 2)}</pre>}
    {selectedNode && view !== 'json' && <div className="plan-node-inspector"><header><strong>{selectedNode.name}</strong><button className="secondary small" type="button" onClick={() => setSelectedNode(undefined)}>Close</button></header><dl className="evidence-dl"><div><dt>Relation</dt><dd>{selectedNode.relation ?? '—'}</dd></div><div><dt>Index</dt><dd>{selectedNode.index ?? '—'}</dd></div><div><dt>Cost</dt><dd>{selectedNode.cost ?? 'unavailable'}</dd></div><div><dt>Actual time</dt><dd>{selectedNode.actualMs ?? 'unavailable'}</dd></div><div><dt>Rows / loops</dt><dd>{selectedNode.rows ?? '—'} / {selectedNode.loops ?? '—'}</dd></div><div><dt>Shared/local blocks</dt><dd>{selectedNode.buffers ?? 'unavailable'}</dd></div></dl></div>}
  </div>
}
