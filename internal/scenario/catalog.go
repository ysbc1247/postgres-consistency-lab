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
	ID         string   `json:"id"`
	Family     string   `json:"family"`
	Title      string   `json:"title"`
	Story      string   `json:"story"`
	Invariant  string   `json:"invariant"`
	Strategies []string `json:"strategies"`
	Evidence   []string `json:"evidence"`
	Status     Status   `json:"status"`
}

type Result struct {
	ScenarioID             string         `json:"scenarioId"`
	Strategy               string         `json:"strategy"`
	ExpectedBalance        int64          `json:"expectedBalance"`
	FinalBalance           int64          `json:"finalBalance"`
	CommittedActors        int            `json:"committedActors"`
	InvariantHolds         bool           `json:"invariantHolds"`
	ExpectedInvariantHolds bool           `json:"expectedInvariantHolds"`
	ExpectationMet         bool           `json:"expectationMet"`
	DurationMS             float64        `json:"durationMs"`
	Retries                int            `json:"retries,omitempty"`
	SQLStates              map[string]int `json:"sqlstates,omitempty"`
}

type Runner interface {
	Metadata() Metadata
	Strategies() []string
	Run(context.Context, string) (Result, error)
}

var catalog = []Metadata{
	{
		ID:         "tx-lost-update",
		Family:     "transaction",
		Title:      "Lost update under concurrent balance changes",
		Story:      "Two requests read one balance, compute independently, and overwrite a committed increment.",
		Invariant:  "All committed increments must be reflected in the final balance.",
		Strategies: []string{"broken", "atomic", "optimistic_version", "select_for_update", "serializable_retry"},
		Evidence:   []string{"final balance", "commits", "retries", "SQLSTATE"},
		Status:     StatusImplemented,
	},
	{
		ID:         "tx-write-skew",
		Family:     "transaction",
		Title:      "Write skew across independently protected rows",
		Story:      "Two doctors independently go off call after both observe another doctor available.",
		Invariant:  "At least one qualified row must remain available after concurrent decisions.",
		Strategies: []string{"broken_repeatable_read", "serializable_retry"},
		Evidence:   []string{"on-call rows", "serialization failures", "retries"},
		Status:     StatusImplemented,
	},
	{
		ID:         "tx-capacity-phantom",
		Family:     "transaction",
		Title:      "Capacity race caused by a phantom insert",
		Story:      "Two reservation requests both observe spare capacity and insert concurrently.",
		Invariant:  "Committed reservations must never exceed the configured capacity.",
		Strategies: []string{"broken_check_then_insert", "locked_capacity_counter"},
		Evidence:   []string{"reservation count", "capacity", "commits"},
		Status:     StatusImplemented,
	},
	{
		ID:         "tx-idempotency-race",
		Family:     "transaction",
		Title:      "Duplicate idempotency key race",
		Story:      "Two retries with one idempotency key attempt the same business side effect.",
		Invariant:  "One idempotency key must create at most one business side effect.",
		Strategies: []string{"broken_check_then_insert", "unique_ledger"},
		Evidence:   []string{"ledger rows", "side-effect rows", "unique conflicts"},
		Status:     StatusImplemented,
	},
	{
		ID:         "lock-deadlock-order",
		Family:     "lock",
		Title:      "Deadlock caused by inconsistent row update order",
		Story:      "Two transfers lock the same pair of rows in opposite order.",
		Invariant:  "Transactions that update the same rows should acquire locks in a stable order.",
		Strategies: []string{"opposite_order", "stable_order"},
		Evidence:   []string{"SQLSTATE 40P01", "victim", "commits"},
		Status:     StatusImplemented,
	},
	{
		ID:         "lock-hot-row-contention",
		Family:     "lock",
		Title:      "Hot inventory row contention",
		Story:      "Many checkout workers update one inventory counter at the same time.",
		Invariant:  "Concurrent inventory changes remain correct while lock latency stays measurable.",
		Strategies: []string{"broken_read_modify_write", "atomic_update"},
		Evidence:   []string{"final counter", "expected counter", "latency"},
		Status:     StatusImplemented,
	},
	{
		ID:         "queue-double-claim",
		Family:     "lock",
		Title:      "Queue job double-claim without SKIP LOCKED",
		Story:      "Two workers select one ready job before either records its lease.",
		Invariant:  "A leased job must be owned by at most one active worker.",
		Strategies: []string{"broken_unlocked_select", "skip_locked_claim"},
		Evidence:   []string{"claim history", "worker ownership", "job state"},
		Status:     StatusImplemented,
	},
	{
		ID:         "queue-skip-locked",
		Family:     "lock",
		Title:      "Concurrent queue claim with SKIP LOCKED",
		Story:      "A worker holding the first job must not prevent another worker from claiming independent work.",
		Invariant:  "Each ready job is claimed once without serializing independent workers.",
		Strategies: []string{"blocking_for_update", "for_update_skip_locked"},
		Evidence:   []string{"lock timeout", "claimed job IDs", "worker progress"},
		Status:     StatusImplemented,
	},
	{
		ID:         "queue-stuck-lease",
		Family:     "lock",
		Title:      "Stuck queue lease and bounded recovery",
		Story:      "A worker dies after leasing a job and never marks it ready again.",
		Invariant:  "Expired leases become claimable without stealing live work.",
		Strategies: []string{"broken_ready_only", "expired_lease_recovery"},
		Evidence:   []string{"lease age", "claimed rows", "new lease token"},
		Status:     StatusImplemented,
	},
	{
		ID:         "idx-bad-composite-order",
		Family:     "index",
		Title:      "Bad composite index order for tenant time-series query",
		Story:      "A tenant order feed has an index whose leading column does not match the filter.",
		Invariant:  "The query plan should match the access pattern and avoid unnecessary heap work.",
		Strategies: []string{"wrong_column_order", "tenant_time_order"},
		Evidence:   []string{"plan nodes", "index name", "buffers", "execution time"},
		Status:     StatusImplemented,
	},
	{
		ID:         "idx-partial-comparison",
		Family:     "index",
		Title:      "Partial index predicate comparison",
		Story:      "A small active subset is queried repeatedly inside a much larger history table.",
		Invariant:  "The predicate-index contract must match the production query filter.",
		Strategies: []string{"full_status_index", "partial_pending_index"},
		Evidence:   []string{"plan nodes", "index bytes", "buffers"},
		Status:     StatusImplemented,
	},
	{
		ID:         "idx-covering-comparison",
		Family:     "index",
		Title:      "Covering index and heap-access comparison",
		Story:      "An API list query repeatedly fetches one projected value from heap pages.",
		Invariant:  "Included columns reduce heap work only when visibility and access patterns allow it.",
		Strategies: []string{"non_covering_index", "covering_include_index"},
		Evidence:   []string{"Index Scan", "Index Only Scan", "heap fetches", "buffers"},
		Status:     StatusImplemented,
	},
	{
		ID:         "idx-write-amplification",
		Family:     "index",
		Title:      "Index write-amplification under OLTP traffic",
		Story:      "A write-heavy table accumulates secondary indexes added for speculative reads.",
		Invariant:  "Read gains are evaluated against measured WAL, size, and write-latency cost.",
		Strategies: []string{"minimal_indexes", "five_secondary_indexes"},
		Evidence:   []string{"insert latency", "WAL bytes", "index bytes"},
		Status:     StatusImplemented,
	},
	{
		ID:         "event-missing-after-commit",
		Family:     "event",
		Title:      "Committed business row with a missing event",
		Story:      "A business transaction commits and the following process-local publish fails.",
		Invariant:  "Every committed business transition eventually has one publishable event.",
		Strategies: []string{"commit_then_publish", "transactional_outbox"},
		Evidence:   []string{"business rows", "outbox rows", "event gap"},
		Status:     StatusImplemented,
	},
	{
		ID:         "event-transactional-outbox",
		Family:     "event",
		Title:      "Transactional outbox atomicity fix",
		Story:      "Business state and its event record must survive or roll back together.",
		Invariant:  "The business row and its outbox record commit or roll back together.",
		Strategies: []string{"split_transactions", "same_transaction"},
		Evidence:   []string{"rollback state", "committed state", "outbox parity"},
		Status:     StatusImplemented,
	},
	{
		ID:         "event-idempotent-consumer",
		Family:     "event",
		Title:      "Duplicate delivery with idempotent consumer",
		Story:      "A consumer crashes after applying a side effect and receives the event again.",
		Invariant:  "Repeated delivery produces at most one business side effect.",
		Strategies: []string{"broken_at_least_once", "idempotent_consumer_ledger"},
		Evidence:   []string{"deliveries", "side effects", "consumer ledger"},
		Status:     StatusImplemented,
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
