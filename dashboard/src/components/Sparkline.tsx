export function Sparkline({ values, label, color = '#6ee7a1' }: { values: number[]; label: string; color?: string }) {
  const width = 320
  const height = 74
  const safe = values.length > 1 ? values : [0, values[0] ?? 0]
  const min = Math.min(...safe)
  const max = Math.max(...safe)
  const span = Math.max(max - min, 1)
  const points = safe.map((value, index) => `${(index / (safe.length - 1)) * width},${height - ((value - min) / span) * (height - 8) - 4}`).join(' ')
  return (
    <svg className="sparkline" viewBox={`0 0 ${width} ${height}`} role="img" aria-label={label} preserveAspectRatio="none">
      <line x1="0" y1={height - 1} x2={width} y2={height - 1} className="chart-axis" />
      <polyline points={points} fill="none" stroke={color} strokeWidth="2.4" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}
