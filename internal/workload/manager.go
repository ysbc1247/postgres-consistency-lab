package workload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/monitoring"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

var (
	ErrNotFound          = errors.New("workload not found")
	ErrInvalidConfig     = errors.New("invalid workload configuration")
	ErrLimit             = errors.New("workload safety limit reached")
	ErrEmergencyStopping = errors.New("emergency stop is in progress")
)

type Budgets struct {
	MaxOperations int64 `json:"maxOperations"`
	MaxWALBytes   int64 `json:"maxWalBytes"`
	MaxTempBytes  int64 `json:"maxTempBytes"`
	MaxRows       int64 `json:"maxRows"`
}

type Config struct {
	SandboxID              string         `json:"sandboxId"`
	Preset                 string         `json:"preset,omitempty"`
	WarmupSeconds          int            `json:"warmupSeconds"`
	MeasurementSeconds     int            `json:"measurementSeconds"`
	CooldownSeconds        int            `json:"cooldownSeconds"`
	Workers                int            `json:"workers"`
	TargetOperationsPerSec int            `json:"targetOperationsPerSecond"`
	ConnectionPoolSize     int            `json:"connectionPoolSize"`
	Seed                   int64          `json:"seed"`
	Isolation              string         `json:"isolation"`
	TransactionBatchSize   int            `json:"transactionBatchSize"`
	OperationMix           map[string]int `json:"operationMix"`
	CustomSQL              string         `json:"customSql,omitempty"`
	HotKeyRatio            float64        `json:"hotKeyRatio"`
	HotTenantRatio         float64        `json:"hotTenantRatio"`
	Distribution           string         `json:"distribution"`
	PayloadBytes           int            `json:"payloadBytes"`
	ThinkTimeMS            int            `json:"thinkTimeMs"`
	StatementTimeoutMS     int            `json:"statementTimeoutMs"`
	LockTimeoutMS          int            `json:"lockTimeoutMs"`
	RetryCount             int            `json:"retryCount"`
	RetryBackoffMS         int            `json:"retryBackoffMs"`
	ErrorThreshold         int64          `json:"errorThreshold"`
	LatencyThresholdMS     int            `json:"latencyThresholdMs"`
	Budgets                Budgets        `json:"budgets"`
	Heavy                  bool           `json:"heavy"`
	ConfirmHeavy           bool           `json:"confirmHeavy"`
}

type Preset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Config      Config `json:"config"`
}

type LatencySummary struct {
	P50MS float64 `json:"p50Ms"`
	P95MS float64 `json:"p95Ms"`
	P99MS float64 `json:"p99Ms"`
	MaxMS float64 `json:"maxMs"`
}

type HistogramBucket struct {
	UpperMS float64 `json:"upperMs"`
	Count   int64   `json:"count"`
}

type HotKeyCount struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

type Sample struct {
	ID               int64               `json:"id,omitempty"`
	WorkloadID       string              `json:"workloadId"`
	Phase            string              `json:"phase"`
	SampledAt        time.Time           `json:"sampledAt"`
	Attempted        int64               `json:"attempted"`
	Succeeded        int64               `json:"succeeded"`
	Failed           int64               `json:"failed"`
	Retried          int64               `json:"retried"`
	TimedOut         int64               `json:"timedOut"`
	ActiveWorkers    int                 `json:"activeWorkers"`
	Latency          LatencySummary      `json:"latency"`
	Database         monitoring.Counters `json:"database"`
	DatabaseDelta    monitoring.Counters `json:"databaseDelta"`
	AttemptedDelta   int64               `json:"attemptedDelta"`
	SucceededDelta   int64               `json:"succeededDelta"`
	FailedDelta      int64               `json:"failedDelta"`
	RetriedDelta     int64               `json:"retriedDelta"`
	TimedOutDelta    int64               `json:"timedOutDelta"`
	CommitsDelta     int64               `json:"commitsDelta"`
	RollbacksDelta   int64               `json:"rollbacksDelta"`
	RowsDelta        int64               `json:"rowsDelta"`
	OperationDelta   map[string]int64    `json:"operationDelta"`
	SQLStateDelta    map[string]int64    `json:"sqlstateDelta"`
	WorkerStates     map[string]string   `json:"workerStates"`
	LatencyHistogram []HistogramBucket   `json:"latencyHistogram"`
	HotKeys          []HotKeyCount       `json:"hotKeys"`
	PoolInUse        int                 `json:"poolInUse"`
	PoolWaiting      int                 `json:"poolWaiting"`
}

type Run struct {
	ID                       string              `json:"id"`
	ExperimentID             string              `json:"experimentId"`
	SandboxID                string              `json:"sandboxId"`
	Preset                   string              `json:"preset,omitempty"`
	Config                   Config              `json:"config"`
	Status                   string              `json:"status"`
	Phase                    string              `json:"phase"`
	Attempted                int64               `json:"attempted"`
	Succeeded                int64               `json:"succeeded"`
	Failed                   int64               `json:"failed"`
	Retried                  int64               `json:"retried"`
	TimedOut                 int64               `json:"timedOut"`
	Commits                  int64               `json:"commits"`
	Rollbacks                int64               `json:"rollbacks"`
	RowsAffected             int64               `json:"rowsAffected"`
	ActiveWorkers            int                 `json:"activeWorkers"`
	SQLStates                map[string]int64    `json:"sqlstates"`
	Operations               map[string]int64    `json:"operations"`
	Latency                  LatencySummary      `json:"latency"`
	ConnectionAcquireLatency LatencySummary      `json:"connectionAcquireLatency"`
	Baseline                 monitoring.Counters `json:"baseline"`
	ExperimentDelta          monitoring.Counters `json:"experimentDelta"`
	Recovery                 monitoring.Counters `json:"recovery"`
	SafetyLimit              string              `json:"safetyLimit,omitempty"`
	CancellationReason       string              `json:"cancellationReason,omitempty"`
	CleanupResult            string              `json:"cleanupResult,omitempty"`
	CreatedAt                time.Time           `json:"createdAt"`
	StartedAt                *time.Time          `json:"startedAt,omitempty"`
	FinishedAt               *time.Time          `json:"finishedAt,omitempty"`
	Samples                  []Sample            `json:"samples"`
}

type managedRun struct {
	mu               sync.Mutex
	view             Run
	sandbox          sandbox.Sandbox
	profile          sandbox.Profile
	ctx              context.Context
	cancel           context.CancelFunc
	done             chan struct{}
	latencies        []float64
	acquireLatencies []float64
	sampleLatencies  []float64
	lastDB           monitoring.Counters
	lastAttempted    int64
	lastSucceeded    int64
	lastFailed       int64
	lastRetried      int64
	lastTimedOut     int64
	lastCommits      int64
	lastRollbacks    int64
	lastRows         int64
	lastOperations   map[string]int64
	lastSQLStates    map[string]int64
	cause            string
	safety           string
	workerSeq        atomic.Int64
	telemetryMu      sync.Mutex
	workerStates     map[string]string
	hotKeys          map[string]int64
	poolInUse        atomic.Int64
	poolWaiting      atomic.Int64
}

