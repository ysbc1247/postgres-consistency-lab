//go:build integration

package control_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
)

func TestAuditAndExperimentHistoryAreDurableAndBounded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := control.NewStore(pool)

	experimentID, err := control.NewID("exp_test")
	if err != nil {
		t.Fatal(err)
	}
	action := "integration.audit." + experimentID
	defer func() {
		_, _ = pool.Exec(context.Background(), `delete from lab_control.artifacts where experiment_id = $1`, experimentID)
		_, _ = pool.Exec(context.Background(), `delete from lab_control.experiments where experiment_id = $1`, experimentID)
		_, _ = pool.Exec(context.Background(), `delete from lab_control.audit_log where action = $1`, action)
	}()

	created, err := store.CreateExperiment(ctx, control.Experiment{
		ID: experimentID, SandboxID: "sbx_history_test", Type: "manual", Name: "history persistence",
		Configuration: json.RawMessage(`{"bounded":true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateExperimentStatus(ctx, created.ID, "created", "running", "", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateExperimentStatus(ctx, created.ID, "running", "completed", "", "", map[string]bool{"holds": true}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	artifact, err := store.CreateArtifact(ctx, control.Artifact{
		ExperimentID: experimentID, SandboxID: "sbx_history_test", Type: "report", Label: "bounded evidence",
		Content: json.RawMessage(`{"result":"preserved"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if artifact.ContentBytes == 0 {
		t.Fatal("artifact did not preserve bounded content size")
	}

	started := time.Now().Add(-25 * time.Millisecond)
	if err := store.Audit(ctx, control.AuditRecord{
		Action: action, Source: "http", Parameters: map[string]any{"safe": true}, Outcome: "succeeded", StartedAt: started,
	}); err != nil {
		t.Fatal(err)
	}
	var source, outcome string
	var finishedAt time.Time
	var duration int64
	if err := pool.QueryRow(ctx, `select source, outcome, finished_at, duration_ms from lab_control.audit_log where action = $1`, action).Scan(&source, &outcome, &finishedAt, &duration); err != nil {
		t.Fatal(err)
	}
	if source != "http" || outcome != "succeeded" || finishedAt.Before(started) || duration < 0 {
		t.Fatalf("audit evidence source=%q outcome=%q finished=%s duration=%d", source, outcome, finishedAt, duration)
	}

	reloaded, err := store.GetExperiment(ctx, experimentID)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := store.ListArtifacts(ctx, experimentID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != "completed" || reloaded.FinishedAt == nil || len(artifacts) != 1 {
		t.Fatalf("reloaded history status=%q finished=%v artifacts=%d", reloaded.Status, reloaded.FinishedAt, len(artifacts))
	}
}
