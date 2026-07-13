package mcpserver_test

import (
	"context"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ysbc1247/postgres-consistency-lab/internal/mcpserver"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

type fakeSandboxes struct{}

func (*fakeSandboxes) Create(_ context.Context, request sandbox.CreateRequest) (sandbox.Sandbox, error) {
	return sandbox.Sandbox{
		ID:          "sbx_mcp",
		SchemaName:  "lab_sbx_mcp",
		DisplayName: request.DisplayName,
		Kind:        request.Kind,
		Profile:     request.Profile,
		Status:      "ready",
	}, nil
}

func (*fakeSandboxes) List(context.Context) ([]sandbox.Sandbox, error) {
	return []sandbox.Sandbox{{ID: "sbx_mcp", DisplayName: "MCP sandbox"}}, nil
}

func (*fakeSandboxes) Delete(context.Context, string) error {
	return nil
}

func (*fakeSandboxes) InspectSchema(_ context.Context, id string) (sandbox.SchemaSummary, error) {
	return sandbox.SchemaSummary{SandboxID: id, Tables: 11}, nil
}

func TestServerPublishesAndCallsSandboxTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := mcpserver.New(&fakeSandboxes{})
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- server.Run(ctx, serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 5 {
		t.Fatalf("tool count = %d, want 5", len(tools.Tools))
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "lab_create_sandbox",
		Arguments: map[string]any{
			"displayName": "Created through MCP",
			"kind":        "basic",
			"profile":     "smoke",
			"seed":        42,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("MCP tool returned an error: %+v", result.Content)
	}
}
