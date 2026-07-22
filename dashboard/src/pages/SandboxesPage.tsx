import { FormEvent, useMemo, useState } from 'react'
import { api } from '../api/client'
import { Empty, compact, format } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import type { SandboxKind, SchemaSummary } from '../domain'
import type { SandboxTopology } from '../domain'
import { EvidencePanel } from '../visualization/Primitives'
import { TopologyMap } from '../visualization/Graphs'

export function SandboxesPage() {
  const { profiles, sandboxes, activeSandboxId, setActiveSandboxId, refresh, reportError } = useLab()
  const [displayName, setDisplayName] = useState('My experiment')
  const [kind, setKind] = useState<SandboxKind>('basic')
  const [profile, setProfile] = useState('smoke')
  const [seed, setSeed] = useState(42)
  const [confirmLocal, setConfirmLocal] = useState(false)
  const [summaries, setSummaries] = useState<Record<string, SchemaSummary>>({})
  const [topologies, setTopologies] = useState<Record<string, SandboxTopology>>({})
  const [selectedTable, setSelectedTable] = useState('')
  const [busy, setBusy] = useState(false)
  const selectedProfile = useMemo(() => profiles.find((item) => item.name === profile), [profile, profiles])

  async function create(event: FormEvent) {
    event.preventDefault(); setBusy(true)
    try { const created = await api.createSandbox({ displayName, kind, profile, seed, confirmLocal }); setActiveSandboxId(created.id); await refresh() }
    catch (reason) { reportError(reason) } finally { setBusy(false) }
  }
  async function inspect(id: string) { try { const [summary, topology] = await Promise.all([api.inspectSandbox(id), api.topology(id)]); setSummaries((current) => ({ ...current, [id]: summary })); setTopologies((current) => ({ ...current, [id]: topology })); setSelectedTable(topology.tables[0]?.name ?? '') } catch (reason) { reportError(reason) } }
  async function remove(id: string) { if (!window.confirm('Delete this registered sandbox schema and every object inside it?')) return; try { await api.deleteSandbox(id); await refresh() } catch (reason) { reportError(reason) } }

  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Isolation boundary</p><h1>Sandboxes</h1><p>Generated schemas and non-login runtime roles contain every workload, query, index, and actor mutation.</p></div></section>
    <section className="split-grid wide-left">
      <form className="panel form-panel" onSubmit={create}>
        <header className="panel-title"><div><p className="kicker">Create</p><h2>New isolated dataset</h2></div></header>
        <label>Name<input value={displayName} maxLength={80} onChange={(event) => setDisplayName(event.target.value)} /></label>
        <div className="segmented"><button type="button" className={kind === 'basic' ? 'active' : ''} onClick={() => setKind('basic')}>Seeded commerce</button><button type="button" className={kind === 'custom' ? 'active' : ''} onClick={() => setKind('custom')}>Empty custom</button></div>
        <div className="form-row"><label>Profile<select value={profile} onChange={(event) => { setProfile(event.target.value); setConfirmLocal(false) }}>{profiles.map((item) => <option key={item.name}>{item.name}</option>)}</select></label><label>Seed<input type="number" value={seed} onChange={(event) => setSeed(Number(event.target.value))} /></label></div>
        {selectedProfile && <div className="notice"><strong>{selectedProfile.description}</strong><span>{format.format(selectedProfile.users)} users · {format.format(selectedProfile.orders)} orders · max {selectedProfile.maxWorkers} workers</span></div>}
        {kind === 'basic' && profile === 'local' && <label className="check"><input type="checkbox" checked={confirmLocal} onChange={(event) => setConfirmLocal(event.target.checked)} /> Confirm a seed above 10 million rows.</label>}
        <button className="primary" disabled={busy || !displayName.trim() || (kind === 'basic' && profile === 'local' && !confirmLocal)}>{busy ? 'Creating…' : 'Create sandbox'}</button>
      </form>
      <section className="panel compact-panel">
        <header className="panel-title"><div><p className="kicker">Registered inventory</p><h2>{sandboxes.length} sandboxes</h2></div></header>
        <div className="stack-list">{!sandboxes.length && <Empty>No sandboxes registered.</Empty>}{sandboxes.map((item) => {
          const summary = summaries[item.id]
          return <article key={item.id} className={`list-card ${activeSandboxId === item.id ? 'selected' : ''}`}>
            <div className="card-main"><div className="pill-row"><span className="pill">{item.kind}</span><span className="pill">{item.profile}</span><span className="pill ready">{item.status}</span></div><h3>{item.displayName}</h3><code>{item.schemaName}</code></div>
            <div className="card-number">{compact.format(item.expectedRows)}<small>planned rows</small></div>
            {summary && <div className="inline-stats"><span>{summary.tables} tables</span><span>{summary.indexes} indexes</span><span>{summary.functions} functions</span><span>{compact.format(summary.totalBytes)} bytes</span></div>}
            <div className="actions"><button className="secondary" onClick={() => setActiveSandboxId(item.id)}>Select</button><button className="secondary" onClick={() => inspect(item.id)}>Inspect</button><button className="danger" onClick={() => remove(item.id)}>Delete</button></div>
          </article>
        })}</div>
      </section>
    </section>
    {topologies[activeSandboxId] && <EvidencePanel eyebrow="Catalog topology" title={topologies[activeSandboxId].schemaName} description="Relations, foreign keys, heap/index/TOAST ownership, functions, and triggers come from bounded PostgreSQL catalog queries." badge={<span className="timestamp">Sampled {new Date(topologies[activeSandboxId].collectedAt).toLocaleTimeString()}</span>}>
      <TopologyMap topology={topologies[activeSandboxId]} selected={selectedTable} onSelect={setSelectedTable} />
      {selectedTable && <div className="topology-inspector"><div><p className="kicker">Selected relation</p><h3>{selectedTable}</h3><div className="pill-row">{topologies[activeSandboxId].columns.filter((column) => column.table === selectedTable).map((column) => <span className={`pill ${column.primaryKey ? 'ready' : ''}`} key={column.name}>{column.name} · {column.dataType}{column.primaryKey ? ' · PK' : ''}</span>)}</div></div><dl className="evidence-dl"><div><dt>Indexes</dt><dd>{topologies[activeSandboxId].indexes.filter((index) => index.table === selectedTable).map((index) => index.name).join(', ') || 'none'}</dd></div><div><dt>Triggers</dt><dd>{topologies[activeSandboxId].triggers.filter((trigger) => trigger.table === selectedTable).map((trigger) => trigger.name).join(', ') || 'none'}</dd></div><div><dt>Foreign keys</dt><dd>{topologies[activeSandboxId].foreignKeys.filter((foreignKey) => foreignKey.fromTable === selectedTable || foreignKey.toTable === selectedTable).length}</dd></div></dl></div>}
    </EvidencePanel>}
  </div>
}
