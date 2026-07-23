import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { WorkloadRun } from '../domain'
import { HotKeyBars, LatencyHeatmap, WorkerStateMatrix } from './EvidenceViews'

describe('workload evidence views', () => {
  it('renders unavailable states instead of throwing when legacy samples are null', () => {
    const run = { samples: null } as unknown as WorkloadRun

    expect(renderToStaticMarkup(<LatencyHeatmap run={run} />)).toContain('unavailable')
    expect(renderToStaticMarkup(<WorkerStateMatrix run={run} />)).toContain('unavailable')
    expect(renderToStaticMarkup(<HotKeyBars run={run} />)).toContain('unavailable')
  })
})
