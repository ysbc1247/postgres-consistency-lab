import { FormEvent, useState } from 'react'
import { api } from '../api/client'
import { Empty, compact } from '../components/Metric'
import { useLab } from '../hooks/useLab'

export function IndexPage() {
  const { activeSandboxId, monitoring, refreshLive, reportError } = useLab()
  const [table, setTable] = useState('orders')
  const [name, setName] = useState('orders_status_created_lab_idx')
  const [columns, setColumns] = useState('status,created_at')
  const [include, setInclude] = useState('tenant_id,total_amount')
  const [predicate, setPredicate] = useState('')
  const [concurrent, setConcurrent] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  if (!activeSandboxId) return <Empty>Select a sandbox before changing indexes.</Empty>
  async function create(event: FormEvent) {
    event.preventDefault(); setBusy(true)
    try { await api.createIndex({ sandboxId: activeSandboxId, table, name, method: 'btree', columns: split(columns), include: split(include), predicate, concurrent, confirm }); await refreshLive() }
    catch (reason) { reportError(reason) } finally { setBusy(false) }
  }
  async function drop(indexName: string) { if (!window.confirm(`Drop sandbox index ${indexName}?`)) return; try { await api.dropIndex(activeSandboxId, indexName); await refreshLive() } catch (reason) { reportError(reason) } }
  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Measured access paths</p><h1>Index Studio</h1><p>Create typed sandbox indexes, inspect definitions and cumulative usage, then use Query Lab artifacts for before-and-after plan comparison.</p></div></section>
    <section className="index-experiment-flow panel"><div><span>1</span><div><strong>Capture before plan</strong><small>Query Lab · estimated or executed</small></div></div><i>→</i><div className="active"><span>2</span><div><strong>Build reviewed index</strong><small>Bounded schema operation</small></div></div><i>→</i><div><span>3</span><div><strong>Capture after plan</strong><small>Tree and matched-node diff</small></div></div><i>→</i><div><span>4</span><div><strong>Observe under load</strong><small>Scans, latency, WAL, waits</small></div></div></section>
    <section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Relation ownership</p><h2>Heap → indexes → included columns</h2></div><span className="pill">cumulative scans</span></header><div className="index-map">{(monitoring?.tables ?? []).slice(0, 16).map((relation) => <article key={relation.name}><header><strong>{relation.name}</strong><code>{compact.format(relation.tableBytes)} heap</code></header><div className="relation-size-bar"><span style={{ width: `${Math.max(3, relation.totalBytes ? relation.tableBytes / relation.totalBytes * 100 : 0)}%` }} /><i style={{ width: `${relation.totalBytes ? relation.indexBytes / relation.totalBytes * 100 : 0}%` }} /></div>{(monitoring?.indexes ?? []).filter((index) => index.table === relation.name).map((index) => <div className="index-link" key={index.name}><span>{index.primary ? 'PK' : index.unique ? 'UQ' : 'IX'}</span><div><code>{index.name}</code><small>{index.keyColumns.join(', ')}{index.includedColumns.length ? ` · INCLUDE ${index.includedColumns.join(', ')}` : ''}</small></div><strong>{compact.format(index.scans)} scans</strong></div>)}</article>)}</div></section>
    <section className="split-grid index-layout">
      <form className="panel form-panel" onSubmit={create}><header className="panel-title"><div><p className="kicker">Build</p><h2>Validated index</h2></div></header><div className="form-row"><label>Table<input value={table} onChange={(event) => setTable(event.target.value)} /></label><label>Index name<input value={name} onChange={(event) => setName(event.target.value)} /></label></div><label>Key columns<input value={columns} onChange={(event) => setColumns(event.target.value)} /></label><label>Included columns<input value={include} onChange={(event) => setInclude(event.target.value)} /></label><label>Reviewed predicate<select value={predicate} onChange={(event) => setPredicate(event.target.value)}><option value="">None</option><option value="active">status = active</option><option value="ready">status = ready</option><option value="unpublished">published_at is null</option></select></label><label className="check"><input type="checkbox" checked={concurrent} onChange={(event) => { setConcurrent(event.target.checked); setConfirm(false) }} /> Build concurrently (requires confirmation)</label><label className="check warning"><input type="checkbox" checked={confirm} onChange={(event) => setConfirm(event.target.checked)} /> Confirm this schema operation and its configured timeout.</label><button className="primary" disabled={busy || !confirm}>{busy ? 'Building…' : 'Create index'}</button></form>
      <section className="panel table-panel"><header className="panel-title"><div><p className="kicker">PostgreSQL catalog</p><h2>{monitoring?.indexes.length ?? 0} indexes</h2></div></header><div className="table-scroll"><table><thead><tr><th>Index</th><th>Table</th><th>Size</th><th>Scans</th><th>Tuples read</th><th>Protection</th><th /></tr></thead><tbody>{(monitoring?.indexes ?? []).map((index) => <tr key={index.name}><td title={index.definition}><code>{index.name}</code></td><td>{index.table}</td><td>{compact.format(index.sizeBytes)}</td><td>{compact.format(index.scans)}</td><td>{compact.format(index.tuplesRead)}</td><td>{index.constraintOwned ? 'constraint' : 'sandbox'}</td><td><button className="danger small" disabled={index.constraintOwned} onClick={() => drop(index.name)}>Drop</button></td></tr>)}</tbody></table></div></section>
    </section>
  </div>
}

const split = (value: string) => value.split(',').map((item) => item.trim()).filter(Boolean)
