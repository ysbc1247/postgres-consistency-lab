package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ysbc1247/postgres-consistency-lab/internal/cli"
)

func TestListDoesNotRequireDatabase(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := cli.Run(context.Background(), []string{"list"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tx-lost-update") {
		t.Fatalf("list output does not contain tx-lost-update: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "implemented") {
		t.Fatalf("list output does not expose implementation status: %q", stdout.String())
	}
}

func TestUnknownCommandReturnsUsageError(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := cli.Run(context.Background(), []string{"unknown"}, &stdout, &stderr)

	if exitCode != 2 {
		t.Fatalf("exit code = %d, want 2", exitCode)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr does not explain the error: %q", stderr.String())
	}
}

func TestPlannedScenarioFailsBeforeDatabaseConnection(t *testing.T) {
	t.Parallel()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := cli.Run(
		context.Background(),
		[]string{"run", "tx-idempotency-race"},
		&stdout,
		&stderr,
	)

	if exitCode != 2 {
		t.Fatalf("exit code = %d, want 2; stderr = %q", exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), "not implemented") {
		t.Fatalf("stderr does not explain planned status: %q", stderr.String())
	}
}
