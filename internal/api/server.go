package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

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

type Server struct {
	sandboxes sandboxService
	runtime   *platform.Runtime
	logger    *slog.Logger
}

// NewServer preserves the small sandbox adapter constructor for focused unit
// tests. Production composition roots must use NewPlatformServer.
func NewServer(sandboxes sandboxService, logger *slog.Logger) http.Handler {
	return newHandler(&Server{sandboxes: sandboxes, logger: logger}, false)
}

func NewPlatformServer(runtime *platform.Runtime, logger *slog.Logger) http.Handler {
	return newHandler(&Server{sandboxes: runtime.Sandboxes, runtime: runtime, logger: logger}, true)
}

func newHandler(server *Server, full bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", server.health)
	mux.HandleFunc("GET /api/v1/profiles", server.listProfiles)
	mux.HandleFunc("GET /api/v1/sandboxes", server.listSandboxes)
	mux.HandleFunc("POST /api/v1/sandboxes", server.createSandbox)
	mux.HandleFunc("GET /api/v1/sandboxes/{id}/schema", server.inspectSandbox)
	mux.HandleFunc("DELETE /api/v1/sandboxes/{id}", server.deleteSandbox)
	if full {
		mux.HandleFunc("GET /api/v1/capabilities", server.capabilities)
		mux.HandleFunc("GET /api/v1/sandboxes/{id}/topology", server.inspectSandboxTopology)
		mux.HandleFunc("GET /api/v1/scenarios", server.listScenarios)
		mux.HandleFunc("POST /api/v1/scenario-runs", server.startScenario)
		mux.HandleFunc("POST /api/v1/compositions", server.startComposition)
		mux.HandleFunc("GET /api/v1/events", server.events)
		mux.HandleFunc("GET /api/v1/experiments", server.listExperiments)
		mux.HandleFunc("GET /api/v1/experiments/{id}", server.getExperiment)
		mux.HandleFunc("GET /api/v1/experiments/{id}/replay", server.getExperimentReplay)
		mux.HandleFunc("POST /api/v1/experiments/{id}/cancel", server.cancelExperiment)
		mux.HandleFunc("GET /api/v1/experiments/{id}/artifacts", server.listArtifacts)
		mux.HandleFunc("GET /api/v1/actors", server.listActors)
		mux.HandleFunc("POST /api/v1/actors", server.openActor)
		mux.HandleFunc("GET /api/v1/actors/{id}", server.getActor)
		mux.HandleFunc("POST /api/v1/actors/{id}/begin", server.beginActor)
		mux.HandleFunc("POST /api/v1/actors/{id}/operations", server.executeActor)
		mux.HandleFunc("POST /api/v1/actors/{id}/commit", server.commitActor)
		mux.HandleFunc("POST /api/v1/actors/{id}/rollback", server.rollbackActor)
		mux.HandleFunc("POST /api/v1/actors/{id}/cancel", server.cancelActor)
		mux.HandleFunc("DELETE /api/v1/actors/{id}", server.closeActor)
		mux.HandleFunc("GET /api/v1/actor-operations/{id}", server.getActorOperation)
		mux.HandleFunc("GET /api/v1/locks", server.locks)
		mux.HandleFunc("GET /api/v1/activity", server.locks)
		mux.HandleFunc("GET /api/v1/workload-presets", server.workloadPresets)
		mux.HandleFunc("GET /api/v1/workloads", server.listWorkloads)
		mux.HandleFunc("POST /api/v1/workloads", server.startWorkload)
		mux.HandleFunc("GET /api/v1/workloads/{id}", server.getWorkload)
		mux.HandleFunc("POST /api/v1/workloads/{id}/cancel", server.cancelWorkload)
		mux.HandleFunc("GET /api/v1/monitoring", server.monitoringSnapshot)
		mux.HandleFunc("POST /api/v1/queries", server.startQuery)
		mux.HandleFunc("GET /api/v1/queries/{id}", server.getQuery)
		mux.HandleFunc("POST /api/v1/queries/{id}/cancel", server.cancelQuery)
		mux.HandleFunc("POST /api/v1/indexes", server.createIndex)
		mux.HandleFunc("DELETE /api/v1/indexes/{name}", server.dropIndex)
		mux.HandleFunc("POST /api/v1/emergency-stop", server.emergencyStop)
	}
	if server.runtime == nil {
		return mux
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost && request.Method != http.MethodDelete {
			mux.ServeHTTP(writer, request)
			return
		}
		if request.URL.Path == "/api/v1/emergency-stop" {
			mux.ServeHTTP(writer, request)
			return
		}
		release, err := server.runtime.BeginMutation()
		if err != nil {
			writeAPIError(writer, http.StatusServiceUnavailable, "emergency_stop_in_progress", "The control plane is cleaning up managed operations.")
			return
		}
		defer release()
		mux.ServeHTTP(writer, request)
	})
}