type Manager struct {
	pool       *pgxpool.Pool
	sandboxes  *sandbox.Manager
	control    *control.Store
	monitoring *monitoring.Service
	mu         sync.RWMutex
	runs       map[string]*managedRun
	stopping   bool
}

func NewManager(pool *pgxpool.Pool, sandboxes *sandbox.Manager, store *control.Store, observations *monitoring.Service) *Manager {
	return &Manager{pool: pool, sandboxes: sandboxes, control: store, monitoring: observations, runs: make(map[string]*managedRun)}
}

func Presets() []Preset {
	base := Config{
		WarmupSeconds: 1, MeasurementSeconds: 8, CooldownSeconds: 1,
		Workers: 4, ConnectionPoolSize: 4, Seed: 42, Isolation: "read committed",
		TransactionBatchSize: 1, Distribution: "uniform", StatementTimeoutMS: 2_000,
		LockTimeoutMS: 500, RetryCount: 2, RetryBackoffMS: 20, ErrorThreshold: 100,
		LatencyThresholdMS: 2_000, Budgets: Budgets{MaxOperations: 20_000, MaxWALBytes: 128 << 20, MaxTempBytes: 64 << 20, MaxRows: 50_000},
	}
	makePreset := func(id, name, description string, mix map[string]int, mutate func(*Config)) Preset {
		config := base
		config.Preset = id
		config.OperationMix = mix
		if mutate != nil {
			mutate(&config)
		}
		return Preset{ID: id, Name: name, Description: description, Config: config}
	}
	return []Preset{
		makePreset("steady-traffic", "Steady traffic", "Read-heavy product, order, and session traffic with bounded background writes.", map[string]int{"product_point_read": 45, "recent_orders": 25, "activity_update": 15, "queue_claim_complete": 10, "outbox_publish": 5}, nil),
		makePreset("peak-hour", "Peak hour", "Higher recent-order and checkout activity with moderate tenant skew.", map[string]int{"product_point_read": 25, "recent_orders": 30, "inventory_reservation": 20, "order_create": 15, "payment_callback": 10}, func(config *Config) { config.HotTenantRatio = .5 }),
		makePreset("flash-sale", "Flash sale", "Write-heavy contention on a deliberately tiny hot inventory set.", map[string]int{"hot_inventory_update": 60, "inventory_reservation": 30, "idempotency_acquire": 10}, func(config *Config) { config.HotKeyRatio = .9; config.Distribution = "zipf_like" }),
		makePreset("hot-tenant", "Hot tenant", "One tenant dominates product reads, order lists, and inventory writes.", map[string]int{"product_point_read": 35, "recent_orders": 35, "hot_inventory_update": 30}, func(config *Config) { config.HotTenantRatio = .9 }),
		makePreset("hot-product", "Hot product", "One product dominates reads and version updates.", map[string]int{"product_point_read": 40, "hot_inventory_update": 60}, func(config *Config) { config.HotKeyRatio = .95 }),
		makePreset("queue-burst", "Queue burst", "Concurrent SKIP LOCKED claim and completion plus outbox publishing.", map[string]int{"queue_claim_complete": 80, "outbox_publish": 20}, nil),
		makePreset("reporting-vs-oltp", "Reporting versus OLTP", "Historical aggregation competes with point reads and inventory writes.", map[string]int{"historical_scan": 35, "analytical_aggregation": 25, "product_point_read": 25, "hot_inventory_update": 15}, nil),
		makePreset("index-build-under-load", "Index build under load", "Steady reads and writes suitable for a concurrent index-build comparison.", map[string]int{"recent_orders": 40, "product_point_read": 30, "activity_update": 30}, nil),
		makePreset("function-regression", "Function regression", "Inventory function calls compete with equivalent direct updates.", map[string]int{"inventory_reservation": 50, "hot_inventory_update": 50}, nil),
		makePreset("connection-saturation", "Connection saturation", "Many short transactions expose acquisition and session pressure.", map[string]int{"product_point_read": 100}, func(config *Config) { config.Workers = 8; config.ConnectionPoolSize = 8 }),
		makePreset("wal-heavy-writes", "WAL-heavy writes", "Sustained inventory and activity updates generate measurable WAL deltas.", map[string]int{"hot_inventory_update": 60, "activity_update": 40}, nil),
		makePreset("large-sort-hash", "Large sort or hash", "Historical and analytical queries can create temporary-file activity under local work_mem.", map[string]int{"large_sort": 60, "analytical_aggregation": 40}, nil),
	}
}

func (manager *Manager) Start(ctx context.Context, config Config) (Run, error) {
	if err := manager.sandboxes.VerifyLab(ctx); err != nil {
		return Run{}, err
	}
	sbx, err := manager.sandboxes.Get(ctx, config.SandboxID)
	if err != nil {
		return Run{}, err
	}
	profile, ok := sandbox.LookupProfile(sbx.Profile)
	if !ok {
		return Run{}, sandbox.ErrUnknownProfile
	}
	if err := validateConfig(config, profile); err != nil {
		return Run{}, err
	}
	manager.mu.Lock()
	if manager.stopping {
		manager.mu.Unlock()
		return Run{}, ErrEmergencyStopping
	}
	for _, existing := range manager.runs {
		existing.mu.Lock()
		active := existing.view.SandboxID == config.SandboxID && activeStatus(existing.view.Status)
		existing.mu.Unlock()
		if active {
			manager.mu.Unlock()
			return Run{}, errors.New("sandbox already has an active workload")
		}
	}
	manager.mu.Unlock()

	workloadID, err := control.NewID("wrk")
	if err != nil {
		return Run{}, err
	}
	configuration, _ := json.Marshal(config)
	experiment, err := manager.control.CreateExperiment(ctx, control.Experiment{
		SandboxID: config.SandboxID, Type: "workload", Name: workloadName(config),
		DefinitionID: config.Preset, Configuration: configuration, Status: "created",
	})
	if err != nil {
		return Run{}, err
	}
	baseline, err := manager.monitoring.CaptureCounters(ctx)
	if err != nil {
		return Run{}, err
	}
	runCtx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	phase, status := initialPhase(config)
	view := Run{
		ID: workloadID, ExperimentID: experiment.ID, SandboxID: config.SandboxID, Preset: config.Preset,
		Config: config, Status: status, Phase: phase, SQLStates: make(map[string]int64), Operations: make(map[string]int64),
		Baseline: baseline, CreatedAt: now, StartedAt: &now, Samples: make([]Sample, 0),
	}
	managed := &managedRun{
		view: view, sandbox: sbx, profile: profile, ctx: runCtx, cancel: cancel, done: make(chan struct{}),
		latencies: make([]float64, 0, minInt64(config.Budgets.MaxOperations, 50_000)), lastDB: baseline,
		acquireLatencies: make([]float64, 0, minInt64(config.Budgets.MaxOperations, 50_000)),
		sampleLatencies:  make([]float64, 0, 1_024), lastOperations: make(map[string]int64), lastSQLStates: make(map[string]int64),
		workerStates: make(map[string]string, config.Workers), hotKeys: make(map[string]int64),
	}
	_, err = manager.pool.Exec(ctx, `
		insert into lab_control.workload_runs (
			workload_id, experiment_id, sandbox_id, preset, configuration, status, created_at, started_at
		) values ($1, $2, $3, nullif($4, ''), $5, $6, $7, $7)
	`, workloadID, experiment.ID, config.SandboxID, config.Preset, configuration, status, now)
	if err != nil {
		cancel()
		return Run{}, fmt.Errorf("register workload: %w", err)
	}
	if err := manager.control.UpdateExperimentStatus(ctx, experiment.ID, "created", "running", "", "", nil, nil); err != nil {
		cancel()
		return Run{}, err
	}
	manager.mu.Lock()
	manager.runs[workloadID] = managed
	manager.mu.Unlock()
	_, _ = manager.control.Publish(ctx, experiment.ID, config.SandboxID, "workload.status.changed", view)
	go manager.run(managed)
	return view, nil
}

