//go:build integration

package composer_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/composer"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestCompositionUsesBarriersCapturesBlockerAndCleansActors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sandboxes := sandbox.NewManager(pool)
	store := control.NewStore(pool)
	actors := actor.NewManager(pool, sandboxes, store)
	defer actors.Close(context.Background()) //nolint:errcheck
	manager := composer.NewManager(pool, sandboxes, actors, store)
	defer manager.Close(context.Background()) //nolint:errcheck
	sbx, err := sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "composer integration", Kind: sandbox.KindBasic, Profile: "smoke", Seed: 929})
	if err != nil {
		t.Fatal(err)
	}
	defer sandboxes.Delete(context.Background(), sbx.ID) //nolint:errcheck

	experiment, err := manager.Start(ctx, composer.Request{
		SandboxID: sbx.ID, Name: "row lock barrier composition", TTLSeconds: 20,
		Actors: []composer.ActorSpec{
			{Name: "Actor A", Role: "checkout", Isolation: "read committed"},
			{Name: "Actor B", Role: "checkout", Isolation: "read committed"},
		},
		Steps: []composer.Step{
			{Actor: "Actor A", Action: "begin"},
			{Actor: "Actor B", Action: "begin"},
			{Actor: "Actor A", Action: "execute_operation", Operation: actor.OperationRequest{Type: "inventory_update", TenantID: 1, ProductID: 1, WarehouseID: 2, Delta: 1, TimeoutMS: 5_000}},
			{Actor: "Actor A", Action: "wait_at_barrier", Barrier: "a-holds-row"},
			{Action: "release_barrier", Barrier: "a-holds-row"},
			{Actor: "Actor B", Action: "execute_operation", Operation: actor.OperationRequest{Type: "inventory_update", TenantID: 1, ProductID: 1, WarehouseID: 2, Delta: 1, TimeoutMS: 5_000}},
			{Actor: "Actor B", Action: "wait_at_barrier", Barrier: "b-is-blocked", ExpectBlocked: true},
			{Action: "release_barrier", Barrier: "b-is-blocked"},
			{Actor: "Actor A", Action: "commit"},
			{Actor: "Actor B", Action: "commit"},
			{Action: "assert_invariant", SQL: `select version from inventory where tenant_id = 1 and product_id = 1 and warehouse_id = 2`, ExpectedValue: "2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	experiment = waitComposition(t, ctx, store, experiment.ID)
	if experiment.Status != "completed" {
		t.Fatalf("composition=%+v", experiment)
	}
	artifacts, err := store.ListArtifacts(ctx, experiment.ID)
	if err != nil || len(artifacts) != 1 {
		t.Fatalf("artifacts=%d error=%v", len(artifacts), err)
	}
	var report composer.Report
	if err := json.Unmarshal(artifacts[0].Content, &report); err != nil {
		t.Fatal(err)
	}
	if !report.Passed || report.Cleanup != "all composer actors rolled back and closed" {
		t.Fatalf("report=%+v", report)
	}
	foundBlocker := false
	for _, step := range report.Steps {
		if step.Action != "wait_at_barrier" || step.Barrier != "b-is-blocked" {
			continue
		}
		var snapshot actor.LockSnapshot
		if err := json.Unmarshal(step.Evidence, &snapshot); err != nil {
			t.Fatal(err)
		}
		foundBlocker = len(snapshot.Edges) == 1
	}
	if !foundBlocker {
		t.Fatal("composition report did not preserve the real blocker edge")
	}
	items, err := actors.List(ctx, sbx.ID)
	if err != nil || len(items) != 0 {
		t.Fatalf("actors after composition=%d error=%v", len(items), err)
	}
}

func waitComposition(t *testing.T, ctx context.Context, store *control.Store, id string) control.Experiment {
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
