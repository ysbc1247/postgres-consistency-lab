//go:build integration

package sandbox_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestBasicAndCustomSandboxesCoexist(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	manager := sandbox.NewManager(pool)

	_, err = manager.Create(ctx, sandbox.CreateRequest{
		DisplayName: "unconfirmed local",
		Kind:        sandbox.KindBasic,
		Profile:     "local",
		Seed:        100,
	})
	if !errors.Is(err, sandbox.ErrConfirmation) {
		t.Fatalf("unconfirmed local create error = %v, want %v", err, sandbox.ErrConfirmation)
	}

	custom, err := manager.Create(ctx, sandbox.CreateRequest{
		DisplayName: "integration custom",
		Kind:        sandbox.KindCustom,
		Profile:     "smoke",
		Seed:        100,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = manager.Delete(context.Background(), custom.ID) }()

	basic, err := manager.Create(ctx, sandbox.CreateRequest{
		DisplayName: "integration basic",
		Kind:        sandbox.KindBasic,
		Profile:     "smoke",
		Seed:        100,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = manager.Delete(context.Background(), basic.ID) }()

	customSummary, err := manager.InspectSchema(ctx, custom.ID)
	if err != nil {
		t.Fatal(err)
	}
	if customSummary.Tables != 0 || customSummary.Functions != 0 {
		t.Fatalf("custom summary = %+v, want empty schema", customSummary)
	}

	basicSummary, err := manager.InspectSchema(ctx, basic.ID)
	if err != nil {
		t.Fatal(err)
	}
	if basicSummary.Tables != 11 {
		t.Fatalf("basic table count = %d, want 11", basicSummary.Tables)
	}
	if basicSummary.Indexes < 20 {
		t.Fatalf("basic index count = %d, want at least 20", basicSummary.Indexes)
	}
	if basicSummary.Functions != 3 {
		t.Fatalf("basic function count = %d, want 3", basicSummary.Functions)
	}
	if basicSummary.EstimatedRows < 190_000 {
		t.Fatalf("basic estimated rows = %d, want at least 190000", basicSummary.EstimatedRows)
	}

	listed, err := manager.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !containsSandbox(listed, custom.ID) || !containsSandbox(listed, basic.ID) {
		t.Fatalf("created sandboxes are missing from list: %+v", listed)
	}
}

func containsSandbox(sandboxes []sandbox.Sandbox, id string) bool {
	for _, item := range sandboxes {
		if item.ID == id {
			return true
		}
	}
	return false
}