func (server *Server) health(writer http.ResponseWriter, request *http.Request) {
	response := map[string]any{"status": "ok"}
	if server.runtime != nil {
		var databaseReady int
		err := server.runtime.Pool.QueryRow(request.Context(), "select 1").Scan(&databaseReady)
		response["database"] = map[string]any{"ready": err == nil && databaseReady == 1}
		response["mutationsEnabled"] = !server.runtime.IsStopping()
		if err != nil {
			writeJSON(writer, http.StatusServiceUnavailable, response)
			return
		}
	}
	writeJSON(writer, http.StatusOK, response)
}

func (server *Server) capabilities(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"profiles": sandbox.Profiles(), "workloadPresets": workload.Presets(), "scenarios": scenario.List(),
		"limits":   map[string]any{"maxQueryRows": 1000, "maxQueryBytes": 1 << 20, "maxQuerySeconds": 30, "eventReplay": 500, "metricSamplesPerRun": 600},
		"features": []string{"executable_scenarios", "transaction_composer", "managed_actors", "async_actor_operations", "lock_graph", "workloads", "database_monitoring", "query_lab", "index_studio", "function_inspection", "sse_replay", "emergency_stop", "experiment_history", "visualization_replay", "sandbox_topology"},
	})
}

func (server *Server) listScenarios(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, scenario.List())
}

func (server *Server) listProfiles(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, sandbox.Profiles())
}

func (server *Server) listSandboxes(writer http.ResponseWriter, request *http.Request) {
	sandboxes, err := server.sandboxes.List(request.Context())
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, sandboxes)
}