func validateConfig(config Config, profile sandbox.Profile) error {
	if config.MeasurementSeconds <= 0 || config.WarmupSeconds < 0 || config.CooldownSeconds < 0 {
		return fmt.Errorf("%w: measurement duration must be positive", ErrInvalidConfig)
	}
	total := config.WarmupSeconds + config.MeasurementSeconds + config.CooldownSeconds
	maxDuration := profile.MaxDurationSecond
	maxWorkers := profile.MaxWorkers
	if config.Heavy {
		if !config.ConfirmHeavy {
			return fmt.Errorf("%w: heavy mode requires explicit confirmation", ErrInvalidConfig)
		}
		maxDuration = 900
		maxWorkers = 64
	}
	if total > maxDuration {
		return fmt.Errorf("%w: duration exceeds %d second limit", ErrInvalidConfig, maxDuration)
	}
	if config.Workers <= 0 || config.Workers > maxWorkers {
		return fmt.Errorf("%w: workers must be between 1 and %d", ErrInvalidConfig, maxWorkers)
	}
	if config.ConnectionPoolSize <= 0 || config.ConnectionPoolSize > config.Workers || config.ConnectionPoolSize > maxWorkers {
		return fmt.Errorf("%w: connection pool must be between 1 and worker count", ErrInvalidConfig)
	}
	if config.TargetOperationsPerSec < 0 || config.TargetOperationsPerSec > 10_000 {
		return fmt.Errorf("%w: target rate must be 0 to 10000", ErrInvalidConfig)
	}
	if config.TransactionBatchSize <= 0 || config.TransactionBatchSize > 100 {
		return fmt.Errorf("%w: transaction batch size must be 1 to 100", ErrInvalidConfig)
	}
	if config.HotKeyRatio < 0 || config.HotKeyRatio > 1 || config.HotTenantRatio < 0 || config.HotTenantRatio > 1 {
		return fmt.Errorf("%w: hot ratios must be between 0 and 1", ErrInvalidConfig)
	}
	if config.PayloadBytes < 0 || config.PayloadBytes > 1<<20 {
		return fmt.Errorf("%w: payload bytes must be between 0 and 1048576", ErrInvalidConfig)
	}
	if config.Distribution != "uniform" && config.Distribution != "zipf_like" {
		return fmt.Errorf("%w: distribution must be uniform or zipf_like", ErrInvalidConfig)
	}
	if _, _, err := isolationLevel(config.Isolation); err != nil {
		return err
	}
	if config.StatementTimeoutMS < 50 || config.StatementTimeoutMS > 30_000 || config.LockTimeoutMS < 10 || config.LockTimeoutMS > config.StatementTimeoutMS {
		return fmt.Errorf("%w: invalid statement or lock timeout", ErrInvalidConfig)
	}
	if config.RetryCount < 0 || config.RetryCount > 10 || config.RetryBackoffMS < 0 || config.RetryBackoffMS > 5_000 {
		return fmt.Errorf("%w: retry policy exceeds bounds", ErrInvalidConfig)
	}
	if config.Budgets.MaxOperations <= 0 || config.Budgets.MaxOperations > 5_000_000 || config.Budgets.MaxWALBytes <= 0 || config.Budgets.MaxTempBytes <= 0 || config.Budgets.MaxRows <= 0 {
		return fmt.Errorf("%w: positive bounded operation, WAL, temp, and row budgets are required", ErrInvalidConfig)
	}
	if len(config.OperationMix) == 0 {
		return fmt.Errorf("%w: operation mix is required", ErrInvalidConfig)
	}
	totalMix := 0
	for operation, percentage := range config.OperationMix {
		if !supportedOperations[operation] || percentage <= 0 {
			return fmt.Errorf("%w: unsupported operation %q", ErrInvalidConfig, operation)
		}
		totalMix += percentage
	}
	if totalMix != 100 {
		return fmt.Errorf("%w: operation percentages must total 100", ErrInvalidConfig)
	}
	if config.OperationMix["custom_sandbox_query"] > 0 {
		if err := validateCustomSQL(config.CustomSQL); err != nil {
			return err
		}
	}
	return nil
}

var supportedOperations = map[string]bool{
	"product_point_read": true, "recent_orders": true, "activity_update": true,
	"inventory_reservation": true, "hot_inventory_update": true, "order_create": true,
	"payment_callback": true, "idempotency_acquire": true, "queue_claim_complete": true,
	"outbox_publish": true, "analytical_aggregation": true, "historical_scan": true, "large_sort": true,
	"custom_sandbox_query": true,
}

