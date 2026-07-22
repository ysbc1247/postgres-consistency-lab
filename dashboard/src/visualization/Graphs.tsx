import type { Actor, LockSnapshot, PhaseRange, SandboxTopology, TimelineEvent } from '../domain'
import { palette, timelineBounds } from './model'

export function ExperimentTimeline({ events, phases, selectedTimestamp, onSelect }: {
  events: TimelineEvent[]; phases: PhaseRange[]; selectedTimestamp?: string; onSelect: (timestamp: string) => void
}) {
  if (!events.length && !phases.length) return <div className="chart-empty">No lifecycle events were retained for this experiment.</div>
  const [start, end] = timelineBounds(events, phases)
  const scale = (at: string) => 3 + ((Date.parse(at) - start) / (end - start)) * 94
  return <div className="experiment-timeline">
    <div className="timeline-track" aria-label="Experiment phases and events">
      {phases.map((phase) => <div key={phase.id} className={`phase-band ${phase.kind}`} style={{ left: `${scale(phase.startedAt)}%`, width: `${Math.max(1, scale(phase.finishedAt) - scale(phase.startedAt))}%` }}><span>{phase.label}</span></div>)}
      {events.map((event) => <button key={event.id} className={`event-pin ${event.category}`} style={{ left: `${scale(event.occurredAt)}%` }} title={`${event.label} · ${new Date(event.occurredAt).toLocaleTimeString()}`} aria-label={`${event.label} at ${new Date(event.occurredAt).toLocaleTimeString()}`} onClick={() => onSelect(event.occurredAt)} />)}
      {selectedTimestamp && <span className="timeline-cursor" style={{ left: `${scale(selectedTimestamp)}%` }} />}
    </div>
    <div className="event-feed">{events.slice(-12).reverse().map((event) => <button key={event.id} className={event.occurredAt === selectedTimestamp ? 'selected' : ''} onClick={() => onSelect(event.occurredAt)}><span className={`event-symbol ${event.category}`} /> <time>{new Date(event.occurredAt).toLocaleTimeString()}</time><strong>{event.label}</strong><small>{event.type}</small></button>)}</div>
  </div>
}

export function WaitGraph({ snapshot }: { snapshot?: LockSnapshot }) {
  const sessions = snapshot?.sessions ?? []
  const edges = snapshot?.edges ?? []
  if (!sessions.length) return <div className="chart-empty">No PostgreSQL sessions are visible in this snapshot.</div>
  const width = 720
  const height = Math.max(220, Math.ceil(sessions.length / 4) * 150)
  const positions = new Map<number, { x: number; y: number }>()
  sessions.forEach((session, index) => positions.set(session.pid, { x: 95 + (index % 4) * 175, y: 76 + Math.floor(index / 4) * 140 }))
  return <div className="svg-scroll"><svg className="wait-graph" viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`${sessions.length} sessions and ${edges.length} wait-for edges`}>
    <defs><marker id="wait-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill={palette.red} /></marker></defs>
    {edges.map((edge, index) => { const from = positions.get(edge.blockedPid); const to = positions.get(edge.blockerPid); if (!from || !to) return null; const bend = Math.abs(from.x - to.x) < 4 ? 42 : 0; return <g key={`${edge.blockedPid}-${edge.blockerPid}-${index}`}><path d={`M ${from.x} ${from.y} Q ${(from.x + to.x) / 2 + bend} ${(from.y + to.y) / 2 - 34} ${to.x} ${to.y}`} fill="none" stroke={palette.red} strokeWidth="2" markerEnd="url(#wait-arrow)" /><text x={(from.x + to.x) / 2} y={(from.y + to.y) / 2 - 14} fill={palette.red} fontSize="9" textAnchor="middle">{edge.waitEvent ?? 'lock'} · {Math.round(edge.waitMillis)}ms</text></g> })}
    {sessions.map((session) => { const point = positions.get(session.pid)!; const waiting = session.blockerPids.length > 0 || Boolean(session.waitEvent); return <g key={session.pid} transform={`translate(${point.x - 66} ${point.y - 32})`}><rect width="132" height="64" rx="10" fill={waiting ? '#271715' : '#111915'} stroke={waiting ? palette.red : session.managed ? palette.mint : '#3a463f'} /><circle cx="15" cy="16" r="4" fill={waiting ? palette.red : session.managed ? palette.mint : palette.slate} /><text x="25" y="20" fill="#dce8e0" fontSize="10" fontWeight="700">{session.actorId ?? session.workloadId?.slice(0, 12) ?? `PID ${session.pid}`}</text><text x="12" y="39" fill={palette.ink} fontSize="8">PID {session.pid} · {session.state}</text><text x="12" y="53" fill={palette.slate} fontSize="8">{session.waitEvent ?? (session.managed ? 'managed' : 'unmanaged')}</text></g> })}
  </svg></div>
}

