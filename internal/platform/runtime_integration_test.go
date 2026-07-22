//go:build integration

package platform_test

import (
	"context"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/workload"
)

func TestRuntimeCancelsExperimentAndProtectsBusySandbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	runtime := platform.New(pool)
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = runtime.Close(shutdown)
		pool.Close()
	}()

	sbx, err := runtime.Sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "runtime cancellation", Kind: sandbox.KindBasic, Profile: "smoke", Seed: 717})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = runtime.Sandboxes.Delete(context.Background(), sbx.ID) }()
	run, err := runtime.Workloads.Start(ctx, workload.Config{
		SandboxID: sbx.ID, MeasurementSeconds: 10, Workers: 1, ConnectionPoolSize: 1, Seed: 1,
		Isolation: "read committed", TransactionBatchSize: 1, OperationMix: map[string]int{"product_point_read": 100},
		Distribution: "uniform", StatementTimeoutMS: 1_000, LockTimeoutMS: 200, RetryCount: 0,
		ErrorThreshold: 100, LatencyThresholdMS: 1_000,
		// WAL and temporary-file deltas are database-wide. Keep those limits far
		// above concurrent package-test activity because this test owns the
		// cancellation assertion, not the safety-budget assertion.
		Budgets: workload.Budgets{MaxOperations: 10_000, MaxWALBytes: 1 << 40, MaxTempBytes: 1 << 40, MaxRows: 10_000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.DeleteSandbox(ctx, sbx.ID); err != platform.ErrSandboxBusy {
		t.Fatalf("delete busy sandbox error=%v, want %v", err, platform.ErrSandboxBusy)
	}
	experiment, err := runtime.CancelExperiment(ctx, run.ExperimentID, "integration experiment cancellation")
	if err != nil {
		t.Fatal(err)
	}
	if experiment.Status != "cancelled" || experiment.CancellationReason != "integration experiment cancellation" {
		t.Fatalf("cancelled experiment = %+v", experiment)
	}
	if err := runtime.DeleteSandbox(ctx, sbx.ID); err != nil {
		t.Fatal(err)
	}
	if err := runtime.DeleteSandbox(ctx, sbx.ID); err != nil {
		t.Fatalf("idempotent sandbox delete: %v", err)
	}
}
