import { FormEvent, useEffect, useMemo, useState } from 'react'
import { api } from '../api/client'
import { Empty, Metric, compact, ms } from '../components/Metric'
import { useLab } from '../hooks/useLab'
import type { WorkloadConfig } from '../domain'
import { TimeControls, TimeSeriesChart } from '../visualization/Primitives'
import { BudgetBars, HotKeyBars, LatencyHeatmap, WorkerStateMatrix } from '../visualization/EvidenceViews'
import { palette, phaseBands, resolveTimeInterval, timeBounds, workloadSamples, workloadSeries, type TimeInterval } from '../visualization/model'

export function WorkloadPage() {
  const lab = useLab()
  const { activeSandboxId, presets, workloads, refreshLive, reportError } = lab
  const [presetID, setPresetID] = useState('flash-sale')
  const [config, setConfig] = useState<WorkloadConfig>()
  const [mixText, setMixText] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    const preset = presets.find((item) => item.id === presetID) ?? presets[0]
    if (!preset) return
    const next = structuredClone(preset.config)
    next.sandboxId = activeSandboxId
    setConfig(next)
    setMixText(JSON.stringify(next.operationMix, null, 2))
  }, [activeSandboxId, presetID, presets])
  const active = useMemo(() => workloads.find((run) => ['warming_up', 'measuring', 'cooling_down', 'cancelling'].includes(run.status)), [workloads])
  const displayedRun = active ?? workloads[0]
  const bounds = timeBounds(displayedRun?.samples, (sample) => sample.sampledAt)
  const interval = resolveTimeInterval(lab.timeRange, bounds)
  if (!activeSandboxId) return <Empty>Select a seeded sandbox before generating traffic.</Empty>
  if (!config) return <div className="skeleton page-skeleton" />

  const update = <K extends keyof WorkloadConfig>(key: K, value: WorkloadConfig[K]) => setConfig((current) => current ? { ...current, [key]: value } : current)
  async function start(event: FormEvent) {
    event.preventDefault(); setBusy(true)
    try {
      if (!config) return
      const operationMix = JSON.parse(mixText) as Record<string, number>
      await api.startWorkload({ ...config, sandboxId: activeSandboxId, operationMix })
      await refreshLive()
    } catch (reason) { reportError(reason) } finally { setBusy(false) }
  }
  async function cancel() { if (!active) return; try { await api.cancelWorkload(active.id); await refreshLive() } catch (reason) { reportError(reason) } }

  return <div className="page-stack">
    <section className="page-heading"><div><p className="kicker">Bounded pressure</p><h1>Workload Studio</h1><p>Start with a production-shaped preset, then customize concurrency, skew, isolation, retry policy, traffic rate, and safety budgets.</p></div>{active && <button className="danger emergency-inline" onClick={cancel}>Cancel workload</button>}</section>
    <TimeControls range={lab.timeRange} setRange={lab.setTimeRange} bounds={bounds} selectedTimestamp={lab.selectedTimestamp} clearSelection={() => lab.setSelectedTimestamp(undefined)} />
    <section className="split-grid workload-layout">
      <form className="panel form-panel" onSubmit={start}>
        <header className="panel-title"><div><p className="kicker">Configuration</p><h2>Traffic and safety envelope</h2></div></header>
        <label>Preset<select value={presetID} onChange={(event) => setPresetID(event.target.value)}>{presets.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
        <p className="muted">{presets.find((item) => item.id === presetID)?.description}</p>
        <div className="form-row three"><label>Workers<input type="number" min="1" value={config.workers} onChange={(event) => update('workers', Number(event.target.value))} /></label><label>Pool size<input type="number" min="1" value={config.connectionPoolSize} onChange={(event) => update('connectionPoolSize', Number(event.target.value))} /></label><label>Target ops/s<input type="number" min="0" value={config.targetOperationsPerSecond} onChange={(event) => update('targetOperationsPerSecond', Number(event.target.value))} /></label></div>
        <div className="form-row three"><label>Warm-up (s)<input type="number" min="0" value={config.warmupSeconds} onChange={(event) => update('warmupSeconds', Number(event.target.value))} /></label><label>Measure (s)<input type="number" min="1" value={config.measurementSeconds} onChange={(event) => update('measurementSeconds', Number(event.target.value))} /></label><label>Cool-down (s)<input type="number" min="0" value={config.cooldownSeconds} onChange={(event) => update('cooldownSeconds', Number(event.target.value))} /></label></div>
        <div className="form-row three"><label>Isolation<select value={config.isolation} onChange={(event) => update('isolation', event.target.value)}><option>read committed</option><option>repeatable read</option><option>serializable</option></select></label><label>Hot key ratio<input type="number" min="0" max="1" step="0.05" value={config.hotKeyRatio} onChange={(event) => update('hotKeyRatio', Number(event.target.value))} /></label><label>Hot tenant ratio<input type="number" min="0" max="1" step="0.05" value={config.hotTenantRatio} onChange={(event) => update('hotTenantRatio', Number(event.target.value))} /></label></div>
        <div className="form-row three"><label>Distribution<select value={config.distribution} onChange={(event) => update('distribution', event.target.value)}><option value="uniform">uniform</option><option value="zipf_like">Zipf-like</option></select></label><label>Payload bytes<input type="number" min="0" max="1048576" value={config.payloadBytes} onChange={(event) => update('payloadBytes', Number(event.target.value))} /></label><label>Think time ms<input type="number" min="0" value={config.thinkTimeMs} onChange={(event) => update('thinkTimeMs', Number(event.target.value))} /></label></div>
        <div className="form-row two"><label>Seed<input type="number" value={config.seed} onChange={(event) => update('seed', Number(event.target.value))} /></label><label>Statements per transaction<input type="number" min="1" max="100" value={config.transactionBatchSize} onChange={(event) => update('transactionBatchSize', Number(event.target.value))} /></label></div>
        <label>Operation mix (%)<textarea className="code-input short" value={mixText} onChange={(event) => setMixText(event.target.value)} spellCheck={false} /></label>
        {mixText.includes('custom_sandbox_query') && <label>Custom bounded SELECT<textarea className="code-input short" value={config.customSql ?? ''} onChange={(event) => update('customSql', event.target.value)} spellCheck={false} placeholder="select status, count(*) from orders group by status" /></label>}
        <details><summary>Retry, timeout, and budget limits</summary><div className="form-row three"><label>Statement ms<input type="number" value={config.statementTimeoutMs} onChange={(event) => update('statementTimeoutMs', Number(event.target.value))} /></label><label>Lock ms<input type="number" value={config.lockTimeoutMs} onChange={(event) => update('lockTimeoutMs', Number(event.target.value))} /></label><label>Retries<input type="number" value={config.retryCount} onChange={(event) => update('retryCount', Number(event.target.value))} /></label></div><div className="form-row three"><label>Retry backoff ms<input type="number" value={config.retryBackoffMs} onChange={(event) => update('retryBackoffMs', Number(event.target.value))} /></label><label>Error threshold<input type="number" value={config.errorThreshold} onChange={(event) => update('errorThreshold', Number(event.target.value))} /></label><label>Latency threshold ms<input type="number" value={config.latencyThresholdMs} onChange={(event) => update('latencyThresholdMs', Number(event.target.value))} /></label></div><div className="form-row four"><label>Max operations<input type="number" value={config.budgets.maxOperations} onChange={(event) => update('budgets', { ...config.budgets, maxOperations: Number(event.target.value) })} /></label><label>Max rows<input type="number" value={config.budgets.maxRows} onChange={(event) => update('budgets', { ...config.budgets, maxRows: Number(event.target.value) })} /></label><label>Max WAL bytes<input type="number" value={config.budgets.maxWalBytes} onChange={(event) => update('budgets', { ...config.budgets, maxWalBytes: Number(event.target.value) })} /></label><label>Max temp bytes<input type="number" value={config.budgets.maxTempBytes} onChange={(event) => update('budgets', { ...config.budgets, maxTempBytes: Number(event.target.value) })} /></label></div></details>
        <label className="check"><input type="checkbox" checked={config.heavy} onChange={(event) => { update('heavy', event.target.checked); update('confirmHeavy', false) }} /> Heavy mode (never default)</label>
        {config.heavy && <label className="check warning"><input type="checkbox" checked={config.confirmHeavy} onChange={(event) => update('confirmHeavy', event.target.checked)} /> Confirm {config.workers} workers for {config.warmupSeconds + config.measurementSeconds + config.cooldownSeconds}s, max {compact.format(config.budgets.maxOperations)} operations, {compact.format(config.budgets.maxRows)} rows, {compact.format(config.budgets.maxWalBytes)} WAL bytes, and {compact.format(config.budgets.maxTempBytes)} temp bytes.</label>}
        <button className="primary" disabled={busy || Boolean(active) || (config.heavy && !config.confirmHeavy)}>{busy ? 'Starting…' : active ? 'A workload is already active' : 'Start bounded workload'}</button>
      </form>
      <div className="page-stack">
        <section className="panel compact-panel"><header className="panel-title"><div><p className="kicker">Live result</p><h2>{active?.preset ?? workloads[0]?.preset ?? 'No run selected'}</h2></div>{active && <span className={`pill ${active.status}`}>{active.phase}</span>}</header>{displayedRun ? <WorkloadEvidence run={displayedRun} interval={interval} selectedTimestamp={lab.selectedTimestamp} onSelect={lab.setSelectedTimestamp} /> : <Empty>Start a workload to populate measured evidence.</Empty>}</section>
        <section className="panel table-panel"><header className="panel-title"><div><p className="kicker">Recent runs</p><h2>Durable workload history</h2></div></header><div className="table-scroll"><table><thead><tr><th>Run</th><th>Status</th><th>Attempts</th><th>p95</th><th>WAL delta</th><th>Safety</th></tr></thead><tbody>{workloads.slice(0, 20).map((run) => <tr key={run.id}><td><code>{run.id.slice(0, 16)}…</code></td><td><span className={`pill ${run.status}`}>{run.status}</span></td><td>{compact.format(run.attempted)}</td><td>{ms(run.latency.p95Ms)}</td><td>{compact.format(run.experimentDelta?.walBytes ?? 0)}</td><td>{run.safetyLimit ?? '—'}</td></tr>)}</tbody></table></div></section>
      </div>
    </section>
  </div>
}

