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

	"github.com/ysbc1247/postgres-consistency-lab/internal/api"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

type fakeSandboxes struct {
	items []sandbox.Sandbox
}

func (fake *fakeSandboxes) Create(_ context.Context, request sandbox.CreateRequest) (sandbox.Sandbox, error) {
	created := sandbox.Sandbox{
		ID:          "sbx_test",
		SchemaName:  "lab_sbx_test",
		DisplayName: request.DisplayName,
		Kind:        request.Kind,
		Profile:     request.Profile,
		Status:      "ready",
		Seed:        request.Seed,
	}
	fake.items = append(fake.items, created)
	return created, nil
}

func (fake *fakeSandboxes) List(context.Context) ([]sandbox.Sandbox, error) {
	return fake.items, nil
}

func (fake *fakeSandboxes) Delete(_ context.Context, id string) error {
	if id != "sbx_test" {
		return sandbox.ErrSandboxNotFound
	}
	fake.items = nil
	return nil
}

func (fake *fakeSandboxes) InspectSchema(_ context.Context, id string) (sandbox.SchemaSummary, error) {
	if id != "sbx_test" {
		return sandbox.SchemaSummary{}, sandbox.ErrSandboxNotFound
	}
	return sandbox.SchemaSummary{SandboxID: id, Tables: 11, Indexes: 24, Functions: 3}, nil
}

func TestProfilesAreAvailableWithoutMutation(t *testing.T) {
	t.Parallel()

	handler := api.NewServer(&fakeSandboxes{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/profiles", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	var profiles []sandbox.Profile
	if err := json.NewDecoder(response.Body).Decode(&profiles); err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 2 || profiles[1].Name != "local" {
		t.Fatalf("profiles = %+v, want smoke and local", profiles)
	}
}

func TestCreateInspectAndDeleteSandbox(t *testing.T) {
	t.Parallel()

	fake := &fakeSandboxes{}
	handler := api.NewServer(fake, slog.New(slog.NewTextHandler(io.Discard, nil)))

	body := bytes.NewBufferString(`{"displayName":"API basic","kind":"basic","profile":"smoke","seed":42}`)
	create := httptest.NewRequest(http.MethodPost, "/api/v1/sandboxes", body)
	created := httptest.NewRecorder()
	handler.ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201; body = %s", created.Code, created.Body.String())
	}

	inspect := httptest.NewRequest(http.MethodGet, "/api/v1/sandboxes/sbx_test/schema", nil)
	inspected := httptest.NewRecorder()
	handler.ServeHTTP(inspected, inspect)
	if inspected.Code != http.StatusOK {
		t.Fatalf("inspect status = %d, want 200", inspected.Code)
	}

	remove := httptest.NewRequest(http.MethodDelete, "/api/v1/sandboxes/sbx_test", nil)
	removed := httptest.NewRecorder()
	handler.ServeHTTP(removed, remove)
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", removed.Code)
	}
}
