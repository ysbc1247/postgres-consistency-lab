import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { TimeControls } from './Primitives'

describe('shared visualization time controls', () => {
  it('exposes recent presets, full retention, custom inputs, and the cursor state accessibly', () => {
    const markup = renderToStaticMarkup(<TimeControls
      range={{ kind: 'relative', seconds: 300 }}
      setRange={() => {}}
      bounds={{ from: '2026-01-01T00:00:00Z', to: '2026-01-01T00:15:00Z' }}
      selectedTimestamp="2026-01-01T00:10:00Z"
      clearSelection={() => {}}
    />)

    expect(markup).toContain('aria-label="Recent evidence range"')
    expect(markup).toContain('aria-pressed="true">5m</button>')
    expect(markup).toContain('>1m</button>')
    expect(markup).toContain('>15m</button>')
    expect(markup).toContain('>All</button>')
    expect(markup).toContain('aria-label="Range start"')
    expect(markup).toContain('aria-label="Range end"')
    expect(markup).toContain('Clear cursor')
  })
})
