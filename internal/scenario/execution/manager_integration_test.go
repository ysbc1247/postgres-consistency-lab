//go:build integration

package execution_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario/execution"
)

func TestAllCatalogScenariosProduceRealComparisonReports(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sandboxes := sandbox.NewManager(pool)
	store := control.NewStore(pool)
	manager := execution.NewManager(pool, sandboxes, store)
	defer manager.Close(context.Background()) //nolint:errcheck
	sbx, err := sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "all scenario integration", Kind: sandbox.KindCustom, Profile: "smoke", Seed: 919})
	if err != nil {
		t.Fatal(err)
	}
	defer sandboxes.Delete(context.Background(), sbx.ID) //nolint:errcheck
	applicationNames := make([]string, 0, len(scenario.List()))

	for _, metadata := range scenario.List() {
		t.Run(metadata.ID, func(t *testing.T) {
			experiment, err := manager.Start(ctx, execution.Request{SandboxID: sbx.ID, ScenarioID: metadata.ID})
			if err != nil {
				t.Fatal(err)
			}
			applicationNames = append(applicationNames, "pcl/scenario/"+experiment.ID)
			experiment = waitScenario(t, ctx, store, experiment.ID)
			if experiment.Status != "completed" {
				t.Fatalf("scenario status=%s safeError=%s invariant=%s", experiment.Status, experiment.SafeErrorCode, experiment.InvariantResult)
			}
			artifacts, err := store.ListArtifacts(ctx, experiment.ID)
			if err != nil || len(artifacts) != 1 {
				t.Fatalf("scenario artifacts=%d error=%v", len(artifacts), err)
			}
			var report execution.Report
			if err := json.Unmarshal(artifacts[0].Content, &report); err != nil {
				t.Fatal(err)
			}
			if !report.Passed || len(report.Comparisons) != len(metadata.Strategies) {
				t.Fatalf("scenario report passed=%v comparisons=%d want=%d: %+v", report.Passed, len(report.Comparisons), len(metadata.Strategies), report.Comparisons)
			}
		})
	}

	var tables, backends int
	if err := pool.QueryRow(ctx, `select count(*) from pg_tables where schemaname = $1 and tablename like 'scenario_%'`, sbx.SchemaName).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from pg_stat_activity where application_name = any($1)`, applicationNames).Scan(&backends); err != nil {
		t.Fatal(err)
	}
	if tables != 0 || backends != 0 {
		t.Fatalf("scenario cleanup tables=%d backends=%d", tables, backends)
	}
}

func waitScenario(t *testing.T, ctx context.Context, store *control.Store, id string) control.Experiment {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		experiment, err := store.GetExperiment(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		switch experiment.Status {
		case "completed", "failed", "cancelled":
			return experiment
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}
