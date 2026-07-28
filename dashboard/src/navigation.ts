import type { PageID } from './domain'

export interface NavigationItem {
  id: PageID
  label: string
  shortLabel: string
  glyph: string
}

export interface NavigationGroup {
  label: string
  items: NavigationItem[]
}

export const navigationGroups: NavigationGroup[] = [
  {
    label: 'Observe',
    items: [
      { id: 'overview', label: 'Overview', shortLabel: 'Overview', glyph: 'OV' },
      { id: 'monitoring', label: 'Database Monitoring', shortLabel: 'Monitor', glyph: 'DB' },
      { id: 'history', label: 'Experiment History', shortLabel: 'History', glyph: 'HI' },
    ],
  },
  {
    label: 'Experiment',
    items: [
      { id: 'workspace', label: 'Experiment Workspace', shortLabel: 'Workspace', glyph: 'EW' },
      { id: 'scenarios', label: 'Scenarios', shortLabel: 'Scenarios', glyph: 'SC' },
      { id: 'locks', label: 'Transaction & Lock Lab', shortLabel: 'Lock Lab', glyph: 'TX' },
      { id: 'workloads', label: 'Workload Studio', shortLabel: 'Workloads', glyph: 'WL' },
    ],
  },
  {
    label: 'Build',
    items: [
      { id: 'sandboxes', label: 'Sandboxes', shortLabel: 'Sandboxes', glyph: 'SB' },
      { id: 'query', label: 'Query Lab', shortLabel: 'Queries', glyph: 'QL' },
      { id: 'indexes', label: 'Index Studio', shortLabel: 'Indexes', glyph: 'IX' },
      { id: 'functions', label: 'Function Lab', shortLabel: 'Functions', glyph: 'FN' },
    ],
  },
]

export const navigation = navigationGroups.flatMap((group) => group.items)

export function isPageID(value: string | null | undefined): value is PageID {
  return navigation.some((item) => item.id === value)
}

export function pageFromHash(hash: string): PageID | undefined {
  const value = hash.replace(/^#\/?/, '').split(/[/?]/, 1)[0]
  return isPageID(value) ? value : undefined
}

export function initialPage(hash: string, stored: string | null): PageID {
  return pageFromHash(hash) ?? (isPageID(stored) ? stored : 'overview')
}

export function pageHref(page: PageID) {
  return `#/${page}`
}