export function ActorLanes({ actors, snapshot }: { actors: Actor[]; snapshot?: LockSnapshot }) {
  if (!actors.length) return <div className="chart-empty">Open actors or replay a composition to populate transaction lanes.</div>
  const byPID = new Map((snapshot?.sessions ?? []).map((session) => [session.pid, session]))
  return <div className="actor-lanes" role="img" aria-label="Managed actor transaction lanes">{actors.map((actor) => {
    const session = byPID.get(actor.backendPid)
    const waiting = Boolean(session?.waitEvent)
    return <div className="actor-lane" key={actor.id}><header><span className={`state-dot ${waiting ? 'failed' : actor.state}`} /><strong>{actor.displayName}</strong><code>PID {actor.backendPid}</code><small>{actor.isolation}</small></header><div className="lane-track"><span className="lane-segment transaction">{actor.state.replaceAll('_', ' ')}</span>{session?.waitEvent && <span className="lane-segment waiting">wait {session.waitEvent}</span>}{!session?.waitEvent && <span className="lane-segment current">{session?.queryPreview || 'session ready'}</span>}</div></div>
  })}</div>
}

export function TopologyMap({ topology, selected, onSelect }: { topology: SandboxTopology; selected?: string; onSelect: (table: string) => void }) {
  const tables = topology.tables.slice(0, 32)
  const width = 880
  const columns = 4
  const rows = Math.ceil(tables.length / columns)
  const height = Math.max(240, rows * 118 + 30)
  const positions = new Map(tables.map((table, index) => [table.name, { x: 18 + (index % columns) * 215, y: 20 + Math.floor(index / columns) * 118 }]))
  return <div className="svg-scroll"><svg className="topology-map" viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`${tables.length} sandbox relations and ${topology.foreignKeys.length} foreign keys`}>
    <defs><marker id="fk-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto"><path d="M0 0L10 5L0 10z" fill="#4c6256" /></marker></defs>
    {topology.foreignKeys.map((fk) => { const from = positions.get(fk.fromTable); const to = positions.get(fk.toTable); if (!from || !to) return null; return <path key={fk.name} d={`M ${from.x + 92} ${from.y + 36} C ${from.x + 112} ${from.y + 36}, ${to.x + 72} ${to.y + 36}, ${to.x + 92} ${to.y + 36}`} fill="none" stroke="#4c6256" strokeWidth="1.3" markerEnd="url(#fk-arrow)" /> })}
    {tables.map((table) => { const point = positions.get(table.name)!; const active = selected === table.name; return <g key={table.name} transform={`translate(${point.x} ${point.y})`} className="topology-node" tabIndex={0} role="button" aria-label={`${table.name}, ${table.category}, ${table.estimatedRows} estimated rows`} onClick={() => onSelect(table.name)} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') onSelect(table.name) }}><rect width="184" height="72" rx="8" fill={active ? '#183222' : '#111713'} stroke={active ? palette.mint : '#34423a'} /><rect width="5" height="72" rx="3" fill={categoryColor(table.category)} /><text x="17" y="23" fill="#e2ebe5" fontSize="11" fontWeight="700">{table.name}</text><text x="17" y="42" fill={palette.slate} fontSize="8">{table.category} · {table.estimatedRows.toLocaleString()} rows</text><text x="17" y="57" fill={palette.ink} fontSize="8">heap {bytes(table.heapBytes)} · index {bytes(table.indexBytes)}</text></g> })}
  </svg></div>
}

function categoryColor(category: string) { return category === 'queue' ? palette.amber : category === 'ledger' ? palette.violet : category === 'outbox' ? palette.cyan : palette.mint }
function bytes(value: number) { return value > 1_048_576 ? `${(value / 1_048_576).toFixed(1)}M` : value > 1_024 ? `${(value / 1_024).toFixed(0)}K` : `${value}B` }
