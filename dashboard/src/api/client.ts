import type {
  Actor, ActorOperation, Artifact, CompositionRequest, Experiment, Health, LockSnapshot, MonitoringSnapshot, Profile, QueryRequest,
  ExperimentReplay, QueryResult, Sandbox, SandboxKind, SandboxTopology, Scenario, SchemaSummary, WorkloadConfig, WorkloadPreset, WorkloadRun,
} from '../domain'

interface APIErrorPayload { error?: { code?: string; message?: string } }

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: { 'Content-Type': 'application/json', 'X-Lab-Source': 'dashboard', ...init?.headers },
  })
  if (!response.ok) {
    const payload = (await response.json().catch(() => ({}))) as APIErrorPayload
    throw new Error(payload.error?.message ?? `Request failed with status ${response.status}`)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

function normalizeWorkload(run: WorkloadRun): WorkloadRun {
  return { ...run, samples: Array.isArray(run.samples) ? run.samples : [] }
}

function normalizeReplay(replay: ExperimentReplay): ExperimentReplay {
  return {
    ...replay,
    phases: Array.isArray(replay.phases) ? replay.phases : [],
    events: Array.isArray(replay.events) ? replay.events : [],
    artifacts: Array.isArray(replay.artifacts) ? replay.artifacts : [],
    planArtifacts: Array.isArray(replay.planArtifacts) ? replay.planArtifacts : [],
    lockSnapshots: Array.isArray(replay.lockSnapshots) ? replay.lockSnapshots : [],
    unavailable: Array.isArray(replay.unavailable) ? replay.unavailable : [],
    workload: replay.workload ? normalizeWorkload(replay.workload) : undefined,
  }
}

export interface CreateSandboxInput { displayName: string; kind: SandboxKind; profile: string; seed: number; confirmLocal: boolean }

export const api = {
  health: () => request<Health>('/api/v1/health'),
  profiles: () => request<Profile[]>('/api/v1/profiles'),
  scenarios: () => request<Scenario[]>('/api/v1/scenarios'),
  startScenario: (sandboxId: string, scenarioId: string) => request<Experiment>('/api/v1/scenario-runs', { method: 'POST', body: JSON.stringify({ sandboxId, scenarioId }) }),
  startComposition: (input: CompositionRequest) => request<Experiment>('/api/v1/compositions', { method: 'POST', body: JSON.stringify(input) }),
  sandboxes: () => request<Sandbox[]>('/api/v1/sandboxes'),
  createSandbox: (input: CreateSandboxInput) => request<Sandbox>('/api/v1/sandboxes', { method: 'POST', body: JSON.stringify(input) }),
  inspectSandbox: (id: string) => request<SchemaSummary>(`/api/v1/sandboxes/${id}/schema`),
  topology: (id: string) => request<SandboxTopology>(`/api/v1/sandboxes/${id}/topology`),
  deleteSandbox: (id: string) => request<void>(`/api/v1/sandboxes/${id}`, { method: 'DELETE' }),
  actors: (sandboxId?: string) => request<Actor[]>(`/api/v1/actors${sandboxId ? `?sandboxId=${encodeURIComponent(sandboxId)}` : ''}`),
  openActor: (input: { sandboxId: string; displayName: string; role: string; isolation: string; ttlSeconds: number }) => request<Actor>('/api/v1/actors', { method: 'POST', body: JSON.stringify(input) }),
  actorCommand: (id: string, command: 'begin' | 'commit' | 'rollback') => request<Actor>(`/api/v1/actors/${id}/${command}`, { method: 'POST' }),
  executeActor: (id: string, input: Record<string, unknown>) => request<ActorOperation>(`/api/v1/actors/${id}/operations`, { method: 'POST', body: JSON.stringify(input) }),
  cancelActor: (id: string) => request<ActorOperation>(`/api/v1/actors/${id}/cancel`, { method: 'POST' }),
  closeActor: (id: string) => request<Actor>(`/api/v1/actors/${id}`, { method: 'DELETE' }),
  actorOperation: (id: string) => request<ActorOperation>(`/api/v1/actor-operations/${id}`),
  locks: () => request<LockSnapshot>('/api/v1/locks'),
  workloadPresets: () => request<WorkloadPreset[]>('/api/v1/workload-presets'),
  workloads: (sandboxId?: string) => request<WorkloadRun[]>(`/api/v1/workloads${sandboxId ? `?sandboxId=${encodeURIComponent(sandboxId)}` : ''}`).then((items) => (Array.isArray(items) ? items : []).map(normalizeWorkload)),
  startWorkload: (input: WorkloadConfig) => request<WorkloadRun>('/api/v1/workloads', { method: 'POST', body: JSON.stringify(input) }).then(normalizeWorkload),
  workload: (id: string) => request<WorkloadRun>(`/api/v1/workloads/${id}`).then(normalizeWorkload),
  cancelWorkload: (id: string, reason = 'dashboard request') => request<WorkloadRun>(`/api/v1/workloads/${id}/cancel`, { method: 'POST', body: JSON.stringify({ reason }) }).then(normalizeWorkload),
  monitoring: (sandboxId?: string) => request<MonitoringSnapshot>(`/api/v1/monitoring${sandboxId ? `?sandboxId=${encodeURIComponent(sandboxId)}` : ''}`),
  startQuery: (input: QueryRequest) => request<QueryResult>('/api/v1/queries', { method: 'POST', body: JSON.stringify(input) }),
  query: (id: string) => request<QueryResult>(`/api/v1/queries/${id}`),
  cancelQuery: (id: string) => request<QueryResult>(`/api/v1/queries/${id}/cancel`, { method: 'POST' }),
  createIndex: (input: { sandboxId: string; table: string; name: string; method: string; columns: string[]; include: string[]; predicate: string; concurrent: boolean; confirm: boolean }) => request('/api/v1/indexes', { method: 'POST', body: JSON.stringify(input) }),
  dropIndex: (sandboxId: string, name: string) => request(`/api/v1/indexes/${encodeURIComponent(name)}`, { method: 'DELETE', body: JSON.stringify({ sandboxId, confirm: true }) }),
  experiments: (sandboxId?: string) => request<Experiment[]>(`/api/v1/experiments${sandboxId ? `?sandboxId=${encodeURIComponent(sandboxId)}` : ''}`),
  cancelExperiment: (id: string, reason = 'dashboard request') => request<Experiment>(`/api/v1/experiments/${id}/cancel`, { method: 'POST', body: JSON.stringify({ reason }) }),
  artifacts: (id: string) => request<Artifact[]>(`/api/v1/experiments/${id}/artifacts`),
  replay: (id: string) => request<ExperimentReplay>(`/api/v1/experiments/${id}/replay`).then(normalizeReplay),
  emergencyStop: () => request('/api/v1/emergency-stop', { method: 'POST' }),
}