func validateCustomSQL(statement string) error {
	trimmed := strings.TrimSpace(statement)
	if trimmed == "" || len(trimmed) > 32<<10 {
		return fmt.Errorf("%w: custom sandbox query must contain 1 to 32768 bytes", ErrInvalidConfig)
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 || strings.ToLower(fields[0]) != "select" || strings.Contains(trimmed, ";") {
		return fmt.Errorf("%w: custom sandbox query must be one SELECT statement", ErrInvalidConfig)
	}
	return nil
}

func (manager *Manager) run(run *managedRun) {
	defer close(run.done)
	total := time.Duration(run.view.Config.WarmupSeconds+run.view.Config.MeasurementSeconds+run.view.Config.CooldownSeconds) * time.Second
	phaseTimer := time.NewTicker(100 * time.Millisecond)
	sampleTicker := time.NewTicker(time.Second)
	defer phaseTimer.Stop()
	defer sampleTicker.Stop()
	deadline := time.NewTimer(total)
	defer deadline.Stop()

	var workers sync.WaitGroup
	connectionSlots := make(chan struct{}, run.view.Config.ConnectionPoolSize)
	for workerID := 0; workerID < run.view.Config.Workers; workerID++ {
		workers.Add(1)
		go func(id int) {
			defer workers.Done()
			manager.worker(run, id, connectionSlots)
		}(workerID)
	}
	started := time.Now()
	finishedNaturally := false
	loop := true
	for loop {
		select {
		case <-run.ctx.Done():
			loop = false
		case <-deadline.C:
			finishedNaturally = true
			run.cancel()
			loop = false
		case <-phaseTimer.C:
			manager.advancePhase(run, time.Since(started))
		case <-sampleTicker.C:
			manager.sample(run)
		}
	}
	workers.Wait()
	manager.sample(run)
	manager.finalize(run, finishedNaturally)
}

func (manager *Manager) worker(run *managedRun, workerID int, connectionSlots chan struct{}) {
	setWorkerState(run, workerID, "starting")
	run.mu.Lock()
	run.view.ActiveWorkers++
	run.mu.Unlock()
	defer func() {
		setWorkerState(run, workerID, "finished")
		run.mu.Lock()
		run.view.ActiveWorkers--
		run.mu.Unlock()
	}()
	random := rand.New(rand.NewSource(run.view.Config.Seed + int64(workerID)*7919))
	var rate <-chan time.Time
	var ticker *time.Ticker
	if run.view.Config.TargetOperationsPerSec > 0 {
		interval := time.Second * time.Duration(run.view.Config.Workers*run.view.Config.TransactionBatchSize) / time.Duration(run.view.Config.TargetOperationsPerSec)
		if interval < time.Millisecond {
			interval = time.Millisecond
		}
		ticker = time.NewTicker(interval)
		defer ticker.Stop()
		rate = ticker.C
	}
	for {
		if rate != nil {
			setWorkerState(run, workerID, "rate_wait")
			select {
			case <-run.ctx.Done():
				return
			case <-rate:
			}
		} else {
			select {
			case <-run.ctx.Done():
				return
			default:
			}
		}
		if manager.budgetExceeded(run) {
			return
		}
		operation := chooseOperation(random, run.view.Config.OperationMix)
		started := time.Now()
		acquireStarted := time.Now()
		setWorkerState(run, workerID, "pool_wait")
		run.poolWaiting.Add(1)
		select {
		case connectionSlots <- struct{}{}:
			run.poolWaiting.Add(-1)
			run.poolInUse.Add(1)
		case <-run.ctx.Done():
			run.poolWaiting.Add(-1)
			return
		}
		setWorkerState(run, workerID, "connection_acquire")
		conn, err := manager.pool.Acquire(run.ctx)
		acquireLatency := float64(time.Since(acquireStarted).Microseconds()) / 1_000
		if err != nil {
			<-connectionSlots
			run.poolInUse.Add(-1)
			manager.recordResult(run, operation, 0, 0, 0, 0, 0, acquireLatency, err)
			continue
		}
		if err = configureWorker(run.ctx, conn, run, workerID); err != nil {
			_ = releaseWorkerConnection(conn)
			<-connectionSlots
			run.poolInUse.Add(-1)
			manager.recordResult(run, operation, 0, 0, 0, 0, 0, acquireLatency, err)
			continue
		}
		setWorkerState(run, workerID, "executing")
		rows, commits, rollbacks, retries, err := manager.performWithRetry(run, conn, random, workerID, operation)
		_ = releaseWorkerConnection(conn)
		<-connectionSlots
		run.poolInUse.Add(-1)
		latency := float64(time.Since(started).Microseconds()) / 1_000
		manager.recordResult(run, operation, rows, commits, rollbacks, retries, latency, acquireLatency, err)
		if run.view.Config.ThinkTimeMS > 0 {
			setWorkerState(run, workerID, "think_time")
			timer := time.NewTimer(time.Duration(run.view.Config.ThinkTimeMS) * time.Millisecond)
			select {
			case <-run.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}
}

func releaseWorkerConnection(conn *pgxpool.Conn) error {
	resetCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := conn.Exec(resetCtx, "reset role; reset all"); err != nil {
		raw := conn.Hijack()
		return errors.Join(err, raw.Close(context.Background()))
	}
	conn.Release()
	return nil
}

func configureWorker(ctx context.Context, conn *pgxpool.Conn, run *managedRun, workerID int) error {
	applicationName := fmt.Sprintf("pcl/workload/%s/%d", run.view.ID, workerID)
	_, err := conn.Exec(ctx, `select set_config('application_name', $1, false),
		set_config('statement_timeout', $2, false), set_config('lock_timeout', $3, false),
		set_config('idle_in_transaction_session_timeout', '15s', false)`, applicationName,
		strconv.Itoa(run.view.Config.StatementTimeoutMS)+"ms", strconv.Itoa(run.view.Config.LockTimeoutMS)+"ms")
	if err != nil {
		return err
	}
	if run.sandbox.RuntimeRole == "" || !strings.HasPrefix(run.sandbox.RuntimeRole, "lab_role_") {
		return errors.New("sandbox runtime role is missing")
	}
	if _, err := conn.Exec(ctx, "set role "+pgx.Identifier{run.sandbox.RuntimeRole}.Sanitize()); err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "set search_path to "+pgx.Identifier{run.sandbox.SchemaName}.Sanitize()+", pg_catalog")
	return err
}

func (manager *Manager) performWithRetry(run *managedRun, conn *pgxpool.Conn, random *rand.Rand, workerID int, operation string) (rows, commits, rollbacks, retries int64, finalErr error) {
	for attempt := 0; attempt <= run.view.Config.RetryCount; attempt++ {
		rows, finalErr = manager.perform(run, conn, random, workerID, operation)
		if finalErr == nil {
			return rows, commits + 1, rollbacks, retries, nil
		}
		rollbacks++
		if attempt == run.view.Config.RetryCount || !retryable(finalErr) {
			return rows, commits, rollbacks, retries, finalErr
		}
		retries++
		setWorkerState(run, workerID, "retry_backoff")
		backoff := time.Duration(run.view.Config.RetryBackoffMS*(attempt+1)) * time.Millisecond
		timer := time.NewTimer(backoff)
		select {
		case <-run.ctx.Done():
			timer.Stop()
			return rows, commits, rollbacks, retries, run.ctx.Err()
		case <-timer.C:
			setWorkerState(run, workerID, "executing")
		}
	}
	return
}

func (manager *Manager) perform(run *managedRun, conn *pgxpool.Conn, random *rand.Rand, workerID int, operation string) (int64, error) {
	_, isolation, _ := isolationLevel(run.view.Config.Isolation)
	options := pgx.TxOptions{IsoLevel: isolation}
	if operation == "custom_sandbox_query" {
		options.AccessMode = pgx.ReadOnly
	}
	tx, err := conn.BeginTx(run.ctx, options)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	var totalRows int64
	for statement := 0; statement < run.view.Config.TransactionBatchSize; statement++ {
		rows, err := executeOperation(run.ctx, tx, run, random, workerID, operation)
		totalRows += rows
		if err != nil {
			return totalRows, err
		}
	}
	if err := tx.Commit(run.ctx); err != nil {
		return totalRows, err
	}
	return totalRows, nil
}

func executeOperation(ctx context.Context, tx pgx.Tx, run *managedRun, random *rand.Rand, workerID int, operation string) (int64, error) {
	profile := run.profile
	tenantID := pickID(random, profile.Tenants, run.view.Config.Distribution)
	if random.Float64() < run.view.Config.HotTenantRatio {
		tenantID = 1
	}
	productID := pickID(random, profile.Products, run.view.Config.Distribution)
	if random.Float64() < run.view.Config.HotKeyRatio {
		productID = 1
	}
	productTenant := ((productID - 1) % profile.Tenants) + 1
	warehouseID := (productID % 4) + 1
	userID := tenantID
	orderID := pickID(random, profile.Orders, run.view.Config.Distribution)
	recordHotTarget(run, operation, tenantID, productTenant, productID)
	unique := run.workerSeq.Add(1)
	switch operation {
	case "product_point_read":
		var price string
		var status string
		err := tx.QueryRow(ctx, `select price::text, status from products where tenant_id = $1 and product_id = $2`, productTenant, productID).Scan(&price, &status)
		return 1, err
	case "recent_orders":
		rows, err := tx.Query(ctx, `select order_id, status, total_amount from orders where tenant_id = $1 order by created_at desc limit 20`, tenantID)
		return consumeRows(rows, err)
	case "activity_update":
		command, err := tx.Exec(ctx, `update users set last_seen_at = clock_timestamp() where user_id = $1`, userID)
		return command.RowsAffected(), err
	case "inventory_reservation":
		var reserved bool
		err := tx.QueryRow(ctx, `select reserve_inventory($1, $2, $3, 1)`, productTenant, productID, warehouseID).Scan(&reserved)
		return boolRows(reserved), err
	case "hot_inventory_update":
		command, err := tx.Exec(ctx, `update inventory set version = version + 1, updated_at = clock_timestamp() where tenant_id = $1 and product_id = $2 and warehouse_id = $3`, productTenant, productID, warehouseID)
		return command.RowsAffected(), err
	case "order_create":
		command, err := tx.Exec(ctx, `insert into orders (tenant_id, user_id, status, currency, total_amount, idempotency_key, created_at, updated_at)
			values ($1, $2, 'pending', 'KRW', 1000, $3, clock_timestamp(), clock_timestamp())`, tenantID, userID, fmt.Sprintf("wrk-%s-%d", run.view.ID, unique))
		return command.RowsAffected(), err
	case "payment_callback":
		command, err := tx.Exec(ctx, `update payments set attempt_count = attempt_count + 1, updated_at = clock_timestamp() where payment_id = $1`, orderID)
		return command.RowsAffected(), err
	case "idempotency_acquire":
		command, err := tx.Exec(ctx, `insert into idempotency_keys (tenant_id, key, operation, request_hash, status, response, expires_at, created_at)
			values ($1, $2, 'workload', md5($2), 'in_progress', jsonb_build_object('padding', repeat('x', $3)), clock_timestamp() + interval '1 hour', clock_timestamp()) on conflict do nothing`, tenantID, fmt.Sprintf("wrk-%s-%d", run.view.ID, unique), run.view.Config.PayloadBytes)
		return command.RowsAffected(), err
	case "queue_claim_complete":
		rows, err := tx.Query(ctx, `select job_id from claim_jobs('outbox', 1, $1)`, fmt.Sprintf("%s-%d", run.view.ID, workerID))
		if err != nil {
			return 0, err
		}
		var jobIDs []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return 0, err
			}
			jobIDs = append(jobIDs, id)
		}
		rows.Close()
		if len(jobIDs) == 0 {
			return 0, rows.Err()
		}
		command, err := tx.Exec(ctx, `update job_queue set status = 'completed', lease_owner = null, lease_expires_at = null where job_id = $1`, jobIDs[0])
		return command.RowsAffected(), err
	case "outbox_publish":
		command, err := tx.Exec(ctx, `with claimed as (
			select event_id from outbox_events where published_at is null order by occurred_at, event_id for update skip locked limit 10
		) update outbox_events e set published_at = clock_timestamp(), attempt_count = attempt_count + 1 from claimed where e.event_id = claimed.event_id`)
		return command.RowsAffected(), err
	case "analytical_aggregation":
		rows, err := tx.Query(ctx, `select status, count(*), sum(total_amount) from orders where tenant_id = $1 group by status`, tenantID)
		return consumeRows(rows, err)
	case "historical_scan":
		var count int64
		err := tx.QueryRow(ctx, `select count(*) from api_requests where created_at >= timestamptz '2025-06-01' and tenant_id = $1`, tenantID).Scan(&count)
		return count, err
	case "large_sort":
		rows, err := tx.Query(ctx, `select route, duration_ms, database_ms from api_requests order by duration_ms desc, created_at desc limit 5000`)
		return consumeRows(rows, err)
	case "custom_sandbox_query":
		rows, err := tx.Query(ctx, run.view.Config.CustomSQL, pgx.QueryExecModeExec)
		return consumeRowsBounded(rows, err, 1_000, 1<<20)
	default:
		return 0, errors.New("unknown workload operation")
	}
}

