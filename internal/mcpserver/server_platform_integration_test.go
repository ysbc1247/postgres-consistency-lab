//go:build integration

package mcpserver_test

import (
	"context"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/mcpserver"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestPlatformMCPPublishesStructuredServiceParity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := mcpserver.NewPlatform(runtime)
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "platform-test", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"lab_list_capabilities": false, "lab_open_actor": false, "lab_inspect_locks": false,
		"lab_start_workload": false, "lab_start_query": false, "lab_create_index": false,
		"lab_inspect_database": false, "lab_get_experiment": false, "lab_cancel_experiment": false,
		"lab_run_scenario": false, "lab_run_composition": false, "lab_emergency_stop": false,
	}
	for _, tool := range listed.Tools {
		if _, ok := want[tool.Name]; ok {
			want[tool.Name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("platform MCP tool %q is missing", name)
		}
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "lab_inspect_database", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || len(result.Content) == 0 {
		t.Fatalf("database inspection result = %+v", result)
	}
}

func TestPlatformMCPStartsObservesAndEmergencyStopsWorkload(t *testing.T) {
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
	sbx, err := runtime.Sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "MCP workload acceptance", Kind: sandbox.KindBasic, Profile: "smoke", Seed: 818})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = runtime.Sandboxes.Delete(context.Background(), sbx.ID) }()

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := mcpserver.NewPlatform(runtime)
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "workload-test", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	started, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "lab_start_workload", Arguments: map[string]any{
		"sandboxId": sbx.ID, "warmupSeconds": 0, "measurementSeconds": 20, "cooldownSeconds": 0,
		"workers": 2, "targetOperationsPerSecond": 0, "connectionPoolSize": 1,
		"seed": 31, "isolation": "read committed", "transactionBatchSize": 1,
		"operationMix": map[string]any{"product_point_read": 100}, "distribution": "uniform",
		"hotKeyRatio": 0, "hotTenantRatio": 0, "payloadBytes": 0, "thinkTimeMs": 0,
		"statementTimeoutMs": 1000, "lockTimeoutMs": 200, "retryCount": 1, "retryBackoffMs": 10,
		"errorThreshold": 100, "latencyThresholdMs": 1000,
		// WAL/temp deltas are database-wide, so avoid coupling this emergency-stop
		// test to concurrent package-test activity.
		"budgets": map[string]any{"maxOperations": 10000, "maxWalBytes": 1099511627776, "maxTempBytes": 1099511627776, "maxRows": 10000},
		"heavy":   false, "confirmHeavy": false,
	}})
	if err != nil || started.IsError {
		var message string
		for _, content := range started.Content {
			if text, ok := content.(*mcp.TextContent); ok {
				message += text.Text
			}
		}
		t.Fatalf("start workload through MCP error=%v toolError=%v content=%q", err, started.GetError(), message)
	}
	runs, err := runtime.Workloads.List(ctx, sbx.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("MCP workload inventory=%d error=%v", len(runs), err)
	}
	observed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "lab_inspect_database", Arguments: map[string]any{"sandboxId": sbx.ID}})
	if err != nil || observed.IsError || len(observed.Content) == 0 {
		t.Fatalf("inspect workload through MCP result=%+v error=%v", observed, err)
	}
	stopped, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "lab_emergency_stop", Arguments: map[string]any{}})
	if err != nil || stopped.IsError {
		t.Fatalf("emergency stop through MCP result=%+v error=%v", stopped, err)
	}
	var remaining int
	if err := pool.QueryRow(ctx, `select count(*) from pg_stat_activity where application_name like $1`, "pcl/workload/"+runs[0].ID+"/%").Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("managed workload backends after MCP emergency stop=%d", remaining)
	}
	scenarioStarted, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "lab_run_scenario", Arguments: map[string]any{"sandboxId": sbx.ID, "scenarioId": "tx-capacity-phantom"}})
	if err != nil || scenarioStarted.IsError {
		t.Fatalf("start scenario through MCP result=%+v error=%v", scenarioStarted, err)
	}
	experiments, err := runtime.Control.ListExperiments(ctx, sbx.ID, 20)
	if err != nil {
		t.Fatal(err)
	}
	var scenarioExperimentID string
	for _, experiment := range experiments {
		if experiment.Type == "scenario" && experiment.DefinitionID == "tx-capacity-phantom" {
			scenarioExperimentID = experiment.ID
			break
		}
	}
	if scenarioExperimentID == "" {
		t.Fatal("MCP scenario experiment was not persisted")
	}
	for {
		experiment, err := runtime.Control.GetExperiment(ctx, scenarioExperimentID)
		if err != nil {
			t.Fatal(err)
		}
		if experiment.Status == "completed" {
			break
		}
		if experiment.Status == "failed" || experiment.Status == "cancelled" {
			t.Fatalf("MCP scenario status=%s safeError=%s", experiment.Status, experiment.SafeErrorCode)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	var audited int
	if err := pool.QueryRow(ctx, `select count(*) from lab_control.audit_log where sandbox_id = $1 and source = 'mcp' and action in ('workload.start', 'scenario.start')`, sbx.ID).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if audited != 2 {
		t.Fatalf("MCP workload/scenario audit rows=%d, want 2", audited)
	}
}