func (server *Server) createSandbox(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input sandbox.CreateRequest
	if err := decodeJSON(writer, request, &input); err != nil {
		return
	}
	if !server.mutationsAllowed(writer) {
		return
	}
	created, err := server.sandboxes.Create(request.Context(), input)
	server.audit(request, started, created.ID, "sandbox.create", map[string]any{"kind": input.Kind, "profile": input.Profile, "seed": input.Seed}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	if server.runtime != nil {
		_, _ = server.runtime.Control.Publish(request.Context(), "", created.ID, "sandbox.status.changed", created)
	}
	writeJSON(writer, http.StatusCreated, created)
}

func (server *Server) inspectSandbox(writer http.ResponseWriter, request *http.Request) {
	summary, err := server.sandboxes.InspectSchema(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, summary)
}

func (server *Server) inspectSandboxTopology(writer http.ResponseWriter, request *http.Request) {
	topology, err := server.runtime.Sandboxes.InspectTopology(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, topology)
}

func (server *Server) deleteSandbox(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	id := request.PathValue("id")
	if !server.mutationsAllowed(writer) {
		return
	}
	var err error
	if server.runtime != nil {
		err = server.runtime.DeleteSandbox(request.Context(), id)
	} else {
		err = server.sandboxes.Delete(request.Context(), id)
	}
	server.audit(request, started, id, "sandbox.delete", map[string]string{"sandboxId": id}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	if server.runtime != nil {
		_, _ = server.runtime.Control.Publish(request.Context(), "", id, "sandbox.status.changed", map[string]string{"id": id, "status": "deleted"})
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) listExperiments(writer http.ResponseWriter, request *http.Request) {
	items, err := server.runtime.Control.ListExperiments(request.Context(), request.URL.Query().Get("sandboxId"), 100)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, items)
}

func (server *Server) startScenario(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input scenarioexecution.Request
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Scenarios.Start(request.Context(), input)
	server.audit(request, started, input.SandboxID, "scenario.start", map[string]string{"scenarioId": input.ScenarioID}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, item)
}

func (server *Server) startComposition(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input composer.Request
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Composer.Start(request.Context(), input)
	server.audit(request, started, input.SandboxID, "composition.start", map[string]any{"name": input.Name, "actors": len(input.Actors), "steps": len(input.Steps)}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, item)
}

func (server *Server) getExperiment(writer http.ResponseWriter, request *http.Request) {
	item, err := server.runtime.Control.GetExperiment(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) cancelExperiment(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	if !server.mutationsAllowed(writer) {
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if request.ContentLength != 0 {
		if err := decodeJSON(writer, request, &input); err != nil {
			return
		}
	}
	item, err := server.runtime.CancelExperiment(request.Context(), request.PathValue("id"), input.Reason)
	server.audit(request, started, item.SandboxID, "experiment.cancel", map[string]string{"experimentId": request.PathValue("id"), "reason": input.Reason}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) listArtifacts(writer http.ResponseWriter, request *http.Request) {
	items, err := server.runtime.Control.ListArtifacts(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, items)
}

func (server *Server) getExperimentReplay(writer http.ResponseWriter, request *http.Request) {
	replay, err := server.runtime.Visualization.Replay(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, replay)
}

func (server *Server) listActors(writer http.ResponseWriter, request *http.Request) {
	items, err := server.runtime.Actors.List(request.Context(), request.URL.Query().Get("sandboxId"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, items)
}

func (server *Server) openActor(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input actor.OpenRequest
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Actors.Open(request.Context(), input)
	server.audit(request, started, input.SandboxID, "actor.open", map[string]any{"displayName": input.DisplayName, "role": input.Role, "isolation": input.Isolation, "ttlSeconds": input.TTLSeconds}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, item)
}

func (server *Server) getActor(writer http.ResponseWriter, request *http.Request) {
	item, err := server.runtime.Actors.Get(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) beginActor(writer http.ResponseWriter, request *http.Request) {
	server.actorCommand(writer, request, "actor.begin", server.runtime.Actors.Begin)
}

func (server *Server) commitActor(writer http.ResponseWriter, request *http.Request) {
	server.actorCommand(writer, request, "actor.commit", server.runtime.Actors.Commit)
}

func (server *Server) rollbackActor(writer http.ResponseWriter, request *http.Request) {
	server.actorCommand(writer, request, "actor.rollback", server.runtime.Actors.Rollback)
}

func (server *Server) actorCommand(writer http.ResponseWriter, request *http.Request, action string, command func(context.Context, string) (actor.Actor, error)) {
	started := time.Now()
	if !server.mutationsAllowed(writer) {
		return
	}
	item, err := command(request.Context(), request.PathValue("id"))
	server.audit(request, started, item.SandboxID, action, map[string]string{"actorId": request.PathValue("id")}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) executeActor(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input actor.OperationRequest
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Actors.Execute(request.Context(), request.PathValue("id"), input)
	actorView, _ := server.runtime.Actors.Get(request.Context(), request.PathValue("id"))
	server.audit(request, started, actorView.SandboxID, "actor.execute", map[string]any{"actorId": request.PathValue("id"), "operationType": input.Type, "tenantId": input.TenantID, "productId": input.ProductID, "warehouseId": input.WarehouseID}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, item)
}

func (server *Server) cancelActor(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	if !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Actors.Cancel(request.Context(), request.PathValue("id"))
	actorView, _ := server.runtime.Actors.Get(request.Context(), request.PathValue("id"))
	server.audit(request, started, actorView.SandboxID, "actor.cancel", map[string]string{"actorId": request.PathValue("id")}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) closeActor(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	if !server.mutationsAllowed(writer) {
		return
	}
	view, _ := server.runtime.Actors.Get(request.Context(), request.PathValue("id"))
	item, err := server.runtime.Actors.CloseActor(request.Context(), request.PathValue("id"))
	server.audit(request, started, view.SandboxID, "actor.close", map[string]string{"actorId": request.PathValue("id")}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) getActorOperation(writer http.ResponseWriter, request *http.Request) {
	item, err := server.runtime.Actors.GetOperation(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) locks(writer http.ResponseWriter, request *http.Request) {
	snapshot, err := server.runtime.Actors.ObserveLocks(request.Context())
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, snapshot)
}

func (server *Server) workloadPresets(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, workload.Presets())
}

func (server *Server) listWorkloads(writer http.ResponseWriter, request *http.Request) {
	items, err := server.runtime.Workloads.List(request.Context(), request.URL.Query().Get("sandboxId"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, items)
}

func (server *Server) startWorkload(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input workload.Config
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Workloads.Start(request.Context(), input)
	server.audit(request, started, input.SandboxID, "workload.start", map[string]any{"preset": input.Preset, "workers": input.Workers, "durationSeconds": input.WarmupSeconds + input.MeasurementSeconds + input.CooldownSeconds, "heavy": input.Heavy}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, item)
}

func (server *Server) getWorkload(writer http.ResponseWriter, request *http.Request) {
	item, err := server.runtime.Workloads.Get(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) cancelWorkload(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	if !server.mutationsAllowed(writer) {
		return
	}
	var input struct {
		Reason string `json:"reason"`
	}
	if request.ContentLength != 0 {
		if err := decodeJSON(writer, request, &input); err != nil {
			return
		}
	}
	item, err := server.runtime.Workloads.Cancel(request.Context(), request.PathValue("id"), input.Reason)
	server.audit(request, started, item.SandboxID, "workload.cancel", map[string]string{"workloadId": request.PathValue("id"), "reason": input.Reason}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) monitoringSnapshot(writer http.ResponseWriter, request *http.Request) {
	snapshot, err := server.runtime.Monitoring.Snapshot(request.Context(), request.URL.Query().Get("sandboxId"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, snapshot)
}

func (server *Server) startQuery(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input querylab.Request
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Queries.Start(request.Context(), input)
	server.audit(request, started, input.SandboxID, "query.start", map[string]any{"mode": input.Mode, "sqlDigest": item.SQLDigest, "sqlPreview": item.SQLPreview, "explain": input.Explain, "analyze": input.Analyze}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, item)
}

func (server *Server) getQuery(writer http.ResponseWriter, request *http.Request) {
	item, err := server.runtime.Queries.Get(request.Context(), request.PathValue("id"))
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) cancelQuery(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	if !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Queries.Cancel(request.Context(), request.PathValue("id"))
	server.audit(request, started, item.SandboxID, "query.cancel", map[string]string{"queryId": request.PathValue("id")}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) createIndex(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input querylab.CreateIndexRequest
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	item, err := server.runtime.Queries.CreateIndex(request.Context(), input)
	server.audit(request, started, input.SandboxID, "index.create", map[string]any{"table": input.Table, "name": input.Name, "method": input.Method, "columns": input.Columns, "concurrent": input.Concurrent}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, item)
}

func (server *Server) dropIndex(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	var input querylab.DropIndexRequest
	if err := decodeJSON(writer, request, &input); err != nil || !server.mutationsAllowed(writer) {
		return
	}
	input.Name = request.PathValue("name")
	item, err := server.runtime.Queries.DropIndex(request.Context(), input)
	server.audit(request, started, input.SandboxID, "index.drop", map[string]string{"name": input.Name}, err)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) emergencyStop(writer http.ResponseWriter, request *http.Request) {
	started := time.Now()
	result := server.runtime.EmergencyStop(request.Context())
	server.audit(request, started, "", "emergency_stop", map[string]bool{"requested": true}, nil)
	writeJSON(writer, http.StatusOK, result)
}

func (server *Server) events(writer http.ResponseWriter, request *http.Request) {
	flusher, ok := writer.(http.Flusher)
	if !ok {
		writeAPIError(writer, http.StatusInternalServerError, "stream_unsupported", "Streaming is not supported by this server.")
		return
	}
	lastID := int64(0)
	if value := request.Header.Get("Last-Event-ID"); value != "" {
		lastID, _ = strconv.ParseInt(value, 10, 64)
	} else if value := request.URL.Query().Get("lastEventId"); value != "" {
		lastID, _ = strconv.ParseInt(value, 10, 64)
	}
	backlog, stream, cancel, err := server.runtime.Control.Subscribe(request.Context(), lastID)
	if err != nil {
		server.writeError(writer, err)
		return
	}
	defer cancel()
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	writer.WriteHeader(http.StatusOK)
	for _, event := range backlog {
		if err := writeEvent(writer, event); err != nil {
			return
		}
	}
	flusher.Flush()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-request.Context().Done():
			return
		case event, open := <-stream:
			if !open || writeEvent(writer, event) != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(writer, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func writeEvent(writer http.ResponseWriter, event control.Event) error {
	encoded, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(writer, "id: %d\nevent: %s\ndata: %s\n\n", event.ID, event.Type, encoded)
	return err
}

func (server *Server) mutationsAllowed(writer http.ResponseWriter) bool {
	if server.runtime != nil && server.runtime.IsStopping() {
		writeAPIError(writer, http.StatusServiceUnavailable, "emergency_stop_in_progress", "The control plane is cleaning up managed operations.")
		return false
	}
	return true
}

func (server *Server) audit(request *http.Request, started time.Time, sandboxID, action string, parameters any, operationErr error) {
	if server.runtime == nil {
		return
	}
	outcome, code := "succeeded", ""
	if operationErr != nil {
		outcome, code = "failed", errorCode(operationErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.runtime.Control.Audit(ctx, control.AuditRecord{
		SandboxID: sandboxID, Action: action, Source: requestSource(request), Parameters: parameters,
		Outcome: outcome, ErrorCode: code, StartedAt: started,
	}); err != nil {
		server.logger.Error("write mutation audit", "action", action, "error", err)
	}
}

func requestSource(request *http.Request) string {
	switch value := strings.ToLower(request.Header.Get("X-Lab-Source")); value {
	case "dashboard", "cli", "http":
		return value
	default:
		return "http"
	}
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_request", "Request body must be valid JSON with known fields.")
		return err
	}
	return nil
}

func (server *Server) writeError(writer http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "The lab could not complete the operation."

	switch {
	case errors.Is(err, sandbox.ErrLabMarkerMissing):
		status, code, message = http.StatusServiceUnavailable, "lab_not_initialized", "The database is not initialized as a lab."
	case errors.Is(err, sandbox.ErrUnknownProfile):
		status, code, message = http.StatusBadRequest, "unknown_profile", err.Error()
	case errors.Is(err, sandbox.ErrInvalidKind):
		status, code, message = http.StatusBadRequest, "invalid_kind", err.Error()
	case errors.Is(err, sandbox.ErrConfirmation):
		status, code, message = http.StatusConflict, "confirmation_required", err.Error()
	case errors.Is(err, sandbox.ErrSandboxNotFound):
		status, code, message = http.StatusNotFound, "sandbox_not_found", err.Error()
	case errors.Is(err, platform.ErrSandboxBusy):
		status, code, message = http.StatusConflict, "sandbox_busy", err.Error()
	case errors.Is(err, platform.ErrExperimentNotCancellable):
		status, code, message = http.StatusConflict, "experiment_not_cancellable", err.Error()
	case errors.Is(err, scenarioexecution.ErrAlreadyRunning):
		status, code, message = http.StatusConflict, "scenario_already_running", err.Error()
	case errors.Is(err, composer.ErrAlreadyRunning):
		status, code, message = http.StatusConflict, "composition_already_running", err.Error()
	case errors.Is(err, composer.ErrInvalidComposition):
		status, code, message = http.StatusBadRequest, "invalid_composition", err.Error()
	case errors.Is(err, scenario.ErrUnknownScenario), errors.Is(err, scenario.ErrNotImplemented):
		status, code, message = http.StatusBadRequest, "invalid_scenario", err.Error()
	case errors.Is(err, actor.ErrNotFound), errors.Is(err, workload.ErrNotFound), errors.Is(err, querylab.ErrNotFound), errors.Is(err, control.ErrNotFound):
		status, code, message = http.StatusNotFound, "not_found", err.Error()
	case errors.Is(err, actor.ErrInvalidState), errors.Is(err, actor.ErrOperationPending), errors.Is(err, actor.ErrActorLimit):
		status, code, message = http.StatusConflict, errorCode(err), err.Error()
	case errors.Is(err, workload.ErrInvalidConfig), errors.Is(err, querylab.ErrInvalidMode), errors.Is(err, querylab.ErrUnsafeQuery), errors.Is(err, actor.ErrUnsafeSQL):
		status, code, message = http.StatusBadRequest, errorCode(err), err.Error()
	case errors.Is(err, querylab.ErrIndexNotFound):
		status, code, message = http.StatusNotFound, "index_not_found", err.Error()
	}
	if status == http.StatusInternalServerError {
		server.logger.Error("API operation failed", "error", err)
	}
	writeAPIError(writer, status, code, message)
}

func errorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, actor.ErrInvalidState):
		return "invalid_actor_state"
	case errors.Is(err, actor.ErrOperationPending):
		return "actor_operation_pending"
	case errors.Is(err, actor.ErrActorLimit):
		return "actor_limit"
	case errors.Is(err, workload.ErrInvalidConfig):
		return "invalid_workload"
	case errors.Is(err, querylab.ErrUnsafeQuery), errors.Is(err, actor.ErrUnsafeSQL):
		return "unsafe_sql"
	case errors.Is(err, querylab.ErrInvalidMode):
		return "invalid_query_mode"
	default:
		return "operation_failed"
	}
}

func writeAPIError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
