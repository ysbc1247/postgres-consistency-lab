export type SandboxKind = 'basic' | 'custom'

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

export interface CreateSandboxInput {
  displayName: string
  kind: SandboxKind
  profile: string
  seed: number
  confirmLocal: boolean
}
