import { FormEvent, useCallback, useEffect, useMemo, useState } from 'react'
import { api } from './api'
import type { Profile, Sandbox, SandboxKind, SchemaSummary } from './types'

const number = new Intl.NumberFormat('en-US')
const bytes = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

function App() {
  const [profiles, setProfiles] = useState<Profile[]>([])
  const [sandboxes, setSandboxes] = useState<Sandbox[]>([])
  const [summaries, setSummaries] = useState<Record<string, SchemaSummary>>({})
  const [displayName, setDisplayName] = useState('My experiment')
  const [kind, setKind] = useState<SandboxKind>('basic')
  const [profile, setProfile] = useState('smoke')
  const [seed, setSeed] = useState(42)
  const [confirmLocal, setConfirmLocal] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    const [nextProfiles, nextSandboxes] = await Promise.all([api.profiles(), api.sandboxes()])
    setProfiles(nextProfiles)
    setSandboxes(nextSandboxes)
  }, [])

  useEffect(() => {
    refresh().catch((reason: unknown) => setError(asMessage(reason)))
  }, [refresh])

  const selectedProfile = useMemo(
    () => profiles.find((item) => item.name === profile),
    [profile, profiles],
  )

  async function create(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.createSandbox({ displayName, kind, profile, seed, confirmLocal })
      setDisplayName('My experiment')
      setConfirmLocal(false)
      await refresh()
    } catch (reason) {
      setError(asMessage(reason))
    } finally {
      setBusy(false)
    }
  }

  async function inspect(id: string) {
    setError('')
    try {
      const summary = await api.inspectSandbox(id)
      setSummaries((current) => ({ ...current, [id]: summary }))
    } catch (reason) {
      setError(asMessage(reason))
    }
  }

  async function remove(id: string) {
    setError('')
    try {
      await api.deleteSandbox(id)
      setSummaries((current) => {
        const next = { ...current }
        delete next[id]
        return next
      })
      await refresh()
    } catch (reason) {
      setError(asMessage(reason))
    }
  }

  return (
    <main className="shell">
      <header className="hero">
        <div>
          <p className="eyebrow">LOCAL CONTROL PLANE</p>
          <h1>Postgres Consistency Lab</h1>
          <p className="lede">
            Build isolated, production-shaped PostgreSQL sandboxes. The same profiles and sandbox
            service are available to this dashboard and the MCP server.
          </p>
        </div>
        <div className="status"><span /> Local only · 127.0.0.1</div>
      </header>

      {error && <div className="error" role="alert">{error}</div>}

      <section className="grid">
        <form className="panel create-panel" onSubmit={create}>
          <div className="panel-heading">
            <div>
              <p className="section-label">Sandbox builder</p>
              <h2>Create an isolated schema</h2>
            </div>
            <span className="step">01</span>
          </div>

          <label>
            Name
            <input value={displayName} maxLength={80} onChange={(event) => setDisplayName(event.target.value)} />
          </label>

          <div className="choice-grid">
            <button type="button" className={kind === 'basic' ? 'choice active' : 'choice'} onClick={() => setKind('basic')}>
              <strong>Basic complex</strong>
              <span>11 related tables, heavy indexes, functions, queues, outbox, and request history.</span>
            </button>
            <button type="button" className={kind === 'custom' ? 'choice active' : 'choice'} onClick={() => setKind('custom')}>
              <strong>Custom empty</strong>
              <span>A clean coexisting schema for future table, index, function, and SQL tools.</span>
            </button>
          </div>

          <label>
            Scale profile
            <select value={profile} onChange={(event) => { setProfile(event.target.value); setConfirmLocal(false) }}>
              {profiles.map((item) => <option key={item.name} value={item.name}>{item.name}</option>)}
            </select>
          </label>

          {selectedProfile && (
            <div className="profile-card">
              <p>{selectedProfile.description}</p>
              <dl>
                <div><dt>Users</dt><dd>{number.format(selectedProfile.users)}</dd></div>
                <div><dt>Orders</dt><dd>{number.format(selectedProfile.orders)}</dd></div>
                <div><dt>History</dt><dd>{number.format(selectedProfile.historyRows)}</dd></div>
                <div><dt>Workers</dt><dd>{selectedProfile.maxWorkers}</dd></div>
              </dl>
            </div>
          )}

          <label>
            Deterministic seed
            <input type="number" value={seed} onChange={(event) => setSeed(Number(event.target.value))} />
          </label>

          {kind === 'basic' && profile === 'local' && (
            <label className="confirmation">
              <input type="checkbox" checked={confirmLocal} onChange={(event) => setConfirmLocal(event.target.checked)} />
              <span>I understand this profile creates more than 10 million rows and may take several minutes.</span>
            </label>
          )}

          <button className="primary" disabled={busy || !displayName.trim() || (kind === 'basic' && profile === 'local' && !confirmLocal)}>
            {busy ? 'Creating sandbox…' : 'Create sandbox'}
          </button>
        </form>

        <section className="panel inventory-panel">
          <div className="panel-heading">
            <div>
              <p className="section-label">Live inventory</p>
              <h2>{sandboxes.length} sandbox{sandboxes.length === 1 ? '' : 'es'}</h2>
            </div>
            <button className="secondary" onClick={() => refresh().catch((reason: unknown) => setError(asMessage(reason)))}>Refresh</button>
          </div>

          <div className="sandbox-list">
            {sandboxes.length === 0 && <div className="empty">No sandboxes yet. Build a basic or custom schema to begin.</div>}
            {sandboxes.map((item) => {
              const summary = summaries[item.id]
              return (
                <article className="sandbox-card" key={item.id}>
                  <div className="sandbox-title">
                    <div>
                      <div className="badges"><span>{item.kind}</span><span>{item.profile}</span><span>{item.status}</span></div>
                      <h3>{item.displayName}</h3>
                      <code>{item.schemaName}</code>
                    </div>
                    <div className="row-count">{number.format(item.expectedRows)}<small>planned rows</small></div>
                  </div>

                  {summary && (
                    <dl className="summary-grid">
                      <div><dt>Tables</dt><dd>{summary.tables}</dd></div>
                      <div><dt>Indexes</dt><dd>{summary.indexes}</dd></div>
                      <div><dt>Functions</dt><dd>{summary.functions}</dd></div>
                      <div><dt>Estimated rows</dt><dd>{number.format(summary.estimatedRows)}</dd></div>
                      <div><dt>Relation bytes</dt><dd>{bytes.format(summary.totalBytes)}</dd></div>
                    </dl>
                  )}

                  <div className="actions">
                    <button className="secondary" onClick={() => inspect(item.id)}>Inspect schema</button>
                    <button className="danger" onClick={() => remove(item.id)}>Delete</button>
                  </div>
                </article>
              )
            })}
          </div>
        </section>
      </section>
    </main>
  )
}

function asMessage(reason: unknown): string {
  return reason instanceof Error ? reason.message : 'Unexpected dashboard error.'
}

export default App
