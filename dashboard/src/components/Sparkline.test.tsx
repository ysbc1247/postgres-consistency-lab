import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { Sparkline } from './Sparkline'

describe('Sparkline', () => {
  it('renders measured values as a bounded accessible SVG', () => {
    const markup = renderToStaticMarkup(<Sparkline label="Measured throughput" values={[4, 9, 6]} />)
    expect(markup).toContain('aria-label="Measured throughput"')
    expect(markup).toContain('<polyline')
    expect(markup).toContain('viewBox="0 0 320 74"')
  })
})
