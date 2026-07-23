package workload

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestCustomSandboxQueryValidation(t *testing.T) {
	profile, ok := sandbox.LookupProfile("smoke")
	if !ok {
		t.Fatal("smoke profile not found")
	}
	config := Presets()[0].Config
	config.OperationMix = map[string]int{"custom_sandbox_query": 100}
	config.CustomSQL = "select status, count(*) from orders group by status"
	if err := validateConfig(config, profile); err != nil {
		t.Fatalf("valid custom query: %v", err)
	}
	for _, statement := range []string{"", "update orders set status = 'paid'", "select 1; select 2", strings.Repeat("x", (32<<10)+1)} {
		config.CustomSQL = statement
		if err := validateConfig(config, profile); err == nil {
			t.Fatalf("custom query %q should be rejected", statement)
		}
	}
}

func TestHistogramUsesStableNonCumulativeBuckets(t *testing.T) {
	got := histogram([]float64{0.5, 1, 1.1, 5, 50001})
	want := []int64{2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	counts := make([]int64, len(got))
	for index := range got {
		counts[index] = got[index].Count
	}
	if !reflect.DeepEqual(counts, want) {
		t.Fatalf("histogram counts = %v, want %v", counts, want)
	}
}

func TestDeltaMapOmitsUnchangedSeries(t *testing.T) {
	got := deltaMap(map[string]int64{"read": 2, "write": 1}, map[string]int64{"read": 5, "write": 1})
	if !reflect.DeepEqual(got, map[string]int64{"read": 3}) {
		t.Fatalf("delta = %v", got)
	}
}

func TestCloneRunPreservesEmptySamplesArrayContract(t *testing.T) {
	clone := cloneRun(Run{})
	if clone.Samples == nil {
		t.Fatal("cloned workload samples must be an empty slice, not nil")
	}
	payload, err := json.Marshal(clone)
	if err != nil {
		t.Fatalf("marshal cloned workload: %v", err)
	}
	if !strings.Contains(string(payload), `"samples":[]`) {
		t.Fatalf("workload payload must encode empty samples as an array: %s", payload)
	}
}
