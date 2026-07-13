package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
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
