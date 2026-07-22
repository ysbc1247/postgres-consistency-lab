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

func TestEveryCatalogEntryHasExecutableDefinitionMetadata(t *testing.T) {
	t.Parallel()

	for _, metadata := range scenario.List() {
		if metadata.Status != scenario.StatusImplemented {
			t.Fatalf("scenario %s status=%s, want implemented", metadata.ID, metadata.Status)
		}
		if metadata.Story == "" || metadata.Invariant == "" || len(metadata.Strategies) < 2 || len(metadata.Evidence) == 0 {
			t.Fatalf("scenario %s lacks complete definition metadata: %+v", metadata.ID, metadata)
		}
	}
}
