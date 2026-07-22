package mcpserver

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/composer"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
	"github.com/ysbc1247/postgres-consistency-lab/internal/querylab"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
	scenarioexecution "github.com/ysbc1247/postgres-consistency-lab/internal/scenario/execution"
	"github.com/ysbc1247/postgres-consistency-lab/internal/workload"
)

type sandboxService interface {
	Create(context.Context, sandbox.CreateRequest) (sandbox.Sandbox, error)
	List(context.Context) ([]sandbox.Sandbox, error)
	Delete(context.Context, string) error
	InspectSchema(context.Context, string) (sandbox.SchemaSummary, error)
}

type emptyInput struct{}

type profileListOutput struct {
	Profiles []sandbox.Profile `json:"profiles"`
}

type sandboxListOutput struct {
	Sandboxes []sandbox.Sandbox `json:"sandboxes"`
}

type createSandboxInput struct {
	DisplayName  string       `json:"displayName" jsonschema:"Human-readable sandbox name"`
	Kind         sandbox.Kind `json:"kind" jsonschema:"Sandbox template: basic or custom"`
	Profile      string       `json:"profile" jsonschema:"Scale profile: smoke or local"`
	Seed         int64        `json:"seed,omitempty" jsonschema:"Deterministic data seed; defaults to 42"`
	ConfirmLocal bool         `json:"confirmLocal,omitempty" jsonschema:"Required for a basic sandbox using the local profile"`
}

type sandboxOutput struct {
	Sandbox sandbox.Sandbox `json:"sandbox"`
}

type sandboxIDInput struct {
	SandboxID string `json:"sandboxId" jsonschema:"Opaque sandbox identifier"`
}

type schemaOutput struct {
	Schema sandbox.SchemaSummary `json:"schema"`
}

type deleteOutput struct {
	DeletedSandboxID string `json:"deletedSandboxId"`
}

func New(service sandboxService) *mcp.Server {
	return newSandboxServer(service)
}

func newSandboxServer(service sandboxService) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "postgres-consistency-lab",
		Version: "0.1.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "lab_list_scale_profiles",
		Description: "List bounded dataset and workload profiles available to dashboard and MCP clients.",
	}, func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, profileListOutput, error) {
		return nil, profileListOutput{Profiles: sandbox.Profiles()}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "lab_list_sandboxes",
		Description: "List isolated lab-owned PostgreSQL sandbox schemas.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, sandboxListOutput, error) {
		items, err := service.List(ctx)
		return nil, sandboxListOutput{Sandboxes: items}, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "lab_create_sandbox",
		Description: "Create a basic seeded commerce sandbox or an empty custom sandbox using a bounded scale profile.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input createSandboxInput) (*mcp.CallToolResult, sandboxOutput, error) {
		created, err := service.Create(ctx, sandbox.CreateRequest{
			DisplayName:  input.DisplayName,
			Kind:         input.Kind,
			Profile:      input.Profile,
			Seed:         input.Seed,
			ConfirmLocal: input.ConfirmLocal,
		})
		return nil, sandboxOutput{Sandbox: created}, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "lab_inspect_sandbox_schema",
		Description: "Inspect table, index, function, estimated row, and relation size counts for one sandbox.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input sandboxIDInput) (*mcp.CallToolResult, schemaOutput, error) {
		summary, err := service.InspectSchema(ctx, input.SandboxID)
		return nil, schemaOutput{Schema: summary}, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "lab_delete_sandbox",
		Description: "Delete one lab-owned sandbox schema and all objects inside it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input sandboxIDInput) (*mcp.CallToolResult, deleteOutput, error) {
		err := service.Delete(ctx, input.SandboxID)
		return nil, deleteOutput{DeletedSandboxID: input.SandboxID}, err
	})

	return server
}

type capabilitiesOutput struct {
	Profiles        []sandbox.Profile   `json:"profiles"`
	Scenarios       []scenario.Metadata `json:"scenarios"`
	WorkloadPresets []workload.Preset   `json:"workloadPresets"`
	Features        []string            `json:"features"`
}

type actorOutput struct {
	Actor actor.Actor `json:"actor"`
}

type actorListInput struct {
	SandboxID string `json:"sandboxId,omitempty" jsonschema:"Optional sandbox filter"`
}

type actorListOutput struct {
	Actors []actor.Actor `json:"actors"`
}

