import { FormEvent, useState } from 'react'
import { api } from '../api/client'
import { Empty, ms } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import type { Actor, CompositionRequest, WaitEdge } from '../domain'

type CompositionTemplate = Omit<CompositionRequest, 'sandboxId'>

const pair = [
  { name: 'Actor A', role: 'request A', isolation: 'read committed' },
  { name: 'Actor B', role: 'request B', isolation: 'read committed' },
]
const rowOne = { type: 'inventory_update', tenantId: 1, productId: 1, warehouseId: 2, delta: 1, timeoutMs: 5000 }
const rowTwo = { type: 'inventory_update', tenantId: 1, productId: 6, warehouseId: 1, delta: 1, timeoutMs: 5000 }
const beginPair = [{ actor: 'Actor A', action: 'begin' }, { actor: 'Actor B', action: 'begin' }]

const composerTemplates: Record<string, CompositionTemplate> = {
  row_lock: {
    name: 'Row lock blocking', ttlSeconds: 20, actors: pair,
    steps: [...beginPair,
      { actor: 'Actor A', action: 'execute_operation', operation: rowOne },
      { actor: 'Actor A', action: 'wait_at_barrier', barrier: 'a-holds-row' }, { action: 'release_barrier', barrier: 'a-holds-row' },
      { actor: 'Actor B', action: 'execute_operation', operation: rowOne },
      { actor: 'Actor B', action: 'wait_at_barrier', barrier: 'b-is-blocked', expectBlocked: true }, { action: 'release_barrier', barrier: 'b-is-blocked' },
      { actor: 'Actor A', action: 'commit' }, { actor: 'Actor B', action: 'commit' }],
  },
  lock_timeout: {
    name: 'Bounded row lock timeout', ttlSeconds: 20, actors: pair,
    steps: [...beginPair,
      { actor: 'Actor A', action: 'execute_operation', operation: rowOne },
      { actor: 'Actor B', action: 'execute_operation', operation: { ...rowOne, timeoutMs: 300 } },
      { actor: 'Actor B', action: 'wait_at_barrier', barrier: 'b-waits-until-timeout', expectBlocked: true }, { action: 'release_barrier', barrier: 'b-waits-until-timeout' },
      { actor: 'Actor B', action: 'assert_sqlstate', expectedSqlstate: '57014' },
      { actor: 'Actor A', action: 'rollback' }, { actor: 'Actor B', action: 'rollback' }],
  },
  long_transaction: {
    name: 'Long-running transaction evidence', ttlSeconds: 20, actors: [pair[0]],
    steps: [{ actor: 'Actor A', action: 'begin' },
      { actor: 'Actor A', action: 'execute_operation', operation: { type: 'sandbox_sql', sql: 'select pg_sleep(0.25)', timeoutMs: 1000 } },
      { actor: 'Actor A', action: 'wait_at_barrier', barrier: 'transaction-aged' }, { action: 'release_barrier', barrier: 'transaction-aged' },
      { actor: 'Actor A', action: 'rollback' }],
  },
  idle_transaction: {
    name: 'Idle-in-transaction evidence', ttlSeconds: 20, actors: [pair[0]],
    steps: [{ actor: 'Actor A', action: 'begin' },
      { actor: 'Actor A', action: 'execute_operation', operation: { type: 'sandbox_sql', sql: 'select 1', timeoutMs: 1000 } },
      { actor: 'Actor A', action: 'wait_at_barrier', barrier: 'idle-in-transaction' }, { action: 'release_barrier', barrier: 'idle-in-transaction' },
      { actor: 'Actor A', action: 'rollback' }],
  },
  deadlock: {
    name: 'Opposite row ordering deadlock', ttlSeconds: 20, actors: pair,
    steps: [...beginPair,
      { actor: 'Actor A', action: 'execute_operation', operation: rowOne }, { actor: 'Actor B', action: 'execute_operation', operation: rowTwo },
      { actor: 'Actor A', action: 'execute_operation', operation: rowTwo },
      { actor: 'Actor A', action: 'wait_at_barrier', barrier: 'a-waits-on-b', expectBlocked: true }, { action: 'release_barrier', barrier: 'a-waits-on-b' },
      { actor: 'Actor B', action: 'execute_operation', operation: rowOne },
      { actor: 'Actor A', action: 'rollback' }, { actor: 'Actor B', action: 'rollback' }],
  },
  stable_order: {
    name: 'Stable row ordering fix', ttlSeconds: 20, actors: pair,
    steps: [...beginPair,
      { actor: 'Actor A', action: 'execute_operation', operation: rowOne }, { actor: 'Actor A', action: 'execute_operation', operation: rowTwo },
      { actor: 'Actor B', action: 'execute_operation', operation: rowOne },
      { actor: 'Actor B', action: 'wait_at_barrier', barrier: 'b-waits-in-order', expectBlocked: true }, { action: 'release_barrier', barrier: 'b-waits-in-order' },
      { actor: 'Actor A', action: 'commit' }, { actor: 'Actor B', action: 'execute_operation', operation: rowTwo }, { actor: 'Actor B', action: 'commit' }],
  },
  advisory: {
    name: 'Advisory transaction lock contention', ttlSeconds: 20, actors: pair,
    steps: [...beginPair,
      { actor: 'Actor A', action: 'execute_operation', operation: { type: 'advisory_lock', advisoryKey: 4242, timeoutMs: 5000 } },
      { actor: 'Actor B', action: 'execute_operation', operation: { type: 'advisory_lock', advisoryKey: 4242, timeoutMs: 5000 } },
      { actor: 'Actor B', action: 'wait_at_barrier', barrier: 'advisory-wait', expectBlocked: true }, { action: 'release_barrier', barrier: 'advisory-wait' },
      { actor: 'Actor A', action: 'commit' }, { actor: 'Actor B', action: 'commit' }],
  },
  ddl_block: {
    name: 'DDL lock blocks product query', ttlSeconds: 20, actors: pair,
    steps: [...beginPair,
      { actor: 'Actor A', action: 'execute_operation', operation: { type: 'ddl_lock_products', lockMode: 'ACCESS EXCLUSIVE', timeoutMs: 5000 } },
      { actor: 'Actor B', action: 'execute_operation', operation: { type: 'sandbox_sql', sql: 'select count(*) from products', timeoutMs: 5000 } },
      { actor: 'Actor B', action: 'wait_at_barrier', barrier: 'query-waits-on-ddl', expectBlocked: true }, { action: 'release_barrier', barrier: 'query-waits-on-ddl' },
      { actor: 'Actor A', action: 'rollback' }, { actor: 'Actor B', action: 'commit' }],
  },
  hot_row: {
    name: 'Four-actor hot row contention', ttlSeconds: 20,
    actors: [...pair, { name: 'Actor C', role: 'request C', isolation: 'read committed' }, { name: 'Actor D', role: 'request D', isolation: 'read committed' }],
    steps: [{ actor: 'Actor A', action: 'begin' }, { actor: 'Actor B', action: 'begin' }, { actor: 'Actor C', action: 'begin' }, { actor: 'Actor D', action: 'begin' },
      { actor: 'Actor A', action: 'execute_operation', operation: rowOne },
      ...['Actor B', 'Actor C', 'Actor D'].flatMap((actorName) => [
        { actor: actorName, action: 'execute_operation', operation: rowOne },
        { actor: actorName, action: 'wait_at_barrier', barrier: `${actorName}-blocked`, expectBlocked: true },
        { action: 'release_barrier', barrier: `${actorName}-blocked` },
      ]),
      { actor: 'Actor A', action: 'commit' }, { actor: 'Actor B', action: 'commit' }, { actor: 'Actor C', action: 'commit' }, { actor: 'Actor D', action: 'commit' }],
  },
}

