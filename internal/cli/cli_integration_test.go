//go:build integration

package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/cli"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	scenarioexecution "github.com/ysbc1247/postgres-consistency-lab/internal/scenario/execution"
)

func TestCLIExecutesSandboxScenarioAndCleansTemporarySandbox(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := cli.Run(ctx, []string{"run", "tx-idempotency-race", "--format", "json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("CLI code=%d stderr=%q", code, stderr.String())
	}
	var report scenarioexecution.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !report.Passed || len(report.Comparisons) != 2 {
		t.Fatalf("CLI report=%+v", report)
	}
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var sandboxes int
	if err := pool.QueryRow(ctx, `select count(*) from lab_control.sandboxes where display_name = 'CLI tx-idempotency-race'`).Scan(&sandboxes); err != nil {
		t.Fatal(err)
	}
	if sandboxes != 0 {
		t.Fatalf("temporary CLI sandboxes=%d", sandboxes)
	}
}
