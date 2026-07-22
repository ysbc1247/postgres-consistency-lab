package workload

import (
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
