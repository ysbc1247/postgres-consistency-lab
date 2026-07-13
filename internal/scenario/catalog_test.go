package scenario_test

import (
	"testing"

	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
)

func TestCatalogHasUniqueStableIDs(t *testing.T) {
	t.Parallel()

	seen := make(map[string]struct{})
	for _, metadata := range scenario.List() {
		if metadata.ID == "" {
			t.Fatal("catalog contains an empty scenario ID")
		}
		if _, exists := seen[metadata.ID]; exists {
			t.Fatalf("duplicate scenario ID %q", metadata.ID)
		}
		seen[metadata.ID] = struct{}{}
	}
}

func TestFirstMilestoneCoversCoreFamilies(t *testing.T) {
	t.Parallel()

	families := make(map[string]bool)
	for _, metadata := range scenario.List() {
		families[metadata.Family] = true
	}
	for _, required := range []string{"transaction", "lock", "index"} {
		if !families[required] {
			t.Fatalf("catalog does not include %q scenarios", required)
		}
	}
}

func TestOnlyLostUpdateIsInitiallyImplemented(t *testing.T) {
	t.Parallel()

	var implemented []string
	for _, metadata := range scenario.List() {
		if metadata.Status == scenario.StatusImplemented {
			implemented = append(implemented, metadata.ID)
		}
	}
	if len(implemented) != 1 || implemented[0] != "tx-lost-update" {
		t.Fatalf("implemented scenarios = %v, want [tx-lost-update]", implemented)
	}
}
