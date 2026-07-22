export type SandboxKind = 'basic' | 'custom'
export type PageID = 'overview' | 'sandboxes' | 'scenarios' | 'locks' | 'workloads' | 'query' | 'indexes' | 'functions' | 'monitoring' | 'history'

export interface Profile {
  name: string
  description: string
  tenants: number
  users: number
  products: number
  orders: number
  historyRows: number
  maxWorkers: number
  maxActors: number
  maxDurationSeconds: number
}

export interface Sandbox {
  id: string
  schemaName: string
  displayName: string
  kind: SandboxKind
  profile: string
  status: string
  seed: number
  expectedRows: number
  createdAt: string
  seededAt?: string
}

export interface SchemaSummary {
  sandboxId: string
  schemaName: string
  tables: number
  indexes: number
  functions: number
  estimatedRows: number
  totalBytes: number
}

export interface Actor {
  id: string
  sandboxId: string
  experimentId?: string
  displayName: string
  role: string
  backendPid: number
  applicationName: string
  isolation: string
  state: string
  currentOperationId?: string
  createdAt: string
  lastActivityAt: string
  expiresAt: string
  cleanupState: string
}

export interface ActorOperation {
  id: string
  actorId: string
  type: string
  state: string
  sqlstate?: string
  rowsAffected?: number
  safeError?: string
  createdAt: string
  startedAt?: string
  finishedAt?: string
}

export interface Session {
  pid: number
  actorId?: string
  workloadId?: string
  managed: boolean
  applicationName: string
  state: string
  backendType: string
  waitEventType?: string
  waitEvent?: string
  transactionAgeMillis?: number
  queryAgeMillis?: number
  waitDurationMillis?: number
  blockerPids: number[]
  queryPreview: string
}

export interface LockEvidence {
  pid: number
  actorId?: string
  lockType: string
  mode: string
  granted: boolean
  relation?: string
}

export interface WaitEdge {
  blockerPid: number
  blockedPid: number
  blockerActorId?: string
  blockedActorId?: string
  waitEvent?: string
  waitMillis: number
}

export interface LockSnapshot {
  collectedAt: string
  sessions: Session[]
  locks: LockEvidence[]
  edges: WaitEdge[]
}

export interface Counters {
  collectedAt: string
  commits: number
  rollbacks: number
  deadlocks: number
  blocksRead: number
  blocksHit: number
  rowsReturned: number
  rowsFetched: number
  rowsInserted: number
  rowsUpdated: number
  rowsDeleted: number
  tempFiles: number
  tempBytes: number
  walRecords: number
  walBytes: number
}

export interface LatencySummary { p50Ms: number; p95Ms: number; p99Ms: number; maxMs: number }

export interface WorkloadConfig {
  sandboxId: string
  preset?: string
  warmupSeconds: number
  measurementSeconds: number
  cooldownSeconds: number
  workers: number
  targetOperationsPerSecond: number
  connectionPoolSize: number
  seed: number
  isolation: string
  transactionBatchSize: number
  operationMix: Record<string, number>
  customSql?: string
  hotKeyRatio: number
  hotTenantRatio: number
  distribution: string
  payloadBytes: number
  thinkTimeMs: number
  statementTimeoutMs: number
  lockTimeoutMs: number
  retryCount: number
  retryBackoffMs: number
  errorThreshold: number
  latencyThresholdMs: number
  budgets: { maxOperations: number; maxWalBytes: number; maxTempBytes: number; maxRows: number }
  heavy: boolean
  confirmHeavy: boolean
}

export interface WorkloadPreset { id: string; name: string; description: string; config: WorkloadConfig }
export interface WorkloadSample {
  id?: number
  workloadId: string
  phase: string
  sampledAt: string
  attempted: number
  succeeded: number
  failed: number
  retried: number
  timedOut: number
  activeWorkers: number
  latency: LatencySummary
  database: Counters
  databaseDelta: Counters
}

export interface WorkloadRun {
  id: string
  experimentId: string
  sandboxId: string
  preset?: string
  config: WorkloadConfig
  status: string
  phase: string
  attempted: number
  succeeded: number
  failed: number
  retried: number
  timedOut: number
  commits: number
  rollbacks: number
  rowsAffected: number
  activeWorkers: number
  sqlstates: Record<string, number>
  operations: Record<string, number>
  latency: LatencySummary
  connectionAcquireLatency: LatencySummary
  baseline: Counters
  experimentDelta: Counters
  recovery: Counters
  safetyLimit?: string
  cancellationReason?: string
  cleanupResult?: string
  createdAt: string
  startedAt?: string
  finishedAt?: string
  samples: WorkloadSample[]
}

