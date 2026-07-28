import { describe, expect, it } from 'vitest'
import { initialPage, isPageID, navigation, navigationGroups, pageFromHash, pageHref } from './navigation'

describe('dashboard navigation', () => {
  it('contains every unique page exactly once in labeled groups', () => {
    expect(navigation).toHaveLength(11)
    expect(new Set(navigation.map((item) => item.id)).size).toBe(navigation.length)
    expect(navigationGroups.map((group) => group.label)).toEqual(['Observe', 'Experiment', 'Build'])
  })

  it('parses only known page hashes', () => {
    expect(pageFromHash('#/workloads')).toBe('workloads')
    expect(pageFromHash('#monitoring')).toBe('monitoring')
    expect(pageFromHash('#/unknown')).toBeUndefined()
    expect(isPageID('locks')).toBe(true)
    expect(isPageID('settings')).toBe(false)
  })

  it('prefers a deep link, recovers valid persisted state, and rejects stale state', () => {
    expect(initialPage('#/query', 'history')).toBe('query')
    expect(initialPage('', 'history')).toBe('history')
    expect(initialPage('', 'removed-page')).toBe('overview')
    expect(pageHref('workspace')).toBe('#/workspace')
  })
})
