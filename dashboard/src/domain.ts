export type SandboxKind = 'basic' | 'custom'
export type PageID = 'overview' | 'workspace' | 'sandboxes' | 'scenarios' | 'locks' | 'workloads' | 'query' | 'indexes' | 'functions' | 'monitoring' | 'history'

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

export interface TopologyColumn { table: string; name: string; dataType: string; nullable: boolean; primaryKey: boolean }
export interface TopologyTable { name: string; category: string; estimatedRows: number; heapBytes: number; indexBytes: number; toastBytes: number; totalBytes: number }
export interface TopologyForeignKey { name: string; fromTable: string; toTable: string; definition: string }
export interface TopologyIndex { name: string; table: string; definition: string; sizeBytes: number }
export interface TopologyFunction { name: string; arguments: string; result: string }
export interface TopologyTrigger { name: string; table: string; function: string }
export interface SandboxTopology {
  collectedAt: string; sandboxId: string; schemaName: string; tables: TopologyTable[]; columns: TopologyColumn[]
  foreignKeys: TopologyForeignKey[]; indexes: TopologyIndex[]; functions: TopologyFunction[]; triggers: TopologyTrigger[]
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
  attemptedDelta: number
  succeededDelta: number
  failedDelta: number
  retriedDelta: number
  timedOutDelta: number
  commitsDelta: number
  rollbacksDelta: number
  rowsDelta: number
  operationDelta: Record<string, number>
  sqlstateDelta: Record<string, number>
  workerStates: Record<string, string>
  latencyHistogram: { upperMs: number; count: number }[]
  hotKeys: { key: string; count: number }[]
  poolInUse: number
  poolWaiting: number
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
  schema: string; name: string; tableBytes: number; indexBytes: number; toastBytes: number; totalBytes: number; estimatedRows: number; liveRows: number; deadRows: number
  sequentialScans: number; indexScans: number; rowsInserted: number; rowsUpdated: number; rowsDeleted: number; hotUpdates: number
  lastVacuum?: string; lastAutovacuum?: string; lastAnalyze?: string; lastAutoanalyze?: string
}
export interface IndexStat {
  schema: string; table: string; name: string; definition: string; sizeBytes: number; scans: number; tuplesRead: number; tuplesFetched: number; constraintOwned: boolean
  unique: boolean; primary: boolean; valid: boolean; predicate?: string; keyColumns: string[]; includedColumns: string[]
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
  postgresqlVersion: string
  samplingIntervalMs: number
  measurementScope: string
  semantics: Record<string, string>
  instance: {
    postgresqlVersion: string; uptimeSeconds: number; databaseSizeBytes: number; activeSessions: number; idleSessions: number
    idleInTransaction: number; waitingSessions: number; activeTransactions: number; oldestTransactionMillis: number
    cacheHitRatio?: number; currentExperiments: number; currentWorkloads: number; safetyStatus: string
  }
  counters: Counters
  rates: { windowSeconds: number; commitsPerSecond: number; rollbacksPerSecond: number; rowsPerSecond: number; walBytesPerSecond: number; tempBytesPerSecond: number }
  locks: LockSnapshot
  sessionStates: { state: string; count: number }[]
  waitEvents: { type: string; event: string; count: number }[]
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

export interface PhaseRange { id: string; label: string; kind: string; startedAt: string; finishedAt: string }
export interface TimelineEvent { id: number; type: string; category: string; label: string; occurredAt: string; payload: unknown }
export interface ExperimentReplay {
  collectedAt: string
  postgresqlVersion: string
  samplingIntervalMs: number
  scope: { sandboxId: string; experimentId: string; databaseCounters: string; relationStatistics: string; missingValues: string }
  experiment: Experiment
  phases: PhaseRange[]
  events: TimelineEvent[]
  artifacts: Artifact[]
  planArtifacts: Artifact[]
  workload?: WorkloadRun
  lockSnapshots: LockSnapshot[]
  live?: MonitoringSnapshot
  unavailable: string[]
}
