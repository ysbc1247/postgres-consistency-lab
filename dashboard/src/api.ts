import type { CreateSandboxInput, Profile, Sandbox, SchemaSummary } from './types'

interface APIErrorPayload {
  error?: {
    code?: string
    message?: string
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...init?.headers,
    },
  })
  if (!response.ok) {
    const payload = (await response.json().catch(() => ({}))) as APIErrorPayload
    throw new Error(payload.error?.message ?? `Request failed with status ${response.status}`)
  }
  if (response.status === 204) {
    return undefined as T
  }
  return response.json() as Promise<T>
}

export const api = {
  profiles: () => request<Profile[]>('/api/v1/profiles'),
  sandboxes: () => request<Sandbox[]>('/api/v1/sandboxes'),
  createSandbox: (input: CreateSandboxInput) =>
    request<Sandbox>('/api/v1/sandboxes', {
      method: 'POST',
      body: JSON.stringify(input),
    }),
  inspectSandbox: (id: string) => request<SchemaSummary>(`/api/v1/sandboxes/${id}/schema`),
  deleteSandbox: (id: string) => request<void>(`/api/v1/sandboxes/${id}`, { method: 'DELETE' }),
}
