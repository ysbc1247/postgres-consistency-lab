import { FormEvent, ReactNode, useEffect, useRef, useState } from 'react'
import { Area, Bar, CartesianGrid, ComposedChart, Legend, Line, ReferenceArea, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { PhaseRange } from '../domain'
import { palette, validateCustomRange, type SeriesPoint, type TimeBounds, type TimeRange } from './model'

export interface ChartSeries {
  key: string
  label: string
  color: string
  kind?: 'line' | 'area' | 'bar'
  axis?: 'left' | 'right'
  unit?: string
}

export function EvidencePanel({ eyebrow, title, description, badge, children, className = '' }: {
  eyebrow: string; title: string; description?: string; badge?: ReactNode; children: ReactNode; className?: string
}) {
  return <section className={`panel evidence-panel ${className}`}>
    <header className="panel-title"><div><p className="kicker">{eyebrow}</p><h2>{title}</h2>{description && <p className="panel-description">{description}</p>}</div>{badge}</header>
    {children}
  </section>
}

export function TimeSeriesChart({ data, series, phases = [], selectedTimestamp, onSelect, height = 250, empty = 'Waiting for retained samples.', syncId = 'lab-time' }: {
  data: SeriesPoint[]; series: ChartSeries[]; phases?: PhaseRange[]; selectedTimestamp?: string; onSelect?: (timestamp?: string) => void
  height?: number; empty?: string; syncId?: string
}) {
  if (!data.length) return <div className="chart-empty" role="status">{empty}</div>
  const formatter = (timestamp: number) => new Date(timestamp).toLocaleTimeString([], { minute: '2-digit', second: '2-digit' })
  const axisIDs = new Set(series.map((item) => item.axis ?? 'left'))
  return <div className="chart-frame" style={{ height }} role="img" aria-label={`${series.map((item) => item.label).join(', ')} over time`}>
    <ResponsiveContainer width="100%" height="100%">
      <ComposedChart data={data} syncId={syncId} margin={{ top: 8, right: axisIDs.has('right') ? 18 : 4, bottom: 4, left: 0 }} onClick={(state) => onSelect?.(typeof state?.activeLabel === 'number' ? new Date(state.activeLabel).toISOString() : undefined)}>
        <CartesianGrid stroke={palette.grid} strokeDasharray="2 4" vertical={false} />
        <XAxis dataKey="timestamp" type="number" domain={['dataMin', 'dataMax']} tickFormatter={formatter} stroke={palette.slate} fontSize={9} tickLine={false} />
        <YAxis yAxisId="left" width={44} stroke={palette.slate} fontSize={9} tickLine={false} axisLine={false} />
        {axisIDs.has('right') && <YAxis yAxisId="right" orientation="right" width={44} stroke={palette.slate} fontSize={9} tickLine={false} axisLine={false} />}
        <Tooltip labelFormatter={(value) => formatter(Number(value))} contentStyle={{ background: '#101713', border: '1px solid #344039', borderRadius: 8, fontSize: 11 }} />
        <Legend iconType="plainline" wrapperStyle={{ fontSize: 10 }} />
        {phases.map((phase) => <ReferenceArea key={phase.id} x1={Date.parse(phase.startedAt)} x2={Date.parse(phase.finishedAt)} yAxisId="left" fill={phaseColor(phase.kind)} fillOpacity={0.065} ifOverflow="extendDomain" />)}
        {selectedTimestamp && <ReferenceLine x={Date.parse(selectedTimestamp)} yAxisId="left" stroke={palette.amber} strokeDasharray="3 3" />}
        {series.map((item) => item.kind === 'bar'
          ? <Bar key={item.key} dataKey={item.key} name={item.label} yAxisId={item.axis ?? 'left'} fill={item.color} fillOpacity={0.72} isAnimationActive={false} maxBarSize={12} />
          : item.kind === 'area'
            ? <Area key={item.key} type="monotone" dataKey={item.key} name={item.label} yAxisId={item.axis ?? 'left'} stroke={item.color} fill={item.color} fillOpacity={0.12} strokeWidth={1.5} isAnimationActive={false} connectNulls={false} />
            : <Line key={item.key} type="monotone" dataKey={item.key} name={item.label} yAxisId={item.axis ?? 'left'} stroke={item.color} strokeWidth={1.7} dot={false} activeDot={{ r: 3 }} isAnimationActive={false} connectNulls={false} />)}
      </ComposedChart>
    </ResponsiveContainer>
  </div>
}

export function TimeControls({ paused, setPaused, range, setRange, bounds, selectedTimestamp, clearSelection }: {
  paused?: boolean; setPaused?: (value: boolean) => void; range: TimeRange; setRange: (value: TimeRange) => void
  bounds?: TimeBounds; selectedTimestamp?: string; clearSelection: () => void
}) {
  const defaults = customFields(range, bounds)
  const [error, setError] = useState('')
  const detailsRef = useRef<HTMLDetailsElement>(null)
  const fromInputRef = useRef<HTMLInputElement>(null)
  const toInputRef = useRef<HTMLInputElement>(null)
  const customFrom = range.kind === 'custom' ? range.from : ''
  const customTo = range.kind === 'custom' ? range.to : ''
  useEffect(() => {
    if (range.kind === 'custom' && detailsRef.current) detailsRef.current.open = true
  }, [])
  useEffect(() => {
    setError('')
    if (range.kind === 'custom') {
      setCustomFields(fromInputRef.current, toInputRef.current, { from: toLocalInput(range.from), to: toLocalInput(range.to) })
    }
  }, [range.kind, range.kind === 'relative' ? range.seconds : 0, customFrom, customTo])
  function applyCustom(event: FormEvent) {
    event.preventDefault()
    const start = fromLocalInput(fromInputRef.current?.value ?? '')
    const end = fromLocalInput(toInputRef.current?.value ?? '')
    const nextError = validateCustomRange(start, end, bounds)
    setError(nextError)
    if (!nextError) setRange({ kind: 'custom', from: start, to: end })
  }
  const preset = range.kind === 'relative' ? range.seconds : range.kind
  return <div className="time-controls" aria-label="Shared visualization time controls">
    <div className="time-control-main">
      {setPaused && <button className={paused ? 'primary small' : 'secondary small'} onClick={() => setPaused(!paused)}>{paused ? 'Resume capture' : 'Pause capture'}</button>}
      <div className="time-presets" role="group" aria-label="Recent evidence range">
        {[60, 300, 900].map((seconds) => <button key={seconds} className={preset === seconds ? 'active' : ''} aria-pressed={preset === seconds} onClick={() => setRange({ kind: 'relative', seconds })}>{seconds === 60 ? '1m' : `${seconds / 60}m`}</button>)}
        <button className={preset === 'all' ? 'active' : ''} aria-pressed={preset === 'all'} onClick={() => setRange({ kind: 'all' })}>All</button>
      </div>
      <span className="range-readout">{rangeLabel(range)}</span>
      <span className="cursor-readout">Cursor {selectedTimestamp ? new Date(selectedTimestamp).toLocaleString() : range.kind === 'custom' ? 'latest in range' : 'live edge'}</span>
      {selectedTimestamp && <button className="secondary small" onClick={clearSelection}>Clear cursor</button>}
    </div>
    <details ref={detailsRef} className="custom-range" onToggle={(event) => {
      if (!event.currentTarget.open || range.kind === 'custom') return
      const next = customFields(range, bounds)
      setCustomFields(fromInputRef.current, toInputRef.current, next)
      setError('')
    }}>
      <summary>Custom range</summary>
      <form onSubmit={applyCustom}>
        <label><span>From</span><input ref={fromInputRef} aria-label="Range start" type="datetime-local" step="1" defaultValue={defaults.from} /></label>
        <span className="range-arrow" aria-hidden="true">→</span>
        <label><span>To</span><input ref={toInputRef} aria-label="Range end" type="datetime-local" step="1" defaultValue={defaults.to} /></label>
        <button className="primary small" type="submit" disabled={!bounds}>Apply range</button>
      </form>
      <div className="range-help">{bounds ? `Retained ${formatRange(bounds.from, bounds.to)}` : 'Waiting for timestamped evidence.'}</div>
      {error && <div className="inline-error" role="alert">{error}</div>}
    </details>
  </div>
}

export function MissingEvidence({ children }: { children: ReactNode }) {
  return <div className="missing-evidence"><span aria-hidden="true">◇</span><div><strong>Evidence unavailable</strong><p>{children}</p></div></div>
}

function phaseColor(kind: string) {
  if (kind === 'warmup' || kind === 'setup') return palette.slate
  if (kind === 'recovery') return palette.violet
  return palette.mint
}

function customFields(range: TimeRange, bounds?: TimeBounds) {
  if (range.kind === 'custom') return { from: toLocalInput(range.from), to: toLocalInput(range.to) }
  return { from: toLocalInput(bounds?.from ?? ''), to: toLocalInput(bounds?.to ?? '') }
}

function setCustomFields(from: HTMLInputElement | null, to: HTMLInputElement | null, values: { from: string; to: string }) {
  if (from) from.value = values.from
  if (to) to.value = values.to
}

function toLocalInput(value: string) {
  const timestamp = Date.parse(value)
  if (!Number.isFinite(timestamp)) return ''
  const local = new Date(timestamp - new Date(timestamp).getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, 19)
}

function fromLocalInput(value: string) {
  const timestamp = new Date(value).getTime()
  return Number.isFinite(timestamp) ? new Date(timestamp).toISOString() : ''
}

function rangeLabel(range: TimeRange) {
  if (range.kind === 'relative') return `Recent ${range.seconds / 60}m`
  if (range.kind === 'all') return 'All retained evidence'
  return formatRange(range.from, range.to)
}

function formatRange(from: string, to: string) {
  const format = (value: string) => new Date(value).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' })
  return `${format(from)} – ${format(to)}`
}
