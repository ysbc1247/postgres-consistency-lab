package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/lab"
	"github.com/ysbc1247/postgres-consistency-lab/internal/scenario"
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

	results := make([]scenario.Result, 0, len(strategies))
	for _, name := range strategies {
		result, runErr := service.Run(ctx, scenarioID, name)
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
