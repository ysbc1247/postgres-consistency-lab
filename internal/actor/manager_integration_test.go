//go:build integration

package actor_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestManagedActorsExposeAndReleaseRealRowLock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sandboxes := sandbox.NewManager(pool)
	store := control.NewStore(pool)
	actors := actor.NewManager(pool, sandboxes, store)
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := actors.Close(shutdown); err != nil {
			t.Errorf("close actor manager: %v", err)
		}
	}()

	sbx, err := sandboxes.Create(ctx, sandbox.CreateRequest{
		DisplayName: "actor integration", Kind: sandbox.KindBasic, Profile: "smoke", Seed: 314,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sandboxes.Delete(context.Background(), sbx.ID); err != nil {
			t.Errorf("delete integration sandbox: %v", err)
		}
	}()

	actorA := openAndBegin(t, ctx, actors, sbx.ID, "Actor A", 30)
	actorB := openAndBegin(t, ctx, actors, sbx.ID, "Actor B", 30)
	defer func() { _, _ = actors.CloseActor(context.Background(), actorA.ID) }()
	defer func() { _, _ = actors.CloseActor(context.Background(), actorB.ID) }()

	operationA, err := actors.Execute(ctx, actorA.ID, inventoryUpdate(1, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	if completed := waitOperation(t, ctx, actors, operationA.ID); completed.State != "completed" {
		t.Fatalf("actor A operation = %+v, want completed", completed)
	}

	operationB, err := actors.Execute(ctx, actorB.ID, inventoryUpdate(1, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := waitForEdge(t, ctx, actors, actorA.ID, actorB.ID)
	if len(snapshot.Edges) == 0 {
		t.Fatal("expected a PostgreSQL blocker edge")
	}

	if _, err := actors.Commit(ctx, actorA.ID); err != nil {
		t.Fatal(err)
	}
	completedB := waitOperation(t, ctx, actors, operationB.ID)
	if completedB.State != "completed" {
		t.Fatalf("actor B operation = %+v, want completed after blocker release", completedB)
	}
	if _, err := actors.Commit(ctx, actorB.ID); err != nil {
		t.Fatal(err)
	}

	after, err := actors.ObserveLocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range after.Edges {
		if edge.BlockerActorID == actorA.ID || edge.BlockedActorID == actorB.ID {
			t.Fatalf("managed blocker edge remained after commits: %+v", edge)
		}
	}
	if _, err := actors.CloseActor(ctx, actorA.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := actors.CloseActor(ctx, actorB.ID); err != nil {
		t.Fatal(err)
	}

	timeoutA := openAndBegin(t, ctx, actors, sbx.ID, "Timeout blocker", 30)
	timeoutB := openAndBegin(t, ctx, actors, sbx.ID, "Timeout waiter", 30)
	lockA, err := actors.Execute(ctx, timeoutA.ID, inventoryUpdate(1, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	_ = waitOperation(t, ctx, actors, lockA.ID)
	timeoutRequest := inventoryUpdate(1, 1, 2)
	timeoutRequest.TimeoutMS = 300
	timed, err := actors.Execute(ctx, timeoutB.ID, timeoutRequest)
	if err != nil {
		t.Fatal(err)
	}
	if outcome := waitOperation(t, ctx, actors, timed.ID); outcome.State != "timed_out" || outcome.SQLState != "57014" {
		t.Fatalf("lock timeout operation = %+v", outcome)
	}
	if _, err := actors.Rollback(ctx, timeoutB.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := actors.Rollback(ctx, timeoutA.ID); err != nil {
		t.Fatal(err)
	}
	_, _ = actors.CloseActor(ctx, timeoutA.ID)
	_, _ = actors.CloseActor(ctx, timeoutB.ID)

	deadlockA := openAndBegin(t, ctx, actors, sbx.ID, "Deadlock A", 30)
	deadlockB := openAndBegin(t, ctx, actors, sbx.ID, "Deadlock B", 30)
	firstA, _ := actors.Execute(ctx, deadlockA.ID, inventoryUpdate(1, 1, 2))
	firstB, _ := actors.Execute(ctx, deadlockB.ID, inventoryUpdate(2, 2, 3))
	if waitOperation(t, ctx, actors, firstA.ID).State != "completed" || waitOperation(t, ctx, actors, firstB.ID).State != "completed" {
		t.Fatal("failed to acquire deterministic first-row deadlock locks")
	}
	secondA, err := actors.Execute(ctx, deadlockA.ID, inventoryUpdate(2, 2, 3))
	if err != nil {
		t.Fatal(err)
	}
	_ = waitForEdge(t, ctx, actors, deadlockB.ID, deadlockA.ID)
	secondB, err := actors.Execute(ctx, deadlockB.ID, inventoryUpdate(1, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	victimActor, survivorActor, victimOperation, survivorOperation := waitForDeadlock(t, ctx, actors, deadlockA.ID, deadlockB.ID, secondA.ID, secondB.ID)
	if victimOperation.SQLState != "40P01" {
		t.Fatalf("deadlock victim operation = %+v", victimOperation)
	}
	if _, err := actors.Rollback(ctx, victimActor); err != nil {
		t.Fatal(err)
	}
	if outcome := waitOperation(t, ctx, actors, survivorOperation); outcome.State != "completed" {
		t.Fatalf("deadlock survivor operation = %+v", outcome)
	}
	if _, err := actors.Commit(ctx, survivorActor); err != nil {
		t.Fatal(err)
	}
	_, _ = actors.CloseActor(ctx, deadlockA.ID)
	_, _ = actors.CloseActor(ctx, deadlockB.ID)
}

func TestEmergencyStopLeavesUnregisteredBackendAndTTLExpiresActor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.OpenPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sandboxes := sandbox.NewManager(pool)
	store := control.NewStore(pool)
	actors := actor.NewManager(pool, sandboxes, store)
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = actors.Close(shutdown)
	}()

	sbx, err := sandboxes.Create(ctx, sandbox.CreateRequest{
		DisplayName: "actor safety", Kind: sandbox.KindCustom, Profile: "smoke", Seed: 271,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sandboxes.Delete(context.Background(), sbx.ID) }()

	unrelated, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer unrelated.Release()
	var unrelatedPID int32
	if err := unrelated.QueryRow(ctx, "select pg_backend_pid()").Scan(&unrelatedPID); err != nil {
		t.Fatal(err)
	}

	expires, err := actors.Open(ctx, actor.OpenRequest{
		SandboxID: sbx.ID, DisplayName: "expires", Role: "abandoned", Isolation: "read committed", TTLSeconds: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actors.Begin(ctx, expires.ID); err != nil {
		t.Fatal(err)
	}
	waitActorGone(t, ctx, actors, expires.ID)

	active, err := actors.Open(ctx, actor.OpenRequest{
		SandboxID: sbx.ID, DisplayName: "emergency", Role: "test", Isolation: "read committed", TTLSeconds: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actors.Begin(ctx, active.ID); err != nil {
		t.Fatal(err)
	}
	result := actors.EmergencyStop(ctx)
	if result.ActorsCancelled != 1 || result.BackendsRemain != 0 || len(result.Errors) != 0 {
		t.Fatalf("emergency stop result = %+v", result)
	}
	var stillAlive int
	if err := unrelated.QueryRow(ctx, "select 1").Scan(&stillAlive); err != nil || stillAlive != 1 {
		t.Fatalf("unregistered backend %d was affected: value=%d err=%v", unrelatedPID, stillAlive, err)
	}
	if _, err := actors.Get(ctx, active.ID); !errors.Is(err, actor.ErrNotFound) {
		t.Fatalf("actor after emergency stop error = %v, want not found", err)
	}
}

func openAndBegin(t *testing.T, ctx context.Context, manager *actor.Manager, sandboxID, name string, ttl int) actor.Actor {
	t.Helper()
	opened, err := manager.Open(ctx, actor.OpenRequest{
		SandboxID: sandboxID, DisplayName: name, Role: "test", Isolation: "read committed", TTLSeconds: ttl,
	})
	if err != nil {
		t.Fatal(err)
	}
	opened, err = manager.Begin(ctx, opened.ID)
	if err != nil {
		t.Fatal(err)
	}
	return opened
}

func inventoryUpdate(tenantID, productID, warehouseID int64) actor.OperationRequest {
	return actor.OperationRequest{
		Type: "inventory_update", TenantID: tenantID, ProductID: productID, WarehouseID: warehouseID, Delta: 1, TimeoutMS: 5_000,
	}
}

func waitOperation(t *testing.T, ctx context.Context, manager *actor.Manager, id string) actor.Operation {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		operation, err := manager.GetOperation(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		switch operation.State {
		case "completed", "failed", "cancelled", "timed_out":
			return operation
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

func waitForEdge(t *testing.T, ctx context.Context, manager *actor.Manager, blockerID, blockedID string) actor.LockSnapshot {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		snapshot, err := manager.ObserveLocks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, edge := range snapshot.Edges {
			if edge.BlockerActorID == blockerID && edge.BlockedActorID == blockedID {
				return snapshot
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

func waitActorGone(t *testing.T, ctx context.Context, manager *actor.Manager, id string) {
	t.Helper()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		_, err := manager.Get(ctx, id)
		if errors.Is(err, actor.ErrNotFound) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

func waitForDeadlock(t *testing.T, ctx context.Context, manager *actor.Manager, actorA, actorB, operationA, operationB string) (string, string, actor.Operation, string) {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		left, err := manager.GetOperation(ctx, operationA)
		if err != nil {
			t.Fatal(err)
		}
		right, err := manager.GetOperation(ctx, operationB)
		if err != nil {
			t.Fatal(err)
		}
		if left.SQLState == "40P01" {
			return actorA, actorB, left, operationB
		}
		if right.SQLState == "40P01" {
			return actorB, actorA, right, operationA
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}
