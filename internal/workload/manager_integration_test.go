//go:build integration

package workload_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/monitoring"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/workload"
)

func TestWorkloadLifecycleMetricsCancellationAndSafety(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sandboxes := sandbox.NewManager(pool)
	store := control.NewStore(pool)
	actors := actor.NewManager(pool, sandboxes, store)
	observations := monitoring.NewService(pool, sandboxes, actors)
	workloads := workload.NewManager(pool, sandboxes, store, observations)
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := workloads.Close(shutdown); err != nil {
			t.Errorf("close workloads: %v", err)
		}
		if err := actors.Close(shutdown); err != nil {
			t.Errorf("close actors: %v", err)
		}
	}()

	sbx, err := sandboxes.Create(ctx, sandbox.CreateRequest{
		DisplayName: "workload integration", Kind: sandbox.KindBasic, Profile: "smoke", Seed: 811,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sandboxes.Delete(context.Background(), sbx.ID); err != nil {
			t.Errorf("delete workload sandbox: %v", err)
		}
	}()
	initialSnapshot, err := observations.Snapshot(ctx, sbx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(initialSnapshot.Functions) != 3 || len(initialSnapshot.Triggers) != 2 {
		t.Fatalf("sandbox routine evidence functions=%d triggers=%d", len(initialSnapshot.Functions), len(initialSnapshot.Triggers))
	}

	naturalConfig := workloadConfig(sbx.ID)
	naturalConfig.MeasurementSeconds = 1
	naturalConfig.Budgets.MaxOperations = 5_000
	natural, err := workloads.Start(ctx, naturalConfig)
	if err != nil {
		t.Fatal(err)
	}
	natural = waitRun(t, ctx, workloads, natural.ID)
	if natural.Status != "completed" || natural.Attempted == 0 || natural.Succeeded == 0 {
		t.Fatalf("natural workload = %+v", natural)
	}
	if natural.ExperimentDelta.WALBytes <= 0 || len(natural.Samples) == 0 {
		t.Fatalf("workload lacks PostgreSQL delta evidence: delta=%+v samples=%d", natural.ExperimentDelta, len(natural.Samples))
	}
	waitForWorkloadReport(t, ctx, pool, natural.ExperimentID)
	reloadedManager := workload.NewManager(pool, sandboxes, store, observations)
	reloaded, err := reloadedManager.Get(ctx, natural.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Commits == 0 || reloaded.RowsAffected == 0 || reloaded.Operations["hot_inventory_update"] == 0 || reloaded.ExperimentDelta.WALBytes == 0 {
		t.Fatalf("persisted workload report lost exact run evidence: %+v", reloaded)
	}

	customConfig := workloadConfig(sbx.ID)
	customConfig.MeasurementSeconds = 1
	customConfig.TargetOperationsPerSec = 5
	customConfig.TransactionBatchSize = 2
	customConfig.OperationMix = map[string]int{"custom_sandbox_query": 100}
	customConfig.CustomSQL = `select status, count(*) from orders group by status`
	customRun, err := workloads.Start(ctx, customConfig)
	if err != nil {
		t.Fatal(err)
	}
	customRun = waitRun(t, ctx, workloads, customRun.ID)
	if customRun.Status != "completed" || customRun.Succeeded == 0 || customRun.Operations["custom_sandbox_query"] != customRun.Attempted || customRun.Attempted%2 != 0 {
		t.Fatalf("custom sandbox query workload = %+v", customRun)
	}

	cancelConfig := workloadConfig(sbx.ID)
	cancelConfig.MeasurementSeconds = 5
	cancellable, err := workloads.Start(ctx, cancelConfig)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workloads.Cancel(ctx, cancellable.ID, "integration cancellation"); err != nil {
		t.Fatal(err)
	}
	cancelled := waitRun(t, ctx, workloads, cancellable.ID)
	if cancelled.Status != "cancelled" || cancelled.CancellationReason != "integration cancellation" {
		t.Fatalf("cancelled workload = %+v", cancelled)
	}

	safetyConfig := workloadConfig(sbx.ID)
	safetyConfig.MeasurementSeconds = 5
	safetyConfig.Budgets.MaxOperations = 10
	safetyConfig.Budgets.MaxRows = 100
	safetyRun, err := workloads.Start(ctx, safetyConfig)
	if err != nil {
		t.Fatal(err)
	}
	safetyRun = waitRun(t, ctx, workloads, safetyRun.ID)
	if safetyRun.Status != "safety_stopped" || safetyRun.SafetyLimit != "max_operations" {
		t.Fatalf("safety workload = %+v", safetyRun)
	}

	walSafetyConfig := workloadConfig(sbx.ID)
	walSafetyConfig.MeasurementSeconds = 5
	walSafetyConfig.Budgets.MaxWALBytes = 1
	walSafetyRun, err := workloads.Start(ctx, walSafetyConfig)
	if err != nil {
		t.Fatal(err)
	}
	walSafetyRun = waitRun(t, ctx, workloads, walSafetyRun.ID)
	if walSafetyRun.Status != "safety_stopped" || walSafetyRun.SafetyLimit != "max_wal_bytes" {
		t.Fatalf("WAL safety workload = %+v", walSafetyRun)
	}

	var remaining int
	for _, runID := range []string{natural.ID, customRun.ID, cancellable.ID, safetyRun.ID, walSafetyRun.ID} {
		var runRemaining int
		if err := pool.QueryRow(ctx, `select count(*) from pg_stat_activity where application_name like $1`, "pcl/workload/"+runID+"/%").Scan(&runRemaining); err != nil {
			t.Fatal(err)
		}
		remaining += runRemaining
	}
	if remaining != 0 {
		t.Fatalf("managed workload backends remaining = %d, want 0", remaining)
	}
}

func waitForWorkloadReport(t *testing.T, ctx context.Context, pool *pgxpool.Pool, experimentID string) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var found bool
		if err := pool.QueryRow(ctx, `select exists (select 1 from lab_control.artifacts where experiment_id = $1 and artifact_type = 'workload_report')`, experimentID).Scan(&found); err != nil {
			t.Fatal(err)
		}
		if found {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

func workloadConfig(sandboxID string) workload.Config {
	return workload.Config{
		SandboxID: sandboxID, MeasurementSeconds: 2, Workers: 2, ConnectionPoolSize: 1,
		Seed: 91, Isolation: "read committed", TransactionBatchSize: 1,
		OperationMix: map[string]int{"hot_inventory_update": 100}, Distribution: "uniform",
		HotKeyRatio: 1, StatementTimeoutMS: 2_000, LockTimeoutMS: 500,
		RetryCount: 1, RetryBackoffMS: 10, ErrorThreshold: 100, LatencyThresholdMS: 2_000,
		// PostgreSQL's WAL and temp counters are cluster-wide. Keep unrelated
		// concurrent integration traffic outside lifecycle assertions; the
		// dedicated low-WAL-budget run above validates the conservative guard.
		Budgets: workload.Budgets{MaxOperations: 1_000, MaxWALBytes: 1 << 40, MaxTempBytes: 1 << 40, MaxRows: 2_000},
	}
}

func waitRun(t *testing.T, ctx context.Context, manager *workload.Manager, id string) workload.Run {
	t.Helper()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		run, err := manager.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		switch run.Status {
		case "completed", "failed", "cancelled", "safety_stopped":
			return run
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}