export interface QueryRequest {
  sandboxId: string
  mode: 'read' | 'write' | 'ddl' | 'maintenance'
  sql: string
  explain: boolean
  analyze: boolean
  rowLimit: number
  byteLimit: number
  statementTimeoutMs: number
  lockTimeoutMs: number
}

export interface QueryResult {
  id: string
  experimentId: string
  sandboxId: string
  mode: string
  sqlDigest: string
  sqlPreview: string
  status: string
  estimatedPlan: boolean
  executedPlan: boolean
  columns: string[]
  rows: unknown[][]
  rowsAffected: number
  resultBytes: number
  plan?: unknown
  sqlstate?: string
  safeError?: string
  databaseDelta: Counters
  createdAt: string
  finishedAt?: string
}

export interface TableStat {
  schema: string; name: string; tableBytes: number; totalBytes: number; estimatedRows: number; liveRows: number; deadRows: number
  sequentialScans: number; indexScans: number; rowsInserted: number; rowsUpdated: number; rowsDeleted: number; hotUpdates: number
  lastVacuum?: string; lastAutovacuum?: string; lastAnalyze?: string; lastAutoanalyze?: string
}
export interface IndexStat {
  schema: string; table: string; name: string; definition: string; sizeBytes: number; scans: number; tuplesRead: number; tuplesFetched: number; constraintOwned: boolean
}
export interface FunctionStat {
  schema: string; name: string; arguments: string; result: string; language: string; volatility: string; parallelSafety: string
  securityDefiner: boolean; owner: string; source: string; calls: number; totalTimeMs: number; selfTimeMs: number
}
export interface TriggerStat { schema: string; table: string; name: string; enabled: string; function: string; definition: string }
export interface QueryStat {
  queryId: string; calls: number; totalExecutionMs: number; meanExecutionMs: number; rows: number; sharedBlockHits: number; sharedBlockReads: number
  tempBlockReads: number; tempBlockWrites: number; walRecords: number; walBytes: number; queryPreview: string
}

export interface MonitoringSnapshot {
  collectedAt: string
  semantics: Record<string, string>
  instance: {
    postgresqlVersion: string; uptimeSeconds: number; databaseSizeBytes: number; activeSessions: number; idleSessions: number
    idleInTransaction: number; waitingSessions: number; activeTransactions: number; oldestTransactionMillis: number
    cacheHitRatio?: number; currentExperiments: number; currentWorkloads: number; safetyStatus: string
  }
  counters: Counters
  rates: { windowSeconds: number; commitsPerSecond: number; rollbacksPerSecond: number; rowsPerSecond: number; walBytesPerSecond: number; tempBytesPerSecond: number }
  locks: LockSnapshot
  topQueries: QueryStat[]
  tables: TableStat[]
  indexes: IndexStat[]
  functions: FunctionStat[]
  triggers: TriggerStat[]
  progress: { pid: number; kind: string; relation?: string; phase: string; completed?: number; total?: number }[]
}

export interface Experiment {
  id: string; sandboxId: string; type: string; name: string; definitionId?: string; configuration: unknown; status: string
  invariantResult?: unknown; sqlstateSummary: Record<string, number>; cancellationReason?: string; safeErrorCode?: string
  createdAt: string; startedAt?: string; finishedAt?: string
}
export interface Artifact { id: string; experimentId?: string; sandboxId: string; type: string; label: string; mediaType: string; content: unknown; contentBytes: number; createdAt: string }
export interface Scenario {
  id: string; family: string; title: string; story: string; invariant: string; strategies: string[]; evidence: string[]; status: string
}
export interface CompositionRequest {
  sandboxId: string
  name: string
  ttlSeconds: number
  actors: { name: string; role: string; isolation: string }[]
  steps: {
    actor?: string; action: string; barrier?: string; expectBlocked?: boolean
    operation?: Record<string, unknown>; expectedSqlstate?: string; sql?: string; expectedValue?: string
  }[]
}
export interface Health { status: string; database?: { ready: boolean }; mutationsEnabled?: boolean }
export interface LabEvent { id: number; experimentId?: string; sandboxId?: string; type: string; payload: unknown; occurredAt: string }