function WorkloadEvidence({ run, interval, selectedTimestamp, onSelect }: { run: import('../domain').WorkloadRun; interval?: TimeInterval; selectedTimestamp?: string; onSelect: (timestamp?: string) => void }) {
  const samples = workloadSamples(run, interval)
  const series = workloadSeries(run, interval)
  const succeeded = samples.reduce((total, sample) => total + (sample.succeededDelta ?? 0), 0)
  return <>
    <div className="metric-grid four"><Metric label="Selected successes" value={compact.format(succeeded)} hint="visible samples" /><Metric label="Run p50 / p95" value={`${ms(run.latency.p50Ms)} / ${ms(run.latency.p95Ms)}`} /><Metric label="Run p99 / max" value={`${ms(run.latency.p99Ms)} / ${ms(run.latency.maxMs)}`} /><Metric label="Run acquire p95" value={ms(run.connectionAcquireLatency?.p95Ms)} /></div>
    <TimeSeriesChart data={series} phases={phaseBands(samples)} selectedTimestamp={selectedTimestamp} onSelect={onSelect} height={210} series={[{ key: 'throughput', label: 'Succeeded/s', color: palette.mint, kind: 'area' }, { key: 'errors', label: 'Failed/s', color: palette.red, kind: 'bar' }, { key: 'p95', label: 'p95 ms', color: palette.amber, axis: 'right' }]} />
    <div className="sub-evidence-grid"><div><p className="kicker">Latency distribution</p><LatencyHeatmap run={run} samples={samples} /></div><div><p className="kicker">Worker states</p><WorkerStateMatrix run={run} samples={samples} /></div><div><p className="kicker">Safety budgets · full run</p><BudgetBars run={run} /></div><div><p className="kicker">Hot targets</p><HotKeyBars run={run} samples={samples} /></div></div>
    <div className="metric-grid four"><Metric label="Retried" value={run.retried} /><Metric label="Timed out" value={run.timedOut} /><Metric label="WAL delta" value={compact.format(run.experimentDelta?.walBytes ?? 0)} /><Metric label="Temp delta" value={compact.format(run.experimentDelta?.tempBytes ?? 0)} /></div>
    {Object.keys(run.sqlstates ?? {}).length > 0 && <div className="notice"><strong>SQLSTATE counts</strong><code>{JSON.stringify(run.sqlstates)}</code></div>}
    {run.cleanupResult && <p className="success-text">{run.cleanupResult}</p>}
  </>
}
