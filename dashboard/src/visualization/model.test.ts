import { describe, expect, it } from 'vitest'
import { comparePlans, downsample, histogramCells, mergeTimeBounds, parsePlan, phaseBands, resolveTimeInterval, timeBounds, timelineBounds, validateCustomRange, withinInterval, workerRows } from './model'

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

  it('anchors recent presets at the latest retained evidence and filters inclusively', () => {
    const items = ['2026-01-01T00:00:00Z', '2026-01-01T00:10:00Z', '2026-01-01T00:15:00Z']
    const bounds = timeBounds(items, (item) => item)
    const interval = resolveTimeInterval({ kind: 'relative', seconds: 300 }, bounds)
    expect(withinInterval(items, interval, (item) => item)).toEqual(items.slice(1))
  })

  it('merges evidence bounds and validates custom ranges without accepting empty time', () => {
    const bounds = mergeTimeBounds(
      { from: '2026-01-01T00:05:00Z', to: '2026-01-01T00:10:00Z' },
      { from: '2026-01-01T00:00:00Z', to: '2026-01-01T00:15:00Z' },
    )
    expect(bounds).toEqual({ from: '2026-01-01T00:00:00.000Z', to: '2026-01-01T00:15:00.000Z' })
    expect(validateCustomRange('', '', bounds)).toMatch(/valid start/)
    expect(validateCustomRange('2026-01-01T00:16:00Z', '2026-01-01T00:17:00Z', bounds)).toMatch(/outside/)
    expect(validateCustomRange('2026-01-01T00:01:00Z', '2026-01-01T00:02:00Z', bounds)).toBe('')
  })

  it('treats absent workload visualization collections as unavailable evidence', () => {
    expect(phaseBands(null)).toEqual([])
    expect(histogramCells(null as never)).toEqual([])
    expect(workerRows(null as never)).toEqual([])
  })
})

function sample(phase: string, sampledAt: string): any {
  return { phase, sampledAt, latencyHistogram: [{ upperMs: 5, count: 3 }], workerStates: { 0: 'executing' } }
}
