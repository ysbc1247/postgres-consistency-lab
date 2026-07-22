import { ReactNode } from 'react'
import { Area, Bar, CartesianGrid, ComposedChart, Legend, Line, ReferenceArea, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { PhaseRange } from '../domain'
import { palette, type SeriesPoint } from './model'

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

export function TimeControls({ paused, setPaused, windowSeconds, setWindowSeconds, selectedTimestamp, clearSelection }: {
  paused: boolean; setPaused: (value: boolean) => void; windowSeconds: number; setWindowSeconds: (value: number) => void
  selectedTimestamp?: string; clearSelection: () => void
}) {
  return <div className="time-controls" aria-label="Shared visualization time controls">
    <button className={paused ? 'primary small' : 'secondary small'} onClick={() => setPaused(!paused)}>{paused ? 'Resume live' : 'Pause live'}</button>
    <label><span>Window</span><select value={windowSeconds} onChange={(event) => setWindowSeconds(Number(event.target.value))}><option value={30}>30 seconds</option><option value={60}>1 minute</option><option value={300}>5 minutes</option><option value={0}>Full retained</option></select></label>
    <span className="cursor-readout">Cursor {selectedTimestamp ? new Date(selectedTimestamp).toLocaleTimeString() : 'live edge'}</span>
    {selectedTimestamp && <button className="secondary small" onClick={clearSelection}>Clear cursor</button>}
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
