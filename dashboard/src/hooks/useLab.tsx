import { createContext, ReactNode, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '../api/client'
import type { Actor, Experiment, Health, LabEvent, LockSnapshot, MonitoringSnapshot, Profile, Sandbox, Scenario, WorkloadPreset, WorkloadRun } from '../domain'

interface LabState {
  health?: Health
  profiles: Profile[]
  sandboxes: Sandbox[]
  scenarios: Scenario[]
  presets: WorkloadPreset[]
  actors: Actor[]
  workloads: WorkloadRun[]
  experiments: Experiment[]
  monitoring?: MonitoringSnapshot
  monitoringHistory: MonitoringSnapshot[]
  locks?: LockSnapshot
  activeSandboxId: string
  setActiveSandboxId: (id: string) => void
  sseState: 'connecting' | 'connected' | 'disconnected'
  lastEvent?: LabEvent
  events: LabEvent[]
  livePaused: boolean
  setLivePaused: (paused: boolean) => void
  timeWindowSeconds: number
  setTimeWindowSeconds: (seconds: number) => void
  selectedTimestamp?: string
  setSelectedTimestamp: (timestamp?: string) => void
  error: string
  clearError: () => void
  reportError: (reason: unknown) => void
  refresh: () => Promise<void>
  refreshLive: () => Promise<void>
}

const LabContext = createContext<LabState | null>(null)

export function LabProvider({ children }: { children: ReactNode }) {
  const [health, setHealth] = useState<Health>()
  const [profiles, setProfiles] = useState<Profile[]>([])
  const [sandboxes, setSandboxes] = useState<Sandbox[]>([])
  const [scenarios, setScenarios] = useState<Scenario[]>([])
  const [presets, setPresets] = useState<WorkloadPreset[]>([])
  const [actors, setActors] = useState<Actor[]>([])
  const [workloads, setWorkloads] = useState<WorkloadRun[]>([])
  const [experiments, setExperiments] = useState<Experiment[]>([])
  const [monitoring, setMonitoring] = useState<MonitoringSnapshot>()
  const [monitoringHistory, setMonitoringHistory] = useState<MonitoringSnapshot[]>([])
  const [locks, setLocks] = useState<LockSnapshot>()
  const [activeSandboxId, setActiveSandbox] = useState(() => localStorage.getItem('pcl.activeSandbox') ?? '')
  const [sseState, setSSEState] = useState<LabState['sseState']>('connecting')
  const [lastEvent, setLastEvent] = useState<LabEvent>()
  const [events, setEvents] = useState<LabEvent[]>([])
  const [livePaused, setLivePaused] = useState(false)
  const [timeWindowSeconds, setTimeWindowSeconds] = useState(60)
  const [selectedTimestamp, setSelectedTimestamp] = useState<string>()
  const [error, setError] = useState('')
  const refreshTimer = useRef<number | undefined>(undefined)
  const lastEventID = useRef(0)

  const reportError = useCallback((reason: unknown) => setError(reason instanceof Error ? reason.message : 'Unexpected dashboard error.'), [])
  const clearError = useCallback(() => setError(''), [])
  const setActiveSandboxId = useCallback((id: string) => {
    setActiveSandbox(id)
    localStorage.setItem('pcl.activeSandbox', id)
  }, [])

  const refresh = useCallback(async () => {
    const [nextHealth, nextProfiles, nextSandboxes, nextScenarios, nextPresets] = await Promise.all([
      api.health(), api.profiles(), api.sandboxes(), api.scenarios(), api.workloadPresets(),
    ])
    setHealth(nextHealth)
    setProfiles(nextProfiles)
    setSandboxes(nextSandboxes)
    setScenarios(nextScenarios)
    setPresets(nextPresets)
    setActiveSandbox((current) => {
      if (current && nextSandboxes.some((item) => item.id === current)) return current
      const next = nextSandboxes[0]?.id ?? ''
      if (next) localStorage.setItem('pcl.activeSandbox', next)
      return next
    })
  }, [])

  const refreshLive = useCallback(async () => {
    const sandboxId = activeSandboxId || undefined
    const [nextActors, nextWorkloads, nextExperiments, nextMonitoring, nextLocks] = await Promise.all([
      api.actors(sandboxId), api.workloads(sandboxId), api.experiments(sandboxId), api.monitoring(sandboxId), api.locks(),
    ])
    setActors(nextActors)
    setWorkloads(nextWorkloads)
    setExperiments(nextExperiments)
    setMonitoring(nextMonitoring)
    if (!livePaused) setMonitoringHistory((current) => boundedAppend(current, nextMonitoring, 240, (item) => item.collectedAt))
    setLocks(nextLocks)
    setHealth((current) => current ? { ...current, database: { ready: true } } : current)
  }, [activeSandboxId, livePaused])

  useEffect(() => { refresh().catch(reportError) }, [refresh, reportError])
  useEffect(() => { if (sandboxes.length || activeSandboxId) refreshLive().catch(reportError) }, [activeSandboxId, refreshLive, reportError, sandboxes.length])

  useEffect(() => {
    const interval = window.setInterval(() => {
      if (!document.hidden) refreshLive().catch(reportError)
    }, 3_000)
    return () => window.clearInterval(interval)
  }, [refreshLive, reportError])

  useEffect(() => {
    const source = new EventSource(`/api/v1/events?lastEventId=${lastEventID.current}`)
    const eventTypes = [
      'sandbox.status.changed', 'experiment.status.changed', 'actor.status.changed', 'actor.operation.started',
      'actor.operation.completed', 'lock.graph.changed', 'workload.metrics.sampled', 'workload.status.changed',
      'schema.operation.completed', 'composer.barrier.arrived', 'composer.barrier.released', 'composer.step.completed',
      'safety.limit.reached', 'emergency_stop.completed',
    ]
    const handle = (raw: Event) => {
      const message = raw as MessageEvent<string>
      try {
        const event = JSON.parse(message.data) as LabEvent
        lastEventID.current = event.id
        setLastEvent(event)
        if (!livePaused) setEvents((current) => boundedAppend(current, event, 500, (item) => String(item.id)))
      } catch { /* authoritative refresh below is still safe */ }
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current)
      refreshTimer.current = window.setTimeout(() => {
        Promise.all([refresh(), refreshLive()]).catch(reportError)
      }, 120)
    }
    source.onopen = () => { setSSEState('connected'); refreshLive().catch(reportError) }
    source.onerror = () => setSSEState('disconnected')
    eventTypes.forEach((type) => source.addEventListener(type, handle))
    return () => {
      eventTypes.forEach((type) => source.removeEventListener(type, handle))
      source.close()
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current)
    }
  }, [refresh, refreshLive, reportError, livePaused])

  const value = useMemo<LabState>(() => ({
    health, profiles, sandboxes, scenarios, presets, actors, workloads, experiments, monitoring, monitoringHistory, locks,
    activeSandboxId, setActiveSandboxId, sseState, lastEvent, events, livePaused, setLivePaused, timeWindowSeconds,
    setTimeWindowSeconds, selectedTimestamp, setSelectedTimestamp, error, clearError, reportError, refresh, refreshLive,
  }), [health, profiles, sandboxes, scenarios, presets, actors, workloads, experiments, monitoring, monitoringHistory, locks, activeSandboxId, setActiveSandboxId, sseState, lastEvent, events, livePaused, timeWindowSeconds, selectedTimestamp, error, clearError, reportError, refresh, refreshLive])

  return <LabContext.Provider value={value}>{children}</LabContext.Provider>
}

export function boundedAppend<T>(current: T[], item: T, limit: number, identity: (value: T) => string): T[] {
  if (current.length > 0 && identity(current[current.length - 1]) === identity(item)) return current
  const next = [...current, item]
  return next.length > limit ? next.slice(next.length - limit) : next
}

export function useLab() {
  const value = useContext(LabContext)
  if (!value) throw new Error('useLab must be used inside LabProvider')
  return value
}
