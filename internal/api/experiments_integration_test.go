//go:build integration

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/api"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/visualization"
)

func TestAPIStartsScenarioAndCompositionThroughSharedRuntime(t *testing.T) {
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
	sbx, err := runtime.Sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "API experiments", Kind: sandbox.KindCustom, Profile: "smoke", Seed: 939})
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Sandboxes.Delete(context.Background(), sbx.ID) //nolint:errcheck
	server := httptest.NewServer(api.NewPlatformServer(runtime, slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer server.Close()

	scenarioExperiment := postExperiment(t, ctx, server.URL+"/api/v1/scenario-runs", map[string]any{"sandboxId": sbx.ID, "scenarioId": "event-idempotent-consumer"})
	scenarioExperiment = waitAPIExperiment(t, ctx, runtime, scenarioExperiment.ID)
	if scenarioExperiment.Status != "completed" {
		t.Fatalf("scenario experiment=%+v", scenarioExperiment)
	}
	response, err := http.Get(server.URL + "/api/v1/experiments/" + scenarioExperiment.ID + "/artifacts")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var artifacts []control.Artifact
	if err := json.NewDecoder(response.Body).Decode(&artifacts); err != nil || len(artifacts) != 1 || artifacts[0].Type != "scenario_report" {
		t.Fatalf("scenario artifacts=%+v error=%v", artifacts, err)
	}

	compositionExperiment := postExperiment(t, ctx, server.URL+"/api/v1/compositions", map[string]any{
		"sandboxId": sbx.ID, "name": "API begin rollback", "ttlSeconds": 10,
		"actors": []map[string]any{{"name": "Actor A", "role": "api-test", "isolation": "read committed"}},
		"steps":  []map[string]any{{"actor": "Actor A", "action": "begin"}, {"actor": "Actor A", "action": "rollback"}},
	})
	compositionExperiment = waitAPIExperiment(t, ctx, runtime, compositionExperiment.ID)
	if compositionExperiment.Status != "completed" {
		t.Fatalf("composition experiment=%+v", compositionExperiment)
	}
	var audits int
	if err := pool.QueryRow(ctx, `select count(*) from lab_control.audit_log where sandbox_id = $1 and source = 'dashboard' and action in ('scenario.start', 'composition.start')`, sbx.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 2 {
		t.Fatalf("dashboard experiment audits=%d, want 2", audits)
	}

	replayResponse, err := http.Get(server.URL + "/api/v1/experiments/" + compositionExperiment.ID + "/replay")
	if err != nil {
		t.Fatal(err)
	}
	defer replayResponse.Body.Close()
	var replay visualization.Replay
	if err := json.NewDecoder(replayResponse.Body).Decode(&replay); err != nil {
		t.Fatal(err)
	}
	if replay.Experiment.ID != compositionExperiment.ID || len(replay.Events) == 0 || len(replay.Phases) == 0 || replay.PostgreSQLVersion == "" {
		t.Fatalf("incomplete visualization replay: %+v", replay)
	}

	topologyResponse, err := http.Get(server.URL + "/api/v1/sandboxes/" + sbx.ID + "/topology")
	if err != nil {
		t.Fatal(err)
	}
	defer topologyResponse.Body.Close()
	var topology sandbox.Topology
	if err := json.NewDecoder(topologyResponse.Body).Decode(&topology); err != nil {
		t.Fatal(err)
	}
	if topology.SandboxID != sbx.ID || topology.Tables == nil || topology.ForeignKeys == nil {
		t.Fatalf("invalid empty-sandbox topology: %+v", topology)
	}
}

func postExperiment(t *testing.T, ctx context.Context, url string, body any) control.Experiment {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Lab-Source", "dashboard")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("POST %s status=%d body=%s", url, response.StatusCode, payload)
	}
	var experiment control.Experiment
	if err := json.NewDecoder(response.Body).Decode(&experiment); err != nil {
		t.Fatal(err)
	}
	return experiment
}

func waitAPIExperiment(t *testing.T, ctx context.Context, runtime *platform.Runtime, id string) control.Experiment {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		experiment, err := runtime.Control.GetExperiment(ctx, id)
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
