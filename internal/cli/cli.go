package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/lab"
	"github.com/ysbc1247/postgres-consistency-lab/internal/platform"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
	scenarioexecution "github.com/ysbc1247/postgres-consistency-lab/internal/scenario/execution"
)

const programName = "pg-consistency-lab"

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	case "list":
		return listScenarios(stdout)
	case "run":
		return runScenario(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func listScenarios(stdout io.Writer) int {
	fmt.Fprintln(stdout, "ID                         FAMILY        STATUS       TITLE")
	for _, metadata := range scenario.List() {
		fmt.Fprintf(
			stdout,
			"%-26s %-13s %-12s %s\n",
			metadata.ID,
			metadata.Family,
			metadata.Status,
			metadata.Title,
		)
	}
	return 0
}

func runScenario(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "run requires a scenario ID")
		fmt.Fprintf(stderr, "usage: %s run <scenario-id> [--strategy all|name] [--format text|json]\n", programName)
		return 2
	}

	scenarioID := args[0]
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.SetOutput(stderr)
	strategy := flags.String("strategy", "all", "strategy to run")
	format := flags.String("format", "text", "output format: text or json")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %s\n", strings.Join(flags.Args(), " "))
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "unsupported format %q; use text or json\n", *format)
		return 2
	}
	if scenarioID != "tx-lost-update" {
		if *strategy != "all" {
			fmt.Fprintln(stderr, "sandbox scenario comparisons currently run every broken and fixed strategy together; use --strategy all")
			return 2
		}
		return runSandboxScenario(ctx, scenarioID, *format, stdout, stderr)
	}

	strategies, err := selectedStrategies(lab.New(nil), scenarioID, *strategy)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	pool, err := database.OpenPool(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "connect to PostgreSQL: %v\n", err)
		return 1
	}
	defer pool.Close()

	service := lab.New(pool)
	auditStore := control.NewStore(pool)

	results := make([]scenario.Result, 0, len(strategies))
	for _, name := range strategies {
		started := time.Now()
		result, runErr := service.Run(ctx, scenarioID, name)
		outcome, errorCode := "succeeded", ""
		if runErr != nil {
			outcome, errorCode = "failed", "scenario_failed"
		}
		auditCtx, cancelAudit := context.WithTimeout(context.Background(), 2*time.Second)
		auditErr := auditStore.Audit(auditCtx, control.AuditRecord{
			Action: "scenario.run", Source: "cli", Parameters: map[string]string{
				"scenarioId": scenarioID, "strategy": name,
			}, Outcome: outcome, ErrorCode: errorCode, StartedAt: started,
		})
		cancelAudit()
		if auditErr != nil {
			fmt.Fprintf(stderr, "audit %s with strategy %s: %v\n", scenarioID, name, auditErr)
			return 1
		}
		if runErr != nil {
			fmt.Fprintf(stderr, "run %s with strategy %s: %v\n", scenarioID, name, runErr)
			return 1
		}
		results = append(results, result)
	}

	if *format == "json" {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(results); err != nil {
			fmt.Fprintf(stderr, "encode results: %v\n", err)
			return 1
		}
	} else {
		printResults(stdout, results)
	}

	for _, result := range results {
		if !result.ExpectationMet {
			return 1
		}
	}
	return 0
}

