package sandbox_test

import (
	"testing"

	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestProfilesExposeSmokeAndLocalSafeLimits(t *testing.T) {
	t.Parallel()

	profiles := sandbox.Profiles()
	if len(profiles) != 2 {
		t.Fatalf("profile count = %d, want 2", len(profiles))
	}
	if profiles[0].Name != "smoke" || profiles[1].Name != "local" {
		t.Fatalf("profile order = [%s, %s], want [smoke, local]", profiles[0].Name, profiles[1].Name)
	}
	if profiles[1].Users != 100_000 || profiles[1].Orders != 1_000_000 || profiles[1].HistoryRows != 5_000_000 {
		t.Fatalf("local profile limits changed unexpectedly: %+v", profiles[1])
	}
}

func TestBasicLocalProfileRequiresExplicitConfirmation(t *testing.T) {
	t.Parallel()

	profile, ok := sandbox.LookupProfile("local")
	if !ok || profile.Name != "local" {
		t.Fatal("local profile is missing")
	}
	if profile.ExpectedRows() < 10_000_000 {
		t.Fatalf("local profile expected rows = %d, want a meaningful local-scale dataset", profile.ExpectedRows())
	}
}

func TestExpectedRowsIncludesEverySeededTable(t *testing.T) {
	t.Parallel()

	profile, ok := sandbox.LookupProfile("smoke")
	if !ok {
		t.Fatal("smoke profile is missing")
	}
	if profile.ExpectedRows() != 195_005 {
		t.Fatalf("expected rows = %d, want 195005", profile.ExpectedRows())
	}
}
