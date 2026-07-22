import { describe, expect, it } from 'vitest'
import { comparePlans, downsample, histogramCells, parsePlan, phaseBands, timelineBounds, workerRows } from './model'

describe('visualization evidence transforms', () => {
  it('retains endpoints while bounding dense series', () => {
    const source = Array.from({ length: 1000 }, (_, index) => index)
    const result = downsample(source, 50)
    expect(result).toHaveLength(50)
    expect(result[0]).toBe(0)
    expect(result.at(-1)).toBe(999)
  })

  it('creates explicit workload phase annotations', () => {
    const samples = [sample('warmup', '2026-01-01T00:00:00Z'), sample('measurement', '2026-01-01T00:00:01Z'), sample('cooldown', '2026-01-01T00:00:02Z')]
    expect(phaseBands(samples)).toMatchObject([{ label: 'Warm-up' }, { label: 'Measurement' }, { label: 'Recovery', kind: 'recovery' }])
  })

  it('preserves histogram and worker-state evidence without manufacturing values', () => {
    const samples = [sample('measurement', '2026-01-01T00:00:00Z')]
    expect(histogramCells(samples)).toEqual([{ at: samples[0].sampledAt, upperMs: 5, count: 3 }])
    expect(workerRows(samples)).toEqual([{ worker: '0', states: [{ at: samples[0].sampledAt, state: 'executing' }] }])
  })

  it('parses and matches PostgreSQL plan nodes by stable semantics', () => {
    const before = parsePlan([{ Plan: { 'Node Type': 'Seq Scan', 'Relation Name': 'orders', 'Total Cost': 10 } }])
    const after = parsePlan([{ Plan: { 'Node Type': 'Index Scan', 'Relation Name': 'orders', 'Index Name': 'orders_idx', 'Total Cost': 3 } }])
    expect(before?.name).toBe('Seq Scan')
    expect(comparePlans(before, after)).toHaveLength(2)
  })

  it('uses all event and phase endpoints for timeline bounds', () => {
    expect(timelineBounds([{ id: 1, type: 'x', category: 'actor', label: 'x', occurredAt: '2026-01-01T00:00:02Z', payload: {} }], [{ id: 'p', label: 'P', kind: 'measurement', startedAt: '2026-01-01T00:00:00Z', finishedAt: '2026-01-01T00:00:03Z' }])).toEqual([Date.parse('2026-01-01T00:00:00Z'), Date.parse('2026-01-01T00:00:03Z')])
  })
})

function sample(phase: string, sampledAt: string): any {
  return { phase, sampledAt, latencyHistogram: [{ upperMs: 5, count: 3 }], workerStates: { 0: 'executing' } }
}