const templateLabels: Record<string, string> = {
  row_lock: 'Row-lock blocking', lock_timeout: 'Lock timeout', long_transaction: 'Long-running transaction',
  idle_transaction: 'Idle in transaction', deadlock: 'Opposite-order deadlock', stable_order: 'Stable ordering fix',
  advisory: 'Advisory-lock contention', ddl_block: 'DDL blocks a query', hot_row: 'Hot-row contention',
}
const serializeTemplate = (key: string) => JSON.stringify(composerTemplates[key], null, 2)

export function LockLabPage() {
  const { activeSandboxId, actors, locks, refreshLive, reportError } = useLab()
  const [name, setName] = useState('Actor A')
  const [role, setRole] = useState('checkout request')
  const [isolation, setIsolation] = useState('read committed')
  const [tenantId, setTenantId] = useState(1)
  const [productId, setProductId] = useState(1)
  const [warehouseId, setWarehouseId] = useState(2)
  const [busy, setBusy] = useState('')
  const [template, setTemplate] = useState('row_lock')
  const [composition, setComposition] = useState(serializeTemplate('row_lock'))
  if (!activeSandboxId) return <Empty>Select a seeded sandbox to operate managed transactions.</Empty>

  async function open(event: FormEvent) {
    event.preventDefault(); setBusy('open')
    try { await api.openActor({ sandboxId: activeSandboxId, displayName: name, role, isolation, ttlSeconds: 60 }); setName(name === 'Actor A' ? 'Actor B' : 'Actor A'); await refreshLive() }
    catch (reason) { reportError(reason) } finally { setBusy('') }
  }
  async function act(item: Actor, command: string) {
    setBusy(`${item.id}:${command}`)
    try {
      if (command === 'begin' || command === 'commit' || command === 'rollback') await api.actorCommand(item.id, command)
      if (command === 'update') await api.executeActor(item.id, { type: 'inventory_update', tenantId, productId, warehouseId, delta: 1, timeoutMs: 30_000 })
      if (command === 'lock') await api.executeActor(item.id, { type: 'inventory_select_for_update', tenantId, productId, warehouseId, timeoutMs: 30_000 })
      if (command === 'advisory') await api.executeActor(item.id, { type: 'advisory_lock', advisoryKey: 4242, timeoutMs: 30_000 })
      if (command === 'table') await api.executeActor(item.id, { type: 'table_lock_inventory', lockMode: 'SHARE ROW EXCLUSIVE', timeoutMs: 30_000 })
      if (command === 'ddl') await api.executeActor(item.id, { type: 'ddl_lock_products', lockMode: 'ACCESS EXCLUSIVE', timeoutMs: 30_000 })
      if (command === 'cancel') await api.cancelActor(item.id)
      if (command === 'close') await api.closeActor(item.id)
      await refreshLive()
    } catch (reason) { reportError(reason) } finally { setBusy('') }
  }
  async function runComposition(event: FormEvent) {
    event.preventDefault(); setBusy('composition')
    try {
      const parsed = JSON.parse(composition) as Omit<import('../domain').CompositionRequest, 'sandboxId'>
      await api.startComposition({ ...parsed, sandboxId: activeSandboxId })
      await refreshLive()
    } catch (reason) { reportError(reason) } finally { setBusy('') }
  }

  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Managed sessions</p><h1>Transaction &amp; Lock Lab</h1><p>Each actor owns one PostgreSQL connection. Submit a blocking operation asynchronously, observe the real wait edge, then release it with commit or rollback.</p></div><span className="pill">{locks?.edges.length ?? 0} wait edges</span></section>
    <section className="split-grid lock-layout">
      <div className="page-stack">
        <form className="panel form-panel inline-form" onSubmit={open}>
          <div className="form-row three"><label>Name<input value={name} onChange={(event) => setName(event.target.value)} /></label><label>Role<input value={role} onChange={(event) => setRole(event.target.value)} /></label><label>Isolation<select value={isolation} onChange={(event) => setIsolation(event.target.value)}><option>read committed</option><option>repeatable read</option><option>serializable</option></select></label></div>
          <button className="primary" disabled={busy === 'open'}>Open actor</button>
        </form>
        <div className="actor-grid">{!actors.length && <Empty>Open Actor A and Actor B to begin.</Empty>}{actors.map((item) => {
          const session = locks?.sessions.find((candidate) => candidate.actorId === item.id)
          const waiting = Boolean(session?.waitEvent)
          return <article className={`panel actor-card ${waiting ? 'waiting' : ''}`} key={item.id}>
            <header><div><span className={`state-dot ${item.state}`} /><h2>{item.displayName}</h2></div><code>PID {item.backendPid}</code></header>
            <dl className="detail-grid"><div><dt>Role</dt><dd>{item.role}</dd></div><div><dt>Isolation</dt><dd>{item.isolation}</dd></div><div><dt>State</dt><dd>{item.state.replaceAll('_', ' ')}</dd></div><div><dt>Transaction age</dt><dd>{ms(session?.transactionAgeMillis)}</dd></div><div><dt>Wait</dt><dd>{session?.waitEvent ?? '—'}</dd></div><div><dt>TTL</dt><dd>{new Date(item.expiresAt).toLocaleTimeString()}</dd></div></dl>
            {item.currentOperationId && <div className="notice"><strong>Operation pending</strong><code>{item.currentOperationId}</code></div>}
            <div className="actions wrap">
              <button className="secondary" disabled={item.state !== 'open'} onClick={() => act(item, 'begin')}>Begin</button>
              <button className="secondary" disabled={item.state !== 'in_transaction' || Boolean(item.currentOperationId)} onClick={() => act(item, 'update')}>Update row</button>
              <button className="secondary" disabled={item.state !== 'in_transaction' || Boolean(item.currentOperationId)} onClick={() => act(item, 'lock')}>SELECT FOR UPDATE</button>
              <button className="secondary" disabled={item.state !== 'in_transaction' || Boolean(item.currentOperationId)} onClick={() => act(item, 'advisory')}>Advisory lock</button>
              <button className="secondary" disabled={item.state !== 'in_transaction' || Boolean(item.currentOperationId)} onClick={() => act(item, 'table')}>Table lock</button>
              <button className="secondary" disabled={item.state !== 'in_transaction' || Boolean(item.currentOperationId)} onClick={() => act(item, 'ddl')}>DDL lock</button>
              <button className="secondary" disabled={item.state !== 'in_transaction' || Boolean(item.currentOperationId)} onClick={() => act(item, 'commit')}>Commit</button>
              <button className="secondary" disabled={!['in_transaction', 'failed'].includes(item.state) || Boolean(item.currentOperationId)} onClick={() => act(item, 'rollback')}>Rollback</button>
              <button className="danger" disabled={!item.currentOperationId} onClick={() => act(item, 'cancel')}>Cancel op</button>
              <button className="danger" onClick={() => act(item, 'close')}>Close</button>
            </div>
          </article>
        })}</div>
      </div>
      <div className="page-stack">
        <section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Live wait-for graph</p><h2>Blocker → blocked</h2></div></header><WaitGraph actors={actors} edges={locks?.edges ?? []} /></section>
        <section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Target row</p><h2>Inventory coordinates</h2></div></header><div className="form-row three"><label>Tenant<input type="number" min="1" value={tenantId} onChange={(event) => setTenantId(Number(event.target.value))} /></label><label>Product<input type="number" min="1" value={productId} onChange={(event) => setProductId(Number(event.target.value))} /></label><label>Warehouse<input type="number" min="1" value={warehouseId} onChange={(event) => setWarehouseId(Number(event.target.value))} /></label></div><p className="muted">The smoke seed maps product 1 to tenant 1 and warehouse 2. Give both actors the same coordinates to demonstrate row blocking.</p></section>
        <section className="panel table-panel"><header className="panel-title"><div><p className="kicker">Lock evidence</p><h2>Granted and waiting locks</h2></div></header><div className="table-scroll"><table><thead><tr><th>PID</th><th>Type</th><th>Mode</th><th>Relation</th><th>Granted</th></tr></thead><tbody>{(locks?.locks ?? []).slice(0, 80).map((lock, index) => <tr key={`${lock.pid}-${lock.lockType}-${lock.mode}-${index}`}><td>{lock.pid}</td><td>{lock.lockType}</td><td>{lock.mode}</td><td>{lock.relation ?? '—'}</td><td><span className={`pill ${lock.granted ? 'ready' : 'waiting'}`}>{String(lock.granted)}</span></td></tr>)}</tbody></table></div></section>
      </div>
    </section>
    <form className="panel form-panel" onSubmit={runComposition}><header className="panel-title"><div><p className="kicker">Barrier scheduler</p><h2>Transaction composer</h2><p>Build up to eight actors and 64 bounded begin, operation, barrier, release, commit, rollback, SQLSTATE, or invariant steps. Barrier evidence is captured before release.</p></div></header><div className="form-row two"><label>Deterministic template<select value={template} onChange={(event) => { setTemplate(event.target.value); setComposition(serializeTemplate(event.target.value)) }}>{Object.entries(templateLabels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}</select></label></div><label>Composition JSON<textarea className="code-input" rows={18} value={composition} onChange={(event) => setComposition(event.target.value)} spellCheck={false} /></label><div className="actions"><button className="primary" disabled={busy !== ''}>{busy === 'composition' ? 'Starting…' : 'Run composition'}</button><button type="button" className="secondary" onClick={() => setComposition(serializeTemplate(template))}>Reset template</button></div></form>
  </div>
}

function WaitGraph({ actors, edges }: { actors: Actor[]; edges: WaitEdge[] }) {
  if (!actors.length) return <Empty>No managed actor PIDs.</Empty>
  const positions = actors.map((item, index) => ({ item, x: 80 + (index % 2) * 220, y: 55 + Math.floor(index / 2) * 105 }))
  const position = (id?: string, pid?: number) => positions.find((entry) => entry.item.id === id || entry.item.backendPid === pid)
  return <svg className="wait-graph" viewBox="0 0 380 270" role="img" aria-label="Live PostgreSQL blocker graph">
    <defs><marker id="arrow" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path d="M0,0 L8,4 L0,8 Z" fill="#ffb454" /></marker></defs>
    {edges.map((edge, index) => { const from = position(edge.blockerActorId, edge.blockerPid); const to = position(edge.blockedActorId, edge.blockedPid); if (!from || !to) return null; return <line key={index} x1={from.x} y1={from.y} x2={to.x} y2={to.y} stroke="#ffb454" strokeWidth="2" markerEnd="url(#arrow)" /> })}
    {positions.map(({ item, x, y }) => <g key={item.id} transform={`translate(${x},${y})`}><circle r="34" fill="#121a16" stroke={edges.some((edge) => edge.blockedActorId === item.id) ? '#ff7b72' : '#54d98c'} strokeWidth="2" /><text textAnchor="middle" y="-2" fill="#eef5f0" fontSize="11">{item.displayName}</text><text textAnchor="middle" y="14" fill="#7f9186" fontSize="9">PID {item.backendPid}</text></g>)}
  </svg>
}
