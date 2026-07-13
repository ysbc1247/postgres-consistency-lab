package scenario

import (
	"context"
	"errors"
)

type Status string

const (
	StatusImplemented Status = "implemented"
	StatusPlanned     Status = "planned"
)

var (
	ErrUnknownScenario = errors.New("unknown scenario")
	ErrNotImplemented  = errors.New("scenario is not implemented")
	ErrUnknownStrategy = errors.New("unknown strategy")
)

type Metadata struct {
	ID        string `json:"id"`
	Family    string `json:"family"`
	Title     string `json:"title"`
	Invariant string `json:"invariant"`
	Status    Status `json:"status"`
}

type Result struct {
	ScenarioID             string  `json:"scenarioId"`
	Strategy               string  `json:"strategy"`
	ExpectedBalance        int64   `json:"expectedBalance"`
	FinalBalance           int64   `json:"finalBalance"`
	CommittedActors        int     `json:"committedActors"`
	InvariantHolds         bool    `json:"invariantHolds"`
	ExpectedInvariantHolds bool    `json:"expectedInvariantHolds"`
	ExpectationMet         bool    `json:"expectationMet"`
	DurationMS             float64 `json:"durationMs"`
}

type Runner interface {
	Metadata() Metadata
	Strategies() []string
	Run(context.Context, string) (Result, error)
}

var catalog = []Metadata{
	{
		ID:        "tx-lost-update",
		Family:    "transaction",
		Title:     "Lost update under concurrent balance changes",
		Invariant: "All committed increments must be reflected in the final balance.",
		Status:    StatusImplemented,
	},
	{
		ID:        "tx-idempotency-race",
		Family:    "transaction",
		Title:     "Duplicate idempotency key race",
		Invariant: "One idempotency key must create at most one business side effect.",
		Status:    StatusPlanned,
	},
	{
		ID:        "lock-deadlock-order",
		Family:    "lock",
		Title:     "Deadlock caused by inconsistent row update order",
		Invariant: "Transactions that update the same rows should acquire locks in a stable order.",
		Status:    StatusPlanned,
	},
	{
		ID:        "queue-double-claim",
		Family:    "lock",
		Title:     "Queue job double-claim without SKIP LOCKED",
		Invariant: "A leased job must be owned by at most one active worker.",
		Status:    StatusPlanned,
	},
	{
		ID:        "idx-bad-composite-order",
		Family:    "index",
		Title:     "Bad composite index order for tenant time-series query",
		Invariant: "The query plan should match the access pattern and avoid unnecessary heap work.",
		Status:    StatusPlanned,
	},
}

func List() []Metadata {
	return append([]Metadata(nil), catalog...)
}

func Lookup(id string) (Metadata, bool) {
	for _, metadata := range catalog {
		if metadata.ID == id {
			return metadata, true
		}
	}
	return Metadata{}, false
}
