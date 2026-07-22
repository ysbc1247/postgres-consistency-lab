package visualization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/monitoring"
	"github.com/ysbc1247/postgres-consistency-lab/internal/workload"
)

const (
	maxReplayEvents  = 500
	sampleIntervalMS = 1_000
)

type MeasurementScope struct {
	SandboxID          string `json:"sandboxId"`
	ExperimentID       string `json:"experimentId"`
	DatabaseCounters   string `json:"databaseCounters"`
	RelationStatistics string `json:"relationStatistics"`
	MissingValues      string `json:"missingValues"`
}

type PhaseRange struct {
	ID         string    `json:"id"`
	Label      string    `json:"label"`
	Kind       string    `json:"kind"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
}

type TimelineEvent struct {
	ID         int64           `json:"id"`
	Type       string          `json:"type"`
	Category   string          `json:"category"`
	Label      string          `json:"label"`
	OccurredAt time.Time       `json:"occurredAt"`
	Payload    json.RawMessage `json:"payload"`
}

type Replay struct {
	CollectedAt        time.Time            `json:"collectedAt"`
	PostgreSQLVersion  string               `json:"postgresqlVersion"`
	SamplingIntervalMS int                  `json:"samplingIntervalMs"`
	Scope              MeasurementScope     `json:"scope"`
	Experiment         control.Experiment   `json:"experiment"`
	Phases             []PhaseRange         `json:"phases"`
	Events             []TimelineEvent      `json:"events"`
	Artifacts          []control.Artifact   `json:"artifacts"`
	PlanArtifacts      []control.Artifact   `json:"planArtifacts"`
	Workload           *workload.Run        `json:"workload,omitempty"`
	LockSnapshots      []actor.LockSnapshot `json:"lockSnapshots"`
	Live               *monitoring.Snapshot `json:"live,omitempty"`
	Unavailable        []string             `json:"unavailable"`
}

type Service struct {
	pool       *pgxpool.Pool
	control    *control.Store
	workloads  *workload.Manager
	monitoring *monitoring.Service
}

func NewService(pool *pgxpool.Pool, store *control.Store, workloads *workload.Manager, observations *monitoring.Service) *Service {
	return &Service{pool: pool, control: store, workloads: workloads, monitoring: observations}
}

func (service *Service) Replay(ctx context.Context, experimentID string) (Replay, error) {
	experiment, err := service.control.GetExperiment(ctx, experimentID)
	if err != nil {
		return Replay{}, err
	}
	events, err := service.control.ListExperimentEvents(ctx, experimentID, maxReplayEvents)
	if err != nil {
		return Replay{}, err
	}
	artifacts, err := service.control.ListArtifacts(ctx, experimentID)
	if err != nil {
		return Replay{}, err
	}
	var version string
	if err := service.pool.QueryRow(ctx, "select current_setting('server_version')").Scan(&version); err != nil {
		return Replay{}, fmt.Errorf("read PostgreSQL version for replay: %w", err)
	}

	replay := Replay{
		CollectedAt: time.Now(), PostgreSQLVersion: version, SamplingIntervalMS: sampleIntervalMS,
		Scope: MeasurementScope{
			SandboxID: experiment.SandboxID, ExperimentID: experiment.ID,
			DatabaseCounters:   "cluster-wide cumulative PostgreSQL counters and experiment deltas",
			RelationStatistics: "sandbox-scoped PostgreSQL catalog statistics",
			MissingValues:      "omitted evidence is unavailable, never inferred as zero",
		},
		Experiment: experiment, Artifacts: artifacts,
		Events: make([]TimelineEvent, 0, len(events)), PlanArtifacts: make([]control.Artifact, 0),
		LockSnapshots: make([]actor.LockSnapshot, 0), Unavailable: make([]string, 0),
	}
	for _, event := range events {
		replay.Events = append(replay.Events, timelineEvent(event))
		if snapshot, ok := lockSnapshot(event); ok {
			replay.LockSnapshots = append(replay.LockSnapshots, snapshot)
		}
	}
	for _, artifact := range artifacts {
		if artifact.Type == "query_plan" {
			replay.PlanArtifacts = append(replay.PlanArtifacts, artifact)
		}
	}
	if run, err := service.workloads.GetByExperiment(ctx, experimentID); err == nil {
		replay.Workload = &run
	} else if !errors.Is(err, workload.ErrNotFound) {
		return Replay{}, err
	}
	replay.Phases = phaseRanges(experiment, replay.Workload)

	if experiment.Status == "created" || experiment.Status == "running" || experiment.Status == "cancelling" {
		if snapshot, err := service.monitoring.Snapshot(ctx, experiment.SandboxID); err == nil {
			replay.Live = &snapshot
		}
	}
	if replay.Workload == nil || len(replay.Workload.Samples) == 0 {
		replay.Unavailable = append(replay.Unavailable, "workload metric samples")
	}
	if len(replay.LockSnapshots) == 0 {
		replay.Unavailable = append(replay.Unavailable, "historical lock snapshots")
	}
	if len(replay.PlanArtifacts) == 0 {
		replay.Unavailable = append(replay.Unavailable, "query plan artifacts")
	}
	return replay, nil
}

func timelineEvent(event control.Event) TimelineEvent {
	category, label := "lifecycle", event.Type
	switch event.Type {
	case "actor.operation.started", "actor.operation.completed", "actor.status.changed":
		category, label = "actor", event.Type
	case "lock.graph.changed", "lock.snapshot.captured":
		category, label = "lock", "Lock evidence captured"
	case "composer.barrier.arrived":
		category, label = "barrier", "Actor reached barrier"
	case "composer.barrier.released":
		category, label = "barrier", "Barrier released"
	case "composer.step.completed":
		category, label = "transaction", "Composition step completed"
	case "workload.metrics.sampled":
		category, label = "metric", "Workload sample"
	case "workload.status.changed":
		category, label = "phase", "Workload phase changed"
	case "schema.operation.completed":
		category, label = "index", "Schema operation completed"
	case "safety.limit.reached":
		category, label = "warning", "Safety limit reached"
	case "emergency_stop.completed":
		category, label = "cancelled", "Emergency stop completed"
	case "experiment.status.changed":
		category, label = "lifecycle", "Experiment status changed"
	}
	return TimelineEvent{ID: event.ID, Type: event.Type, Category: category, Label: label, OccurredAt: event.OccurredAt, Payload: event.Payload}
}

func lockSnapshot(event control.Event) (actor.LockSnapshot, bool) {
	var candidate json.RawMessage
	switch event.Type {
	case "lock.snapshot.captured":
		var payload struct {
			Snapshot json.RawMessage `json:"snapshot"`
		}
		if json.Unmarshal(event.Payload, &payload) != nil {
			return actor.LockSnapshot{}, false
		}
		candidate = payload.Snapshot
	case "composer.step.completed":
		var payload struct {
			Evidence json.RawMessage `json:"evidence"`
		}
		if json.Unmarshal(event.Payload, &payload) != nil {
			return actor.LockSnapshot{}, false
		}
		candidate = payload.Evidence
	default:
		return actor.LockSnapshot{}, false
	}
	if len(candidate) == 0 || string(candidate) == "null" {
		return actor.LockSnapshot{}, false
	}
	var snapshot actor.LockSnapshot
	if json.Unmarshal(candidate, &snapshot) != nil || snapshot.CollectedAt.IsZero() {
		return actor.LockSnapshot{}, false
	}
	return snapshot, true
}

func phaseRanges(experiment control.Experiment, run *workload.Run) []PhaseRange {
	finished := time.Now()
	if experiment.FinishedAt != nil {
		finished = *experiment.FinishedAt
	}
	started := experiment.CreatedAt
	if experiment.StartedAt != nil {
		started = *experiment.StartedAt
	}
	ranges := make([]PhaseRange, 0)
	if started.After(experiment.CreatedAt) {
		ranges = append(ranges, PhaseRange{ID: "setup", Label: "Setup", Kind: "setup", StartedAt: experiment.CreatedAt, FinishedAt: started})
	}
	if run == nil || len(run.Samples) == 0 {
		if finished.Before(started) {
			finished = started
		}
		return append(ranges, PhaseRange{ID: "active", Label: "Active run", Kind: "measurement", StartedAt: started, FinishedAt: finished})
	}
	samples := append([]workload.Sample(nil), run.Samples...)
	sort.Slice(samples, func(i, j int) bool { return samples[i].SampledAt.Before(samples[j].SampledAt) })
	segmentStart, phase := started, samples[0].Phase
	for index := 1; index < len(samples); index++ {
		if samples[index].Phase == phase {
			continue
		}
		ranges = append(ranges, PhaseRange{ID: fmt.Sprintf("%s-%d", phase, len(ranges)), Label: phaseLabel(phase), Kind: phaseKind(phase), StartedAt: segmentStart, FinishedAt: samples[index].SampledAt})
		segmentStart, phase = samples[index].SampledAt, samples[index].Phase
	}
	if finished.Before(segmentStart) {
		finished = segmentStart
	}
	ranges = append(ranges, PhaseRange{ID: fmt.Sprintf("%s-%d", phase, len(ranges)), Label: phaseLabel(phase), Kind: phaseKind(phase), StartedAt: segmentStart, FinishedAt: finished})
	return ranges
}

func phaseLabel(phase string) string {
	switch phase {
	case "warmup":
		return "Warm-up"
	case "measurement":
		return "Measurement"
	case "cooldown":
		return "Recovery"
	default:
		return phase
	}
}

func phaseKind(phase string) string {
	if phase == "cooldown" {
		return "recovery"
	}
	return phase
}
