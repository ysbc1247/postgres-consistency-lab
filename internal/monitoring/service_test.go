package monitoring

import (
	"testing"

	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
)

func TestSummarizeSessionsSeparatesWaitingAndClientIdle(t *testing.T) {
	states, waits := summarizeSessions(actor.LockSnapshot{Sessions: []actor.Session{
		{PID: 1, State: "active", WaitEventType: "Lock", WaitEvent: "transactionid"},
		{PID: 2, State: "idle", WaitEventType: "Client", WaitEvent: "ClientRead"},
		{PID: 3, State: "idle in transaction"},
	}})
	wantStates := map[string]int{"waiting": 1, "idle": 1, "idle in transaction": 1}
	for _, item := range states {
		if wantStates[item.State] != item.Count {
			t.Fatalf("unexpected state count %#v in %#v", item, states)
		}
		delete(wantStates, item.State)
	}
	if len(wantStates) != 0 {
		t.Fatalf("missing state counts: %#v", wantStates)
	}
	if len(waits) != 2 || waits[0].Type != "Client" || waits[1].Type != "Lock" {
		t.Fatalf("unexpected wait distribution: %#v", waits)
	}
}
