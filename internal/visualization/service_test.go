package visualization

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/workload"
)

func TestPhaseRangesAnnotateSetupLoadAndRecovery(t *testing.T) {
	base := time.Date(2026, 7, 22, 2, 0, 0, 0, time.UTC)
	started, finished := base.Add(time.Second), base.Add(5*time.Second)
	experiment := control.Experiment{CreatedAt: base, StartedAt: &started, FinishedAt: &finished}
	run := workload.Run{Samples: []workload.Sample{
		{Phase: "warmup", SampledAt: base.Add(1500 * time.Millisecond)},
		{Phase: "measurement", SampledAt: base.Add(2 * time.Second)},
		{Phase: "measurement", SampledAt: base.Add(3 * time.Second)},
		{Phase: "cooldown", SampledAt: base.Add(4 * time.Second)},
	}}

	ranges := phaseRanges(experiment, &run)
	if len(ranges) != 4 {
		t.Fatalf("expected setup plus three workload phases, got %#v", ranges)
	}
	want := []struct{ id, kind string }{{"setup", "setup"}, {"warmup-1", "warmup"}, {"measurement-2", "measurement"}, {"cooldown-3", "recovery"}}
	for index, expected := range want {
		if ranges[index].ID != expected.id || ranges[index].Kind != expected.kind {
			t.Fatalf("range %d = %#v, want id=%s kind=%s", index, ranges[index], expected.id, expected.kind)
		}
		if ranges[index].FinishedAt.Before(ranges[index].StartedAt) {
			t.Fatalf("range %d has reversed timestamps: %#v", index, ranges[index])
		}
	}
}

func TestLockSnapshotExtractsComposerEvidence(t *testing.T) {
	collected := time.Date(2026, 7, 22, 2, 0, 3, 0, time.UTC)
	payload, err := json.Marshal(map[string]any{
		"index":  3,
		"action": "wait_at_barrier",
		"evidence": map[string]any{
			"collectedAt": collected,
			"sessions":    []map[string]any{{"pid": 12, "actorId": "act_b", "state": "active", "blockerPids": []int{11}, "queryPreview": "update inventory"}},
			"locks":       []map[string]any{{"pid": 12, "actorId": "act_b", "lockType": "transactionid", "mode": "ShareLock", "granted": false}},
			"edges":       []map[string]any{{"blockerPid": 11, "blockedPid": 12, "blockerActorId": "act_a", "blockedActorId": "act_b", "waitEvent": "transactionid", "waitMillis": 42}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, ok := lockSnapshot(control.Event{Type: "composer.step.completed", Payload: payload})
	if !ok {
		t.Fatal("expected composer evidence to produce a lock snapshot")
	}
	if len(snapshot.Edges) != 1 || snapshot.Edges[0].BlockerActorID != "act_a" || snapshot.Edges[0].BlockedActorID != "act_b" {
		t.Fatalf("unexpected blocker graph: %#v", snapshot.Edges)
	}
}

func TestTimelineEventUsesDomainCategory(t *testing.T) {
	event := timelineEvent(control.Event{ID: 9, Type: "safety.limit.reached", OccurredAt: time.Now(), Payload: json.RawMessage(`{"limit":"max_wal_bytes"}`)})
	if event.Category != "warning" || event.Label != "Safety limit reached" {
		t.Fatalf("unexpected timeline event: %#v", event)
	}
}
