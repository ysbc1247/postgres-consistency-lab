package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

type sandboxService interface {
	Create(context.Context, sandbox.CreateRequest) (sandbox.Sandbox, error)
	List(context.Context) ([]sandbox.Sandbox, error)
	Delete(context.Context, string) error
	InspectSchema(context.Context, string) (sandbox.SchemaSummary, error)
}

type Server struct {
	sandboxes sandboxService
	logger    *slog.Logger
}

func NewServer(sandboxes sandboxService, logger *slog.Logger) http.Handler {
	server := &Server{sandboxes: sandboxes, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", server.health)
	mux.HandleFunc("GET /api/v1/profiles", server.listProfiles)
	mux.HandleFunc("GET /api/v1/sandboxes", server.listSandboxes)
	mux.HandleFunc("POST /api/v1/sandboxes", server.createSandbox)
	mux.HandleFunc("GET /api/v1/sandboxes/{id}/schema", server.inspectSandbox)
	mux.HandleFunc("DELETE /api/v1/sandboxes/{id}", server.deleteSandbox)
	return mux
}

func (server *Server) health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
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
	var input sandbox.CreateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_request", "Request body must be valid sandbox JSON.")
		return
	}

	created, err := server.sandboxes.Create(request.Context(), input)
	if err != nil {
		server.writeError(writer, err)
		return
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

func (server *Server) deleteSandbox(writer http.ResponseWriter, request *http.Request) {
	if err := server.sandboxes.Delete(request.Context(), request.PathValue("id")); err != nil {
		server.writeError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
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
	}
	if status == http.StatusInternalServerError {
		server.logger.Error("API operation failed", "error", err)
	}
	writeAPIError(writer, status, code, message)
}

func writeAPIError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": message,
		},
	})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