type openActorInput struct {
	SandboxID    string `json:"sandboxId" jsonschema:"Registered sandbox ID"`
	ExperimentID string `json:"experimentId,omitempty" jsonschema:"Optional experiment ID"`
	DisplayName  string `json:"displayName" jsonschema:"Actor display name"`
	Role         string `json:"role" jsonschema:"Production-style actor role"`
	Isolation    string `json:"isolation" jsonschema:"read committed, repeatable read, or serializable"`
	TTLSeconds   int    `json:"ttlSeconds" jsonschema:"Actor expiry in seconds"`
}

type actorIDInput struct {
	ActorID string `json:"actorId" jsonschema:"Opaque managed actor ID"`
}

type executeActorInput struct {
	ActorID     string `json:"actorId"`
	Type        string `json:"type" jsonschema:"Typed operation or sandbox_sql"`
	TenantID    int64  `json:"tenantId,omitempty"`
	ProductID   int64  `json:"productId,omitempty"`
	WarehouseID int64  `json:"warehouseId,omitempty"`
	Delta       int    `json:"delta,omitempty"`
	AdvisoryKey int64  `json:"advisoryKey,omitempty"`
	LockMode    string `json:"lockMode,omitempty"`
	SQL         string `json:"sql,omitempty"`
	TimeoutMS   int    `json:"timeoutMs,omitempty"`
}

type actorOperationOutput struct {
	Operation actor.Operation `json:"operation"`
}

type lockOutput struct {
	Snapshot actor.LockSnapshot `json:"snapshot"`
}

type workloadOutput struct {
	Workload workload.Run `json:"workload"`
}

type workloadIDInput struct {
	WorkloadID string `json:"workloadId"`
	Reason     string `json:"reason,omitempty"`
}

type workloadListOutput struct {
	Workloads []workload.Run `json:"workloads"`
}

type queryOutput struct {
	Query querylab.Result `json:"query"`
}

type queryIDInput struct {
	QueryID string `json:"queryId"`
}

type monitoringInput struct {
	SandboxID string `json:"sandboxId,omitempty"`
}

type monitoringOutput struct {
	Snapshot any `json:"snapshot"`
}

type experimentIDInput struct {
	ExperimentID string `json:"experimentId"`
	Reason       string `json:"reason,omitempty"`
}

type experimentOutput struct {
	// control.Experiment and control.Artifact intentionally use json.RawMessage
	// for durable JSONB. MCP's generated schema otherwise describes those byte
	// slices as arrays even though JSON marshaling emits the embedded object.
	Experiment any `json:"experiment"`
	Artifacts  any `json:"artifacts,omitempty"`
}

type indexOutput struct {
	Operation querylab.IndexOperation `json:"operation"`
}

type emergencyOutput struct {
	Result platform.EmergencyStopResult `json:"result"`
}

