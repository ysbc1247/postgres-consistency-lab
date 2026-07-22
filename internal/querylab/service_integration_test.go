//go:build integration

package querylab_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ysbc1247/postgres-consistency-lab/internal/actor"
	"github.com/ysbc1247/postgres-consistency-lab/internal/control"
	"github.com/ysbc1247/postgres-consistency-lab/internal/database"
	"github.com/ysbc1247/postgres-consistency-lab/internal/monitoring"
	"github.com/ysbc1247/postgres-consistency-lab/internal/querylab"
	"github.com/ysbc1247/postgres-consistency-lab/internal/sandbox"
)

func TestQueryAndIndexLabEnforceSandboxAndPreserveEvidence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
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
	observations := monitoring.NewService(pool, sandboxes, actors)
	queries := querylab.NewService(pool, sandboxes, store, observations)

	first, err := sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "query one", Kind: sandbox.KindCustom, Profile: "smoke", Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sandboxes.Delete(context.Background(), first.ID) }()
	second, err := sandboxes.Create(ctx, sandbox.CreateRequest{DisplayName: "query two", Kind: sandbox.KindCustom, Profile: "smoke", Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sandboxes.Delete(context.Background(), second.ID) }()

	runQuery(t, ctx, queries, querylab.Request{
		SandboxID: first.ID, Mode: "ddl",
		SQL: `create table evidence_items (id bigint primary key, tenant_id bigint not null, status text not null, payload text)`,
	})
	inserted := runQuery(t, ctx, queries, querylab.Request{
		SandboxID: first.ID, Mode: "write",
		SQL: `insert into evidence_items (id, tenant_id, status, payload) select g, (g % 5) + 1, case when g % 2 = 0 then 'active' else 'closed' end, repeat('x', 20) from generate_series(1, 100) g`,
	})
	if inserted.Status != "completed" || inserted.RowsAffected != 100 {
		t.Fatalf("insert query = %+v", inserted)
	}

	plan := runQuery(t, ctx, queries, querylab.Request{
		SandboxID: first.ID, Mode: "read", SQL: `select * from evidence_items where tenant_id = 2 and status = 'active'`,
		Explain: true, Analyze: true, RowLimit: 10, ByteLimit: 128 << 10,
	})
	if plan.Status != "completed" || !plan.ExecutedPlan || len(plan.Plan) == 0 {
		t.Fatalf("query plan = %+v", plan)
	}
	var planDocument []any
	if err := json.Unmarshal(plan.Plan, &planDocument); err != nil || len(planDocument) == 0 {
		t.Fatalf("query plan is not structured PostgreSQL JSON: %s; error=%v", plan.Plan, err)
	}

	blocked := runQuery(t, ctx, queries, querylab.Request{
		SandboxID: second.ID, Mode: "read", SQL: `select count(*) from ` + first.SchemaName + `.evidence_items`,
	})
	if blocked.Status != "failed" || blocked.SQLState != "42501" {
		t.Fatalf("cross-sandbox query = %+v, want SQLSTATE 42501", blocked)
	}

	multiple := runQuery(t, ctx, queries, querylab.Request{SandboxID: first.ID, Mode: "read", SQL: `select 1; select 2`})
	if multiple.Status != "failed" {
		t.Fatalf("multi-statement query = %+v, want failure", multiple)
	}

	created, err := queries.CreateIndex(ctx, querylab.CreateIndexRequest{
		SandboxID: first.ID, Table: "evidence_items", Name: "evidence_items_tenant_status_idx",
		Method: "btree", Columns: []string{"tenant_id", "status"}, Include: []string{"payload"}, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Action != "create" {
		t.Fatalf("create index result = %+v", created)
	}
	snapshot, err := observations.Snapshot(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasIndex(snapshot.Indexes, created.Name) {
		t.Fatalf("created index missing from PostgreSQL statistics: %+v", snapshot.Indexes)
	}
	if _, err := queries.DropIndex(ctx, querylab.DropIndexRequest{SandboxID: first.ID, Name: "evidence_items_pkey", Confirm: true}); err == nil {
		t.Fatal("constraint-owned primary key index was droppable")
	}
	if _, err := queries.DropIndex(ctx, querylab.DropIndexRequest{SandboxID: first.ID, Name: created.Name, Confirm: true}); err != nil {
		t.Fatal(err)
	}

	artifacts, err := store.ListArtifacts(ctx, plan.ExperimentID)
	if err != nil || len(artifacts) == 0 {
		t.Fatalf("plan artifacts = %d, err=%v", len(artifacts), err)
	}
}

func runQuery(t *testing.T, ctx context.Context, service *querylab.Service, request querylab.Request) querylab.Result {
	t.Helper()
	request.StatementTimeoutMS = 5_000
	request.LockTimeoutMS = 1_000
	started, err := service.Start(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		result, err := service.Get(ctx, started.ID)
		if err != nil {
			t.Fatal(err)
		}
		if result.FinishedAt != nil {
			return result
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}

func hasIndex(indexes []monitoring.IndexStat, name string) bool {
	for _, index := range indexes {
		if index.Name == name {
			return true
		}
	}
	return false
}
