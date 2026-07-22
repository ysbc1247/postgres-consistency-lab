//go:build integration

package lab_test

import (
	"context"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/lab"
)

func TestLostUpdateReproductionAndAtomicFix(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	service := lab.New(pool)

	for iteration := 1; iteration <= 10; iteration++ {
		broken, err := service.Run(ctx, "tx-lost-update", "broken")
		if err != nil {
			t.Fatalf("iteration %d: %v", iteration, err)
		}
		if broken.FinalBalance != 110 || broken.InvariantHolds || !broken.ExpectationMet {
			t.Fatalf("iteration %d: broken result = %+v; want deterministic lost update at balance 110", iteration, broken)
		}
	}

	atomic, err := service.Run(ctx, "tx-lost-update", "atomic")
	if err != nil {
		t.Fatal(err)
	}
	if atomic.FinalBalance != 120 || !atomic.InvariantHolds || !atomic.ExpectationMet {
		t.Fatalf("atomic result = %+v; want preserved balance 120", atomic)
	}

	for _, strategy := range []string{"optimistic_version", "select_for_update", "serializable_retry"} {
		result, err := service.Run(ctx, "tx-lost-update", strategy)
		if err != nil {
			t.Fatalf("%s: %v", strategy, err)
		}
		if result.FinalBalance != 120 || !result.InvariantHolds || !result.ExpectationMet {
			t.Fatalf("%s result = %+v; want preserved balance 120", strategy, result)
		}
		if strategy == "serializable_retry" && (result.Retries != 1 || result.SQLStates["40001"] != 1) {
			t.Fatalf("serializable result = %+v; want one 40001 retry", result)
		}
	}
}