func pickID(random *rand.Rand, maximum int64, distribution string) int64 {
	if distribution == "zipf_like" {
		// Bias toward low IDs without allocating a shared Zipf source. Cubing a
		// uniform variate is deterministic per worker and produces a pronounced
		// long-tail access shape suitable for local contention experiments.
		value := random.Float64()
		return int64(value*value*value*float64(maximum)) + 1
	}
	return int64(random.Intn(int(maximum))) + 1
}

func consumeRowsBounded(rows pgx.Rows, err error, maxRows, maxBytes int) (int64, error) {
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var count int64
	bytesRead := 0
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return count, err
		}
		encoded, _ := json.Marshal(values)
		count++
		bytesRead += len(encoded)
		if count > int64(maxRows) || bytesRead > maxBytes {
			return count, ErrLimit
		}
	}
	return count, rows.Err()
}

func consumeRows(rows pgx.Rows, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var count int64
	for rows.Next() {
		count++
	}
	return count, rows.Err()
}

func boolRows(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func (manager *Manager) recordResult(run *managedRun, operation string, rows, commits, rollbacks, retries int64, latency, acquireLatency float64, err error) {
	run.mu.Lock()
	defer run.mu.Unlock()
	batchSize := int64(run.view.Config.TransactionBatchSize)
	run.view.Attempted += batchSize
	run.view.Commits += commits
	run.view.Rollbacks += rollbacks
	run.view.Retried += retries * batchSize
	run.view.RowsAffected += rows
	run.view.Operations[operation] += batchSize
	if len(run.latencies) < 50_000 {
		run.latencies = append(run.latencies, latency)
	}
	if len(run.sampleLatencies) < 10_000 {
		run.sampleLatencies = append(run.sampleLatencies, latency)
	}
	if len(run.acquireLatencies) < 50_000 {
		run.acquireLatencies = append(run.acquireLatencies, acquireLatency)
	}
	if err == nil {
		run.view.Succeeded += batchSize
	} else {
		run.view.Failed += batchSize
		state := sqlState(err)
		if state != "" {
			run.view.SQLStates[state] += batchSize
		}
		if errors.Is(err, context.DeadlineExceeded) || state == "57014" {
			run.view.TimedOut += batchSize
		}
		if run.view.Failed >= run.view.Config.ErrorThreshold {
			run.safety = "error_threshold"
			run.cancel()
		}
	}
	run.view.Latency = summarize(run.latencies)
	run.view.ConnectionAcquireLatency = summarize(run.acquireLatencies)
}

func (manager *Manager) recordFailure(run *managedRun, operation string, err error, latency float64) {
	manager.recordResult(run, operation, 0, 0, 0, 0, latency, 0, err)
}

func (manager *Manager) budgetExceeded(run *managedRun) bool {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.view.Attempted >= run.view.Config.Budgets.MaxOperations {
		run.safety = "max_operations"
		run.cancel()
		return true
	}
	if run.view.RowsAffected >= run.view.Config.Budgets.MaxRows {
		run.safety = "max_rows"
		run.cancel()
		return true
	}
	return false
}

func (manager *Manager) sample(run *managedRun) {
	counters, err := manager.monitoring.CaptureCounters(context.Background())
	if err != nil {
		return
	}
	run.mu.Lock()
	delta := monitoring.Delta(run.lastDB, counters)
	sinceBaseline := monitoring.Delta(run.view.Baseline, counters)
	run.lastDB = counters
	intervalLatencies := append([]float64(nil), run.sampleLatencies...)
	run.sampleLatencies = run.sampleLatencies[:0]
	operationDelta := deltaMap(run.lastOperations, run.view.Operations)
	sqlStateDelta := deltaMap(run.lastSQLStates, run.view.SQLStates)
	run.lastOperations = cloneMap(run.view.Operations)
	run.lastSQLStates = cloneMap(run.view.SQLStates)
	sample := Sample{
		WorkloadID: run.view.ID, Phase: run.view.Phase, SampledAt: counters.CollectedAt,
		Attempted: run.view.Attempted, Succeeded: run.view.Succeeded, Failed: run.view.Failed,
		Retried: run.view.Retried, TimedOut: run.view.TimedOut, ActiveWorkers: run.view.ActiveWorkers,
		Latency: run.view.Latency, Database: counters, DatabaseDelta: delta,
		AttemptedDelta: run.view.Attempted - run.lastAttempted, SucceededDelta: run.view.Succeeded - run.lastSucceeded,
		FailedDelta: run.view.Failed - run.lastFailed, RetriedDelta: run.view.Retried - run.lastRetried,
		TimedOutDelta: run.view.TimedOut - run.lastTimedOut, CommitsDelta: run.view.Commits - run.lastCommits,
		RollbacksDelta: run.view.Rollbacks - run.lastRollbacks, RowsDelta: run.view.RowsAffected - run.lastRows,
		OperationDelta: operationDelta, SQLStateDelta: sqlStateDelta, LatencyHistogram: histogram(intervalLatencies),
		WorkerStates: workerStateSnapshot(run), HotKeys: hotKeySnapshot(run, 12),
		PoolInUse: int(run.poolInUse.Load()), PoolWaiting: int(run.poolWaiting.Load()),
	}
	run.lastAttempted, run.lastSucceeded, run.lastFailed = run.view.Attempted, run.view.Succeeded, run.view.Failed
	run.lastRetried, run.lastTimedOut = run.view.Retried, run.view.TimedOut
	run.lastCommits, run.lastRollbacks, run.lastRows = run.view.Commits, run.view.Rollbacks, run.view.RowsAffected
	run.view.Samples = append(run.view.Samples, sample)
	if len(run.view.Samples) > 600 {
		run.view.Samples = append([]Sample(nil), run.view.Samples[len(run.view.Samples)-600:]...)
	}
	if sinceBaseline.WALBytes > run.view.Config.Budgets.MaxWALBytes && run.safety == "" {
		run.safety = "max_wal_bytes"
		run.cancel()
	}
	if sinceBaseline.TempBytes > run.view.Config.Budgets.MaxTempBytes && run.safety == "" {
		run.safety = "max_temp_bytes"
		run.cancel()
	}
	view := cloneRun(run.view)
	run.mu.Unlock()
	metrics, _ := json.Marshal(sample)
	_ = manager.pool.QueryRow(context.Background(), `
		insert into lab_control.workload_metric_samples (workload_id, phase, sampled_at, metrics)
		values ($1, $2, $3, $4) returning sample_id
	`, sample.WorkloadID, sample.Phase, sample.SampledAt, metrics).Scan(&sample.ID)
	_, _ = manager.pool.Exec(context.Background(), `delete from lab_control.workload_metric_samples
		where workload_id = $1 and sample_id not in (
			select sample_id from lab_control.workload_metric_samples where workload_id = $1 order by sample_id desc limit 600
		)`, sample.WorkloadID)
	_, _ = manager.control.Publish(context.Background(), view.ExperimentID, view.SandboxID, "workload.metrics.sampled", sample)
}

func (manager *Manager) advancePhase(run *managedRun, elapsed time.Duration) {
	config := run.view.Config
	warmup := time.Duration(config.WarmupSeconds) * time.Second
	measurement := warmup + time.Duration(config.MeasurementSeconds)*time.Second
	phase, status := "cooldown", "cooling_down"
	if elapsed < warmup {
		phase, status = "warmup", "warming_up"
	} else if elapsed < measurement {
		phase, status = "measurement", "measuring"
	}
	run.mu.Lock()
	if phase == run.view.Phase {
		run.mu.Unlock()
		return
	}
	run.view.Phase, run.view.Status = phase, status
	view := cloneRun(run.view)
	run.mu.Unlock()
	_, _ = manager.pool.Exec(context.Background(), `update lab_control.workload_runs set status = $2 where workload_id = $1`, view.ID, status)
	_, _ = manager.control.Publish(context.Background(), view.ExperimentID, view.SandboxID, "workload.status.changed", view)
}

func (manager *Manager) finalize(run *managedRun, finishedNaturally bool) {
	finalCounters, _ := manager.monitoring.CaptureCounters(context.Background())
	recoveryTimer := time.NewTimer(500 * time.Millisecond)
	<-recoveryTimer.C
	recovery, _ := manager.monitoring.CaptureCounters(context.Background())
	now := time.Now()
	run.mu.Lock()
	run.view.ExperimentDelta = monitoring.Delta(run.view.Baseline, finalCounters)
	run.view.Recovery = monitoring.Delta(finalCounters, recovery)
	run.view.FinishedAt = &now
	run.view.ActiveWorkers = 0
	run.view.Latency = summarize(run.latencies)
	run.view.ConnectionAcquireLatency = summarize(run.acquireLatencies)
	status := "completed"
	experimentStatus := "completed"
	errorCode := ""
	if run.safety != "" {
		status = "safety_stopped"
		experimentStatus = "failed"
		errorCode = run.safety
		run.view.SafetyLimit = run.safety
		run.view.CancellationReason = "safety budget reached"
	} else if !finishedNaturally {
		status = "cancelled"
		experimentStatus = "cancelled"
		run.view.CancellationReason = run.cause
		if run.view.CancellationReason == "" {
			run.view.CancellationReason = "cancelled"
		}
	}
	run.view.Status = status
	run.view.Phase = "finished"
	run.view.CleanupResult = "all worker goroutines exited and connections returned"
	view := cloneRun(run.view)
	run.mu.Unlock()
	sqlstates, _ := json.Marshal(view.SQLStates)
	latency, _ := json.Marshal(view.Latency)
	_, _ = manager.pool.Exec(context.Background(), `
		update lab_control.workload_runs set status = $2, attempted = $3, succeeded = $4,
			failed = $5, retried = $6, timed_out = $7, sqlstate_summary = $8,
			latency_summary = $9, safety_limit = nullif($10, ''), cancellation_reason = nullif($11, ''),
			cleanup_result = $12, finished_at = $13 where workload_id = $1
	`, view.ID, status, view.Attempted, view.Succeeded, view.Failed, view.Retried, view.TimedOut,
		sqlstates, latency, view.SafetyLimit, view.CancellationReason, view.CleanupResult, now)
	_ = manager.control.UpdateExperimentStatus(context.Background(), view.ExperimentID, "running", experimentStatus,
		view.CancellationReason, errorCode, map[string]any{"workloadCompleted": status == "completed"}, view.SQLStates)
	artifactContent, _ := json.Marshal(view)
	_, _ = manager.control.CreateArtifact(context.Background(), control.Artifact{
		ExperimentID: view.ExperimentID, SandboxID: view.SandboxID, Type: "workload_report",
		Label: "Workload baseline, active window, and recovery report", Content: artifactContent,
	})
	if view.SafetyLimit != "" {
		_, _ = manager.control.Publish(context.Background(), view.ExperimentID, view.SandboxID, "safety.limit.reached", map[string]string{"workloadId": view.ID, "limit": view.SafetyLimit})
	}
	_, _ = manager.control.Publish(context.Background(), view.ExperimentID, view.SandboxID, "workload.status.changed", view)
}

func (manager *Manager) Get(ctx context.Context, id string) (Run, error) {
	manager.mu.RLock()
	managed := manager.runs[id]
	manager.mu.RUnlock()
	if managed != nil {
		managed.mu.Lock()
		defer managed.mu.Unlock()
		return cloneRun(managed.view), nil
	}
	return manager.getPersisted(ctx, id)
}

func (manager *Manager) GetByExperiment(ctx context.Context, experimentID string) (Run, error) {
	var id string
	if err := manager.pool.QueryRow(ctx, `
		select workload_id from lab_control.workload_runs where experiment_id = $1
	`, experimentID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	} else if err != nil {
		return Run{}, err
	}
	return manager.Get(ctx, id)
}

func (manager *Manager) getPersisted(ctx context.Context, id string) (Run, error) {
	var run Run
	var config, sqlstates, latency []byte
	err := manager.pool.QueryRow(ctx, `
		select workload_id, experiment_id, sandbox_id, coalesce(preset, ''), configuration, status,
			attempted, succeeded, failed, retried, timed_out, sqlstate_summary, latency_summary,
			coalesce(safety_limit, ''), coalesce(cancellation_reason, ''), coalesce(cleanup_result, ''),
			created_at, started_at, finished_at
		from lab_control.workload_runs where workload_id = $1
	`, id).Scan(&run.ID, &run.ExperimentID, &run.SandboxID, &run.Preset, &config, &run.Status,
		&run.Attempted, &run.Succeeded, &run.Failed, &run.Retried, &run.TimedOut,
		&sqlstates, &latency, &run.SafetyLimit, &run.CancellationReason, &run.CleanupResult,
		&run.CreatedAt, &run.StartedAt, &run.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, err
	}
	_ = json.Unmarshal(config, &run.Config)
	_ = json.Unmarshal(sqlstates, &run.SQLStates)
	_ = json.Unmarshal(latency, &run.Latency)
	var report []byte
	if err := manager.pool.QueryRow(ctx, `
		select content from lab_control.artifacts
		where experiment_id = $1 and artifact_type = 'workload_report'
		order by created_at desc limit 1
	`, run.ExperimentID).Scan(&report); err == nil {
		var complete Run
		if json.Unmarshal(report, &complete) == nil && complete.ID == run.ID {
			run = complete
		}
	}
	run.Samples, _ = manager.Samples(ctx, id)
	return run, nil
}

func (manager *Manager) List(ctx context.Context, sandboxID string) ([]Run, error) {
	query := `select workload_id from lab_control.workload_runs`
	args := []any{}
	if sandboxID != "" {
		query += ` where sandbox_id = $1`
		args = append(args, sandboxID)
	}
	query += ` order by created_at desc limit 100`
	rows, err := manager.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	items := make([]Run, 0, len(ids))
	for _, id := range ids {
		item, err := manager.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func (manager *Manager) Samples(ctx context.Context, id string) ([]Sample, error) {
	rows, err := manager.pool.Query(ctx, `select sample_id, metrics from lab_control.workload_metric_samples where workload_id = $1 order by sample_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Sample, 0)
	for rows.Next() {
		var sample Sample
		var content []byte
		if err := rows.Scan(&sample.ID, &content); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(content, &sample); err != nil {
			return nil, err
		}
		items = append(items, sample)
	}
	return items, rows.Err()
}

func (manager *Manager) Cancel(ctx context.Context, id, reason string) (Run, error) {
	manager.mu.RLock()
	run := manager.runs[id]
	manager.mu.RUnlock()
	if run == nil {
		return Run{}, ErrNotFound
	}
	run.mu.Lock()
	if !activeStatus(run.view.Status) {
		view := cloneRun(run.view)
		run.mu.Unlock()
		return view, nil
	}
	run.cause = strings.TrimSpace(reason)
	run.view.Status = "cancelling"
	view := cloneRun(run.view)
	run.cancel()
	run.mu.Unlock()
	_, _ = manager.pool.Exec(ctx, `update lab_control.workload_runs set status = 'cancelling', cancellation_reason = $2 where workload_id = $1`, id, reason)
	_, _ = manager.control.Publish(ctx, view.ExperimentID, view.SandboxID, "workload.status.changed", view)
	select {
	case <-run.done:
		return manager.Get(ctx, id)
	case <-ctx.Done():
		return view, ctx.Err()
	}
}

type EmergencyStopResult struct {
	Cancelled int      `json:"workloadsCancelled"`
	Errors    []string `json:"errors"`
}

func (manager *Manager) EmergencyStop(ctx context.Context) EmergencyStopResult {
	manager.mu.Lock()
	manager.stopping = true
	runs := make([]*managedRun, 0)
	for _, run := range manager.runs {
		runs = append(runs, run)
	}
	manager.mu.Unlock()
	result := EmergencyStopResult{Errors: make([]string, 0)}
	for _, run := range runs {
		run.mu.Lock()
		active := activeStatus(run.view.Status)
		if active {
			run.cause = "emergency stop"
			run.cancel()
		}
		done := run.done
		run.mu.Unlock()
		if !active {
			continue
		}
		select {
		case <-done:
			result.Cancelled++
		case <-ctx.Done():
			result.Errors = append(result.Errors, ctx.Err().Error())
		}
	}
	manager.mu.Lock()
	manager.stopping = false
	manager.mu.Unlock()
	return result
}

func (manager *Manager) Close(ctx context.Context) error {
	result := manager.EmergencyStop(ctx)
	if len(result.Errors) > 0 {
		return errors.New(strings.Join(result.Errors, "; "))
	}
	return nil
}

func chooseOperation(random *rand.Rand, mix map[string]int) string {
	keys := make([]string, 0, len(mix))
	for key := range mix {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	value := random.Intn(100)
	running := 0
	for _, key := range keys {
		running += mix[key]
		if value < running {
			return key
		}
	}
	return keys[len(keys)-1]
}

func summarize(values []float64) LatencySummary {
	if len(values) == 0 {
		return LatencySummary{}
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	percentile := func(value float64) float64 {
		index := int(float64(len(copyValues)-1) * value)
		return copyValues[index]
	}
	return LatencySummary{P50MS: percentile(.50), P95MS: percentile(.95), P99MS: percentile(.99), MaxMS: copyValues[len(copyValues)-1]}
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "57014"
	}
	return ""
}

func retryable(err error) bool {
	switch sqlState(err) {
	case "40001", "40P01", "55P03", "57014":
		return true
	default:
		return false
	}
}

func isolationLevel(value string) (string, pgx.TxIsoLevel, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "read committed", "read_committed":
		return "read committed", pgx.ReadCommitted, nil
	case "repeatable read", "repeatable_read":
		return "repeatable read", pgx.RepeatableRead, nil
	case "serializable":
		return "serializable", pgx.Serializable, nil
	default:
		return "", "", fmt.Errorf("%w: unsupported isolation", ErrInvalidConfig)
	}
}

func workloadName(config Config) string {
	if config.Preset != "" {
		return "Workload: " + config.Preset
	}
	return "Custom workload"
}

func initialPhase(config Config) (phase, status string) {
	if config.WarmupSeconds > 0 {
		return "warmup", "warming_up"
	}
	return "measurement", "measuring"
}

func activeStatus(status string) bool {
	switch status {
	case "created", "warming_up", "measuring", "cooling_down", "cancelling":
		return true
	default:
		return false
	}
}

func cloneRun(run Run) Run {
	run.SQLStates = cloneMap(run.SQLStates)
	run.Operations = cloneMap(run.Operations)
	run.Samples = append(make([]Sample, 0, len(run.Samples)), run.Samples...)
	return run
}

func setWorkerState(run *managedRun, workerID int, state string) {
	run.telemetryMu.Lock()
	run.workerStates[strconv.Itoa(workerID)] = state
	run.telemetryMu.Unlock()
}

func workerStateSnapshot(run *managedRun) map[string]string {
	run.telemetryMu.Lock()
	defer run.telemetryMu.Unlock()
	result := make(map[string]string, len(run.workerStates))
	for worker, state := range run.workerStates {
		result[worker] = state
	}
	return result
}

func recordHotTarget(run *managedRun, operation string, tenantID, productTenant, productID int64) {
	key := fmt.Sprintf("tenant:%d", tenantID)
	switch operation {
	case "product_point_read", "inventory_reservation", "hot_inventory_update":
		key = fmt.Sprintf("product:%d/%d", productTenant, productID)
	case "queue_claim_complete", "outbox_publish", "large_sort":
		key = operation
	}
	run.telemetryMu.Lock()
	if _, exists := run.hotKeys[key]; !exists && len(run.hotKeys) >= 512 {
		key = "other"
	}
	run.hotKeys[key]++
	run.telemetryMu.Unlock()
}

func hotKeySnapshot(run *managedRun, limit int) []HotKeyCount {
	run.telemetryMu.Lock()
	items := make([]HotKeyCount, 0, len(run.hotKeys))
	for key, count := range run.hotKeys {
		items = append(items, HotKeyCount{Key: key, Count: count})
	}
	run.telemetryMu.Unlock()
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count == items[j].Count {
			return items[i].Key < items[j].Key
		}
		return items[i].Count > items[j].Count
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func histogram(values []float64) []HistogramBucket {
	bounds := []float64{1, 2, 5, 10, 25, 50, 100, 250, 500, 1_000, 2_500, 5_000, 10_000, 30_000}
	result := make([]HistogramBucket, len(bounds))
	for index, upper := range bounds {
		result[index].UpperMS = upper
	}
	for _, value := range values {
		index := sort.SearchFloat64s(bounds, value)
		if index >= len(result) {
			index = len(result) - 1
		}
		result[index].Count++
	}
	return result
}

func deltaMap(previous, current map[string]int64) map[string]int64 {
	result := make(map[string]int64)
	for key, value := range current {
		if delta := value - previous[key]; delta != 0 {
			result[key] = delta
		}
	}
	return result
}

func cloneMap(source map[string]int64) map[string]int64 {
	result := make(map[string]int64, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func minInt64(value int64, maximum int) int {
	if value < int64(maximum) {
		return int(value)
	}
	return maximum
}