func NewPlatform(runtime *platform.Runtime) *mcp.Server {
	server := newSandboxServer(&platformSandboxes{runtime: runtime})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_list_capabilities", Description: "List scenarios, workload presets, scale profiles, and implemented platform capabilities."},
		func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, capabilitiesOutput, error) {
			return nil, capabilitiesOutput{Profiles: sandbox.Profiles(), Scenarios: scenario.List(), WorkloadPresets: workload.Presets(), Features: []string{"executable_scenarios", "transaction_composer", "actors", "locks", "workloads", "monitoring", "query", "indexes", "functions", "history", "emergency_stop"}}, nil
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_list_scenarios", Description: "List the deterministic PostgreSQL failure scenario catalog and implementation status."},
		func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, capabilitiesOutput, error) {
			return nil, capabilitiesOutput{Scenarios: scenario.List()}, nil
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_run_scenario", Description: "Start an asynchronous deterministic broken-versus-fixed scenario comparison in a registered sandbox."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input scenarioexecution.Request) (*mcp.CallToolResult, experimentOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, experimentOutput{}, err
			}
			defer release()
			started := time.Now()
			experiment, err := runtime.Scenarios.Start(ctx, input)
			audit(runtime, ctx, started, input.SandboxID, "scenario.start", map[string]string{"scenarioId": input.ScenarioID}, err)
			return nil, experimentOutput{Experiment: experiment}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_run_composition", Description: "Start a bounded multi-actor transaction composition with explicit barrier and assertion steps."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input composer.Request) (*mcp.CallToolResult, experimentOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, experimentOutput{}, err
			}
			defer release()
			started := time.Now()
			experiment, err := runtime.Composer.Start(ctx, input)
			audit(runtime, ctx, started, input.SandboxID, "composition.start", map[string]any{"name": input.Name, "actors": len(input.Actors), "steps": len(input.Steps)}, err)
			return nil, experimentOutput{Experiment: experiment}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_open_actor", Description: "Open a TTL-bounded PostgreSQL session owned by one sandbox actor."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input openActorInput) (*mcp.CallToolResult, actorOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, actorOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Actors.Open(ctx, actor.OpenRequest{SandboxID: input.SandboxID, ExperimentID: input.ExperimentID, DisplayName: input.DisplayName, Role: input.Role, Isolation: input.Isolation, TTLSeconds: input.TTLSeconds})
			audit(runtime, ctx, started, input.SandboxID, "actor.open", map[string]any{"displayName": input.DisplayName, "role": input.Role, "isolation": input.Isolation, "ttlSeconds": input.TTLSeconds}, err)
			return nil, actorOutput{Actor: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_list_actors", Description: "List live managed actors, optionally for one sandbox."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input actorListInput) (*mcp.CallToolResult, actorListOutput, error) {
			items, err := runtime.Actors.List(ctx, input.SandboxID)
			return nil, actorListOutput{Actors: items}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_inspect_actor", Description: "Inspect one live managed actor."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input actorIDInput) (*mcp.CallToolResult, actorOutput, error) {
			item, err := runtime.Actors.Get(ctx, input.ActorID)
			return nil, actorOutput{Actor: item}, err
		})
	addActorCommand(server, runtime, "lab_begin_actor", "Begin the managed actor transaction.", "actor.begin", runtime.Actors.Begin)
	addActorCommand(server, runtime, "lab_commit_actor", "Commit the managed actor transaction.", "actor.commit", runtime.Actors.Commit)
	addActorCommand(server, runtime, "lab_rollback_actor", "Roll back the managed actor transaction.", "actor.rollback", runtime.Actors.Rollback)
	mcp.AddTool(server, &mcp.Tool{Name: "lab_execute_actor", Description: "Submit a bounded actor operation asynchronously; inspect its operation ID for completion."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input executeActorInput) (*mcp.CallToolResult, actorOperationOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, actorOperationOutput{}, err
			}
			defer release()
			started := time.Now()
			view, _ := runtime.Actors.Get(ctx, input.ActorID)
			operation, err := runtime.Actors.Execute(ctx, input.ActorID, actor.OperationRequest{Type: input.Type, TenantID: input.TenantID, ProductID: input.ProductID, WarehouseID: input.WarehouseID, Delta: input.Delta, AdvisoryKey: input.AdvisoryKey, LockMode: input.LockMode, SQL: input.SQL, TimeoutMS: input.TimeoutMS})
			audit(runtime, ctx, started, view.SandboxID, "actor.execute", map[string]any{"actorId": input.ActorID, "operationType": input.Type, "tenantId": input.TenantID, "productId": input.ProductID}, err)
			return nil, actorOperationOutput{Operation: operation}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_cancel_actor", Description: "Cancel only the registered backend operation owned by one managed actor."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input actorIDInput) (*mcp.CallToolResult, actorOperationOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, actorOperationOutput{}, err
			}
			defer release()
			started := time.Now()
			view, _ := runtime.Actors.Get(ctx, input.ActorID)
			operation, err := runtime.Actors.Cancel(ctx, input.ActorID)
			audit(runtime, ctx, started, view.SandboxID, "actor.cancel", map[string]string{"actorId": input.ActorID}, err)
			return nil, actorOperationOutput{Operation: operation}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_close_actor", Description: "Roll back if needed, release, and close one managed actor."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input actorIDInput) (*mcp.CallToolResult, actorOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, actorOutput{}, err
			}
			defer release()
			started := time.Now()
			view, _ := runtime.Actors.Get(ctx, input.ActorID)
			item, err := runtime.Actors.CloseActor(ctx, input.ActorID)
			audit(runtime, ctx, started, view.SandboxID, "actor.close", map[string]string{"actorId": input.ActorID}, err)
			return nil, actorOutput{Actor: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_inspect_locks", Description: "Read live pg_stat_activity, pg_locks, and pg_blocking_pids evidence with managed identities."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, lockOutput, error) {
			snapshot, err := runtime.Actors.ObserveLocks(ctx)
			return nil, lockOutput{Snapshot: snapshot}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_list_workloads", Description: "List durable workload runs and summaries."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input actorListInput) (*mcp.CallToolResult, workloadListOutput, error) {
			items, err := runtime.Workloads.List(ctx, input.SandboxID)
			return nil, workloadListOutput{Workloads: items}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_start_workload", Description: "Start a real bounded asynchronous PostgreSQL workload using a validated operation mix."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input workload.Config) (*mcp.CallToolResult, workloadOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, workloadOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Workloads.Start(ctx, input)
			audit(runtime, ctx, started, input.SandboxID, "workload.start", map[string]any{"preset": input.Preset, "workers": input.Workers, "durationSeconds": input.WarmupSeconds + input.MeasurementSeconds + input.CooldownSeconds, "heavy": input.Heavy}, err)
			return nil, workloadOutput{Workload: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_get_workload", Description: "Inspect live or durable workload state, metrics, SQLSTATEs, and baseline/active/recovery deltas."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input workloadIDInput) (*mcp.CallToolResult, workloadOutput, error) {
			item, err := runtime.Workloads.Get(ctx, input.WorkloadID)
			return nil, workloadOutput{Workload: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_cancel_workload", Description: "Cancel a managed workload and wait for worker cleanup evidence."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input workloadIDInput) (*mcp.CallToolResult, workloadOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, workloadOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Workloads.Cancel(ctx, input.WorkloadID, input.Reason)
			audit(runtime, ctx, started, item.SandboxID, "workload.cancel", map[string]string{"workloadId": input.WorkloadID, "reason": input.Reason}, err)
			return nil, workloadOutput{Workload: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_start_query", Description: "Start a one-statement, role-isolated, timeout- and result-bounded sandbox query or EXPLAIN."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input querylab.Request) (*mcp.CallToolResult, queryOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, queryOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Queries.Start(ctx, input)
			audit(runtime, ctx, started, input.SandboxID, "query.start", map[string]any{"mode": input.Mode, "sqlDigest": item.SQLDigest, "sqlPreview": item.SQLPreview, "explain": input.Explain, "analyze": input.Analyze}, err)
			return nil, queryOutput{Query: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_get_query", Description: "Inspect an asynchronous Query Lab result or saved plan artifact."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input queryIDInput) (*mcp.CallToolResult, queryOutput, error) {
			item, err := runtime.Queries.Get(ctx, input.QueryID)
			return nil, queryOutput{Query: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_cancel_query", Description: "Cancel a running bounded Query Lab statement."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input queryIDInput) (*mcp.CallToolResult, queryOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, queryOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Queries.Cancel(ctx, input.QueryID)
			audit(runtime, ctx, started, item.SandboxID, "query.cancel", map[string]string{"queryId": input.QueryID}, err)
			return nil, queryOutput{Query: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_create_index", Description: "Create a typed sandbox-only index with validated columns and optional concurrent execution."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input querylab.CreateIndexRequest) (*mcp.CallToolResult, indexOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, indexOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Queries.CreateIndex(ctx, input)
			audit(runtime, ctx, started, input.SandboxID, "index.create", map[string]any{"table": input.Table, "name": input.Name, "columns": input.Columns, "concurrent": input.Concurrent}, err)
			return nil, indexOutput{Operation: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_drop_index", Description: "Drop a confirmed non-constraint sandbox index."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input querylab.DropIndexRequest) (*mcp.CallToolResult, indexOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, indexOutput{}, err
			}
			defer release()
			started := time.Now()
			item, err := runtime.Queries.DropIndex(ctx, input)
			audit(runtime, ctx, started, input.SandboxID, "index.drop", map[string]string{"name": input.Name}, err)
			return nil, indexOutput{Operation: item}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_inspect_database", Description: "Inspect real PostgreSQL instance, sessions, locks, queries, tables, indexes, functions, and maintenance progress."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input monitoringInput) (*mcp.CallToolResult, monitoringOutput, error) {
			snapshot, err := runtime.Monitoring.Snapshot(ctx, input.SandboxID)
			return nil, monitoringOutput{Snapshot: snapshot}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_get_experiment", Description: "Retrieve durable experiment state and bounded evidence artifacts."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input experimentIDInput) (*mcp.CallToolResult, experimentOutput, error) {
			experiment, err := runtime.Control.GetExperiment(ctx, input.ExperimentID)
			if err != nil {
				return nil, experimentOutput{}, err
			}
			artifacts, err := runtime.Control.ListArtifacts(ctx, input.ExperimentID)
			return nil, experimentOutput{Experiment: experiment, Artifacts: artifacts}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_cancel_experiment", Description: "Cancel the managed workload or query owned by an active experiment."},
		func(ctx context.Context, _ *mcp.CallToolRequest, input experimentIDInput) (*mcp.CallToolResult, experimentOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, experimentOutput{}, err
			}
			defer release()
			started := time.Now()
			experiment, err := runtime.CancelExperiment(ctx, input.ExperimentID, input.Reason)
			audit(runtime, ctx, started, experiment.SandboxID, "experiment.cancel", map[string]string{"experimentId": input.ExperimentID, "reason": input.Reason}, err)
			if err != nil {
				return nil, experimentOutput{}, err
			}
			artifacts, err := runtime.Control.ListArtifacts(ctx, input.ExperimentID)
			return nil, experimentOutput{Experiment: experiment, Artifacts: artifacts}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "lab_emergency_stop", Description: "Cancel workloads and actor operations, roll back managed actors, and verify managed backend cleanup without touching unrelated PIDs."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, emergencyOutput, error) {
			started := time.Now()
			result := runtime.EmergencyStop(ctx)
			audit(runtime, ctx, started, "", "emergency_stop", map[string]bool{"requested": true}, nil)
			return nil, emergencyOutput{Result: result}, nil
		})
	return server
}

type platformSandboxes struct {
	runtime *platform.Runtime
}

func (service *platformSandboxes) Create(ctx context.Context, request sandbox.CreateRequest) (sandbox.Sandbox, error) {
	release, err := service.runtime.BeginMutation()
	if err != nil {
		return sandbox.Sandbox{}, err
	}
	defer release()
	started := time.Now()
	created, err := service.runtime.Sandboxes.Create(ctx, request)
	audit(service.runtime, ctx, started, created.ID, "sandbox.create", map[string]any{"kind": request.Kind, "profile": request.Profile, "seed": request.Seed}, err)
	if err == nil {
		_, _ = service.runtime.Control.Publish(ctx, "", created.ID, "sandbox.status.changed", created)
	}
	return created, err
}

func (service *platformSandboxes) List(ctx context.Context) ([]sandbox.Sandbox, error) {
	return service.runtime.Sandboxes.List(ctx)
}

func (service *platformSandboxes) Delete(ctx context.Context, id string) error {
	release, err := service.runtime.BeginMutation()
	if err != nil {
		return err
	}
	defer release()
	started := time.Now()
	err = service.runtime.DeleteSandbox(ctx, id)
	audit(service.runtime, ctx, started, id, "sandbox.delete", map[string]string{"sandboxId": id}, err)
	if err == nil {
		_, _ = service.runtime.Control.Publish(ctx, "", id, "sandbox.status.changed", map[string]string{"id": id, "status": "deleted"})
	}
	return err
}

func (service *platformSandboxes) InspectSchema(ctx context.Context, id string) (sandbox.SchemaSummary, error) {
	return service.runtime.Sandboxes.InspectSchema(ctx, id)
}

func addActorCommand(server *mcp.Server, runtime *platform.Runtime, name, description, action string, command func(context.Context, string) (actor.Actor, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description},
		func(ctx context.Context, _ *mcp.CallToolRequest, input actorIDInput) (*mcp.CallToolResult, actorOutput, error) {
			release, err := runtime.BeginMutation()
			if err != nil {
				return nil, actorOutput{}, err
			}
			defer release()
			started := time.Now()
			before, _ := runtime.Actors.Get(ctx, input.ActorID)
			item, err := command(ctx, input.ActorID)
			audit(runtime, ctx, started, before.SandboxID, action, map[string]string{"actorId": input.ActorID}, err)
			return nil, actorOutput{Actor: item}, err
		})
}

func audit(runtime *platform.Runtime, ctx context.Context, started time.Time, sandboxID, action string, parameters any, operationErr error) {
	outcome, errorCode := "succeeded", ""
	if operationErr != nil {
		outcome, errorCode = "failed", "operation_failed"
	}
	_ = runtime.Control.Audit(ctx, control.AuditRecord{SandboxID: sandboxID, Action: action, Source: "mcp", Parameters: parameters, Outcome: outcome, ErrorCode: errorCode, StartedAt: started})
}
