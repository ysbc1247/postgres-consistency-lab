import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from './client'

afterEach(() => vi.unstubAllGlobals())

describe('dashboard API client', () => {
  it('marks mutations as dashboard-originated and calls emergency stop explicitly', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)

    await api.emergencyStop()

    expect(fetchMock).toHaveBeenCalledWith('/api/v1/emergency-stop', expect.objectContaining({
      method: 'POST',
      headers: expect.objectContaining({ 'X-Lab-Source': 'dashboard' }),
    }))
  })

  it('encodes sandbox filters and surfaces bounded API errors', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response('[]', { status: 200, headers: { 'Content-Type': 'application/json' } }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: { message: 'sandbox is busy' } }), { status: 409, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)

    await api.actors('sbx with spaces')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/actors?sandboxId=sbx%20with%20spaces')
    await expect(api.deleteSandbox('sbx_busy')).rejects.toThrow('sandbox is busy')
  })

  it('starts scenario and composition runs through the bounded experiment endpoints', async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(new Response('{}', { status: 202, headers: { 'Content-Type': 'application/json' } })))
    vi.stubGlobal('fetch', fetchMock)

    await api.startScenario('sbx_1', 'tx-write-skew')
    await api.startComposition({ sandboxId: 'sbx_1', name: 'barrier', ttlSeconds: 10, actors: [{ name: 'A', role: 'test', isolation: 'read committed' }], steps: [{ actor: 'A', action: 'begin' }] })

    expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/scenario-runs')
    expect(fetchMock.mock.calls[1][0]).toBe('/api/v1/compositions')
    expect(fetchMock.mock.calls[1][1]).toEqual(expect.objectContaining({ method: 'POST', body: expect.stringContaining('"ttlSeconds":10') }))
  })

  it('normalizes legacy null workload samples before visualization code sees them', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('[{"id":"wrk_1","samples":null}]', { status: 200, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)

    const workloads = await api.workloads()

    expect(workloads[0].samples).toEqual([])
  })
})