func runSandboxScenario(ctx context.Context, scenarioID, format string, stdout, stderr io.Writer) int {
	metadata, ok := scenario.Lookup(scenarioID)
	if !ok {
		fmt.Fprintf(stderr, "%v: %s\n", scenario.ErrUnknownScenario, scenarioID)
		return 2
	}
	if metadata.Status != scenario.StatusImplemented {
		fmt.Fprintf(stderr, "%v: %s\n", scenario.ErrNotImplemented, scenarioID)
		return 2
	}
	pool, err := database.OpenPool(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "connect to PostgreSQL: %v\n", err)
		return 1
	}
	runtime := platform.New(pool)
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = runtime.Close(shutdown)
		pool.Close()
	}()
	started := time.Now()
	sbx, err := runtime.Sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "CLI " + scenarioID, Kind: sandbox.KindCustom, Profile: "smoke", Seed: 42})
	if err != nil {
		fmt.Fprintf(stderr, "create CLI sandbox: %v\n", err)
		return 1
	}
	_ = runtime.Control.Audit(ctx, control.AuditRecord{SandboxID: sbx.ID, Action: "sandbox.create", Source: "cli", Parameters: map[string]string{"kind": "custom", "profile": "smoke"}, Outcome: "succeeded", StartedAt: started})
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cleanupStarted := time.Now()
		cleanupErr := runtime.DeleteSandbox(cleanupCtx, sbx.ID)
		outcome, code := "succeeded", ""
		if cleanupErr != nil {
			outcome, code = "failed", "sandbox_cleanup_failed"
		}
		_ = runtime.Control.Audit(cleanupCtx, control.AuditRecord{SandboxID: sbx.ID, Action: "sandbox.delete", Source: "cli", Parameters: map[string]string{"sandboxId": sbx.ID}, Outcome: outcome, ErrorCode: code, StartedAt: cleanupStarted})
	}()
	experiment, err := runtime.Scenarios.Start(ctx, scenarioexecution.Request{SandboxID: sbx.ID, ScenarioID: scenarioID})
	outcome, errorCode := "succeeded", ""
	if err != nil {
		outcome, errorCode = "failed", "scenario_start_failed"
	}
	_ = runtime.Control.Audit(ctx, control.AuditRecord{SandboxID: sbx.ID, Action: "scenario.start", Source: "cli", Parameters: map[string]string{"scenarioId": scenarioID}, Outcome: outcome, ErrorCode: errorCode, StartedAt: started})
	if err != nil {
		fmt.Fprintf(stderr, "start %s: %v\n", scenarioID, err)
		return 1
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		experiment, err = runtime.Control.GetExperiment(ctx, experiment.ID)
		if err != nil {
			fmt.Fprintf(stderr, "inspect %s: %v\n", scenarioID, err)
			return 1
		}
		if experiment.Status == "completed" || experiment.Status == "failed" || experiment.Status == "cancelled" {
			break
		}
		select {
		case <-ctx.Done():
			fmt.Fprintf(stderr, "run %s: %v\n", scenarioID, ctx.Err())
			return 1
		case <-ticker.C:
		}
	}
	artifacts, err := runtime.Control.ListArtifacts(ctx, experiment.ID)
	if err != nil || len(artifacts) != 1 {
		fmt.Fprintf(stderr, "load %s report: artifacts=%d error=%v\n", scenarioID, len(artifacts), err)
		return 1
	}
	var report scenarioexecution.Report
	if err := json.Unmarshal(artifacts[0].Content, &report); err != nil {
		fmt.Fprintf(stderr, "decode %s report: %v\n", scenarioID, err)
		return 1
	}
	if format == "json" {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			fmt.Fprintf(stderr, "encode %s report: %v\n", scenarioID, err)
			return 1
		}
	} else {
		fmt.Fprintf(stdout, "SCENARIO %s  PASSED %v  CLEANUP %s\n", scenarioID, report.Passed, report.Cleanup)
		fmt.Fprintln(stdout, "STRATEGY                      EXPECTED  ACTUAL  EXPECTATION  DURATION")
		for _, item := range report.Comparisons {
			fmt.Fprintf(stdout, "%-29s %-9v %-7v %-12v %.3fms\n", item.Strategy, item.ExpectedInvariantHolds, item.InvariantHolds, item.ExpectationMet, item.DurationMS)
		}
	}
	if experiment.Status != "completed" || !report.Passed {
		return 1
	}
	return 0
}

func selectedStrategies(service *lab.Service, scenarioID, requested string) ([]string, error) {
	available, err := service.Strategies(scenarioID)
	if err != nil {
		return nil, err
	}
	if requested == "all" {
		return available, nil
	}
	for _, candidate := range available {
		if requested == candidate {
			return []string{requested}, nil
		}
	}
	return nil, fmt.Errorf(
		"%w: %q for %s; available strategies: %s",
		scenario.ErrUnknownStrategy,
		requested,
		scenarioID,
		strings.Join(available, ", "),
	)
}

func printResults(stdout io.Writer, results []scenario.Result) {
	fmt.Fprintln(stdout, "STRATEGY       FINAL  EXPECTED  COMMITS  INVARIANT   EXPECTATION  DURATION")
	for _, result := range results {
		invariant := "preserved"
		if !result.InvariantHolds {
			invariant = "violated"
		}
		expectation := "met"
		if !result.ExpectationMet {
			expectation = "MISSED"
		}
		fmt.Fprintf(
			stdout,
			"%-14s %-6d %-9d %-8d %-11s %-12s %.3fms\n",
			result.Strategy,
			result.FinalBalance,
			result.ExpectedBalance,
			result.CommittedActors,
			invariant,
			expectation,
			result.DurationMS,
		)
	}
}

func printUsage(output io.Writer) {
	fmt.Fprintf(output, `%s reproduces PostgreSQL correctness failures and compares fixes.

Usage:
  %s list
  %s run <scenario-id> [--strategy all|name] [--format text|json]

Examples:
  %s list
  %s run tx-lost-update
  %s run tx-lost-update --strategy atomic --format json
`, programName, programName, programName, programName, programName, programName)
}
