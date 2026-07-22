package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Kind string

const (
	KindBasic  Kind = "basic"
	KindCustom Kind = "custom"
)

var (
	ErrLabMarkerMissing = errors.New("database is not marked as a postgres consistency lab")
	ErrUnknownProfile   = errors.New("unknown scale profile")
	ErrInvalidKind      = errors.New("invalid sandbox kind")
	ErrConfirmation     = errors.New("local profile requires explicit confirmation")
	ErrSandboxNotFound  = errors.New("sandbox not found")
)

type CreateRequest struct {
	DisplayName  string `json:"displayName"`
	Kind         Kind   `json:"kind"`
	Profile      string `json:"profile"`
	Seed         int64  `json:"seed"`
	ConfirmLocal bool   `json:"confirmLocal"`
}

type Sandbox struct {
	ID           string     `json:"id"`
	SchemaName   string     `json:"schemaName"`
	RuntimeRole  string     `json:"-"`
	DisplayName  string     `json:"displayName"`
	Kind         Kind       `json:"kind"`
	Profile      string     `json:"profile"`
	Status       string     `json:"status"`
	Seed         int64      `json:"seed"`
	ExpectedRows int64      `json:"expectedRows"`
	CreatedAt    time.Time  `json:"createdAt"`
	SeededAt     *time.Time `json:"seededAt,omitempty"`
}

type SchemaSummary struct {
	SandboxID     string `json:"sandboxId"`
	SchemaName    string `json:"schemaName"`
	Tables        int64  `json:"tables"`
	Indexes       int64  `json:"indexes"`
	Functions     int64  `json:"functions"`
	EstimatedRows int64  `json:"estimatedRows"`
	TotalBytes    int64  `json:"totalBytes"`
}

type TopologyColumn struct {
	Table      string `json:"table"`
	Name       string `json:"name"`
	DataType   string `json:"dataType"`
	Nullable   bool   `json:"nullable"`
	PrimaryKey bool   `json:"primaryKey"`
}

type TopologyTable struct {
	Name          string `json:"name"`
	Category      string `json:"category"`
	EstimatedRows int64  `json:"estimatedRows"`
	HeapBytes     int64  `json:"heapBytes"`
	IndexBytes    int64  `json:"indexBytes"`
	ToastBytes    int64  `json:"toastBytes"`
	TotalBytes    int64  `json:"totalBytes"`
}

type TopologyForeignKey struct {
	Name       string `json:"name"`
	FromTable  string `json:"fromTable"`
	ToTable    string `json:"toTable"`
	Definition string `json:"definition"`
}

type TopologyIndex struct {
	Name       string `json:"name"`
	Table      string `json:"table"`
	Definition string `json:"definition"`
	SizeBytes  int64  `json:"sizeBytes"`
}

type TopologyFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Result    string `json:"result"`
}

type TopologyTrigger struct {
	Name     string `json:"name"`
	Table    string `json:"table"`
	Function string `json:"function"`
}

type Topology struct {
	CollectedAt time.Time            `json:"collectedAt"`
	SandboxID   string               `json:"sandboxId"`
	SchemaName  string               `json:"schemaName"`
	Tables      []TopologyTable      `json:"tables"`
	Columns     []TopologyColumn     `json:"columns"`
	ForeignKeys []TopologyForeignKey `json:"foreignKeys"`
	Indexes     []TopologyIndex      `json:"indexes"`
	Functions   []TopologyFunction   `json:"functions"`
	Triggers    []TopologyTrigger    `json:"triggers"`
}

type Manager struct {
	pool *pgxpool.Pool
}

func NewManager(pool *pgxpool.Pool) *Manager {
	return &Manager{pool: pool}
}

func (manager *Manager) VerifyLab(ctx context.Context) error {
	var valid bool
	err := manager.pool.QueryRow(ctx, `
		select exists (
			select 1
			from public.pg_consistency_lab_marker
			where marker_id and environment = 'lab'
		)
	`).Scan(&valid)
	if err != nil || !valid {
		return ErrLabMarkerMissing
	}
	return nil
}

func (manager *Manager) Create(ctx context.Context, request CreateRequest) (created Sandbox, err error) {
	if err := manager.VerifyLab(ctx); err != nil {
		return Sandbox{}, err
	}
	profile, ok := LookupProfile(request.Profile)
	if !ok {
		return Sandbox{}, fmt.Errorf("%w: %s", ErrUnknownProfile, request.Profile)
	}
	if request.Kind != KindBasic && request.Kind != KindCustom {
		return Sandbox{}, fmt.Errorf("%w: %s", ErrInvalidKind, request.Kind)
	}
	if request.Kind == KindBasic && request.Profile == "local" && !request.ConfirmLocal {
		return Sandbox{}, ErrConfirmation
	}
	request.DisplayName = strings.TrimSpace(request.DisplayName)
	if request.DisplayName == "" || len(request.DisplayName) > 80 {
		return Sandbox{}, errors.New("display name must contain 1 to 80 characters")
	}
	if request.Seed == 0 {
		request.Seed = 42
	}

	id, err := newID()
	if err != nil {
		return Sandbox{}, err
	}
	schemaName := "lab_sbx_" + strings.TrimPrefix(id, "sbx_")
	runtimeRole := "lab_role_" + strings.TrimPrefix(id, "sbx_")
	expectedRows := int64(0)
	if request.Kind == KindBasic {
		expectedRows = profile.ExpectedRows()
	}

	tx, err := manager.pool.Begin(ctx)
	if err != nil {
		return Sandbox{}, fmt.Errorf("begin sandbox creation: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.Background())
		}
	}()

	if _, err = tx.Exec(ctx, `
		insert into lab_control.sandboxes (
			sandbox_id, schema_name, runtime_role, display_name, kind, profile, status, seed, expected_rows
		) values ($1, $2, $3, $4, $5, $6, 'creating', $7, $8)
	`, id, schemaName, runtimeRole, request.DisplayName, request.Kind, request.Profile, request.Seed, expectedRows); err != nil {
		return Sandbox{}, fmt.Errorf("register sandbox: %w", err)
	}

	if _, err = tx.Exec(ctx, "create role "+pgx.Identifier{runtimeRole}.Sanitize()+" nologin nosuperuser nocreatedb nocreaterole noinherit"); err != nil {
		return Sandbox{}, fmt.Errorf("create sandbox runtime role: %w", err)
	}
	if _, err = tx.Exec(ctx, "create schema "+pgx.Identifier{schemaName}.Sanitize()+" authorization "+pgx.Identifier{runtimeRole}.Sanitize()); err != nil {
		return Sandbox{}, fmt.Errorf("create sandbox schema: %w", err)
	}
	if request.Kind == KindBasic {
		if err = installBasicTemplate(ctx, tx, schemaName); err != nil {
			return Sandbox{}, err
		}
		if err = seedBasicTemplate(ctx, tx, schemaName, profile, request.Seed); err != nil {
			return Sandbox{}, err
		}
	}
	if err = grantRuntimeAccess(ctx, tx, schemaName, runtimeRole); err != nil {
		return Sandbox{}, err
	}

	var seededAt *time.Time
	if request.Kind == KindBasic {
		now := time.Now()
		seededAt = &now
	}
	if _, err = tx.Exec(ctx, `
		update lab_control.sandboxes
		set status = 'ready', seeded_at = $2
		where sandbox_id = $1
	`, id, seededAt); err != nil {
		return Sandbox{}, fmt.Errorf("mark sandbox ready: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Sandbox{}, fmt.Errorf("commit sandbox creation: %w", err)
	}

	return manager.Get(ctx, id)
}

func (manager *Manager) List(ctx context.Context) ([]Sandbox, error) {
	if err := manager.VerifyLab(ctx); err != nil {
		return nil, err
	}
	rows, err := manager.pool.Query(ctx, `
		select sandbox_id, schema_name, runtime_role, display_name, kind, profile, status,
		       seed, expected_rows, created_at, seeded_at
		from lab_control.sandboxes
		order by created_at desc
	`)
	if err != nil {
		return nil, fmt.Errorf("list sandboxes: %w", err)
	}
	defer rows.Close()

	sandboxes := make([]Sandbox, 0)
	for rows.Next() {
		sandbox, scanErr := scanSandbox(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		sandboxes = append(sandboxes, sandbox)
	}
	return sandboxes, rows.Err()
}

func (manager *Manager) Get(ctx context.Context, id string) (Sandbox, error) {
	row := manager.pool.QueryRow(ctx, `
		select sandbox_id, schema_name, runtime_role, display_name, kind, profile, status,
		       seed, expected_rows, created_at, seeded_at
		from lab_control.sandboxes
		where sandbox_id = $1
	`, id)
	sandbox, err := scanSandbox(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sandbox{}, fmt.Errorf("%w: %s", ErrSandboxNotFound, id)
	}
	return sandbox, err
}

func (manager *Manager) Delete(ctx context.Context, id string) error {
	if err := manager.VerifyLab(ctx); err != nil {
		return err
	}
	sandbox, err := manager.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrSandboxNotFound) {
			return nil
		}
		return err
	}
	if !strings.HasPrefix(sandbox.SchemaName, "lab_sbx_") {
		return errors.New("refusing to delete a schema not owned by the lab")
	}

	tx, err := manager.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin sandbox deletion: %w", err)
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if _, err := tx.Exec(ctx, "drop schema if exists "+pgx.Identifier{sandbox.SchemaName}.Sanitize()+" cascade"); err != nil {
		return fmt.Errorf("drop sandbox schema: %w", err)
	}
	if sandbox.RuntimeRole != "" {
		if !strings.HasPrefix(sandbox.RuntimeRole, "lab_role_") {
			return errors.New("refusing to delete a role not owned by the lab")
		}
		if _, err := tx.Exec(ctx, "drop role if exists "+pgx.Identifier{sandbox.RuntimeRole}.Sanitize()); err != nil {
			return fmt.Errorf("drop sandbox runtime role: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, "delete from lab_control.sandboxes where sandbox_id = $1", id); err != nil {
		return fmt.Errorf("delete sandbox registration: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit sandbox deletion: %w", err)
	}
	return nil
}

func (manager *Manager) InspectSchema(ctx context.Context, id string) (SchemaSummary, error) {
	sandbox, err := manager.Get(ctx, id)
	if err != nil {
		return SchemaSummary{}, err
	}

	summary := SchemaSummary{SandboxID: id, SchemaName: sandbox.SchemaName}
	err = manager.pool.QueryRow(ctx, `
		select
			count(*) filter (where c.relkind in ('r', 'p')),
			count(*) filter (where c.relkind = 'i'),
			coalesce(sum(c.reltuples) filter (where c.relkind in ('r', 'p')), 0)::bigint,
			coalesce(sum(pg_total_relation_size(c.oid)) filter (where c.relkind in ('r', 'p')), 0)::bigint
		from pg_class c
		join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = $1
	`, sandbox.SchemaName).Scan(&summary.Tables, &summary.Indexes, &summary.EstimatedRows, &summary.TotalBytes)
	if err != nil {
		return SchemaSummary{}, fmt.Errorf("inspect sandbox relations: %w", err)
	}
	if err := manager.pool.QueryRow(ctx, `
		select count(*)
		from pg_proc p
		join pg_namespace n on n.oid = p.pronamespace
		where n.nspname = $1
	`, sandbox.SchemaName).Scan(&summary.Functions); err != nil {
		return SchemaSummary{}, fmt.Errorf("inspect sandbox functions: %w", err)
	}
	return summary, nil
}

// InspectTopology returns a bounded, sandbox-scoped catalog graph. It is a
// visualization contract, not a general database-modeling API.
func (manager *Manager) InspectTopology(ctx context.Context, id string) (Topology, error) {
	sbx, err := manager.Get(ctx, id)
	if err != nil {
		return Topology{}, err
	}
	topology := Topology{
		CollectedAt: time.Now(), SandboxID: id, SchemaName: sbx.SchemaName,
		Tables: make([]TopologyTable, 0), Columns: make([]TopologyColumn, 0),
		ForeignKeys: make([]TopologyForeignKey, 0), Indexes: make([]TopologyIndex, 0),
		Functions: make([]TopologyFunction, 0), Triggers: make([]TopologyTrigger, 0),
	}

	rows, err := manager.pool.Query(ctx, `
		select c.relname, c.reltuples::bigint, pg_relation_size(c.oid),
			pg_indexes_size(c.oid),
			case when c.reltoastrelid = 0 then 0 else pg_total_relation_size(c.reltoastrelid) end,
			pg_total_relation_size(c.oid)
		from pg_class c
		join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = $1 and c.relkind in ('r', 'p')
		order by c.relname limit 128
	`, sbx.SchemaName)
	if err != nil {
		return Topology{}, fmt.Errorf("inspect topology tables: %w", err)
	}
	for rows.Next() {
		var item TopologyTable
		if err := rows.Scan(&item.Name, &item.EstimatedRows, &item.HeapBytes, &item.IndexBytes, &item.ToastBytes, &item.TotalBytes); err != nil {
			rows.Close()
			return Topology{}, err
		}
		item.Category = topologyCategory(item.Name)
		topology.Tables = append(topology.Tables, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Topology{}, err
	}
	rows.Close()

	rows, err = manager.pool.Query(ctx, `
		select c.relname, a.attname, format_type(a.atttypid, a.atttypmod), not a.attnotnull,
			exists (
				select 1 from pg_constraint p
				where p.conrelid = c.oid and p.contype = 'p' and a.attnum = any(p.conkey)
			)
		from pg_attribute a
		join pg_class c on c.oid = a.attrelid
		join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = $1 and c.relkind in ('r', 'p') and a.attnum > 0 and not a.attisdropped
		order by c.relname, a.attnum limit 1024
	`, sbx.SchemaName)
	if err != nil {
		return Topology{}, fmt.Errorf("inspect topology columns: %w", err)
	}
	for rows.Next() {
		var item TopologyColumn
		if err := rows.Scan(&item.Table, &item.Name, &item.DataType, &item.Nullable, &item.PrimaryKey); err != nil {
			rows.Close()
			return Topology{}, err
		}
		topology.Columns = append(topology.Columns, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Topology{}, err
	}
	rows.Close()

	rows, err = manager.pool.Query(ctx, `
		select con.conname, source.relname, target.relname, pg_get_constraintdef(con.oid, true)
		from pg_constraint con
		join pg_class source on source.oid = con.conrelid
		join pg_namespace n on n.oid = source.relnamespace
		join pg_class target on target.oid = con.confrelid
		where n.nspname = $1 and con.contype = 'f'
		order by source.relname, con.conname limit 256
	`, sbx.SchemaName)
	if err != nil {
		return Topology{}, fmt.Errorf("inspect topology foreign keys: %w", err)
	}
	for rows.Next() {
		var item TopologyForeignKey
		if err := rows.Scan(&item.Name, &item.FromTable, &item.ToTable, &item.Definition); err != nil {
			rows.Close()
			return Topology{}, err
		}
		topology.ForeignKeys = append(topology.ForeignKeys, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Topology{}, err
	}
	rows.Close()

	rows, err = manager.pool.Query(ctx, `
		select i.indexname, i.tablename, i.indexdef, pg_relation_size(c.oid)
		from pg_indexes i
		join pg_namespace n on n.nspname = i.schemaname
		join pg_class c on c.relnamespace = n.oid and c.relname = i.indexname
		where i.schemaname = $1 order by i.tablename, i.indexname limit 512
	`, sbx.SchemaName)
	if err != nil {
		return Topology{}, fmt.Errorf("inspect topology indexes: %w", err)
	}
	for rows.Next() {
		var item TopologyIndex
		if err := rows.Scan(&item.Name, &item.Table, &item.Definition, &item.SizeBytes); err != nil {
			rows.Close()
			return Topology{}, err
		}
		topology.Indexes = append(topology.Indexes, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Topology{}, err
	}
	rows.Close()

	rows, err = manager.pool.Query(ctx, `
		select p.proname, pg_get_function_arguments(p.oid), pg_get_function_result(p.oid)
		from pg_proc p join pg_namespace n on n.oid = p.pronamespace
		where n.nspname = $1 order by p.proname limit 128
	`, sbx.SchemaName)
	if err != nil {
		return Topology{}, fmt.Errorf("inspect topology functions: %w", err)
	}
	for rows.Next() {
		var item TopologyFunction
		if err := rows.Scan(&item.Name, &item.Arguments, &item.Result); err != nil {
			rows.Close()
			return Topology{}, err
		}
		topology.Functions = append(topology.Functions, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Topology{}, err
	}
	rows.Close()

	rows, err = manager.pool.Query(ctx, `
		select t.tgname, c.relname, pn.nspname || '.' || p.proname
		from pg_trigger t
		join pg_class c on c.oid = t.tgrelid
		join pg_namespace n on n.oid = c.relnamespace
		join pg_proc p on p.oid = t.tgfoid
		join pg_namespace pn on pn.oid = p.pronamespace
		where n.nspname = $1 and not t.tgisinternal
		order by c.relname, t.tgname limit 256
	`, sbx.SchemaName)
	if err != nil {
		return Topology{}, fmt.Errorf("inspect topology triggers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item TopologyTrigger
		if err := rows.Scan(&item.Name, &item.Table, &item.Function); err != nil {
			return Topology{}, err
		}
		topology.Triggers = append(topology.Triggers, item)
	}
	return topology, rows.Err()
}

func topologyCategory(name string) string {
	switch name {
	case "job_queue":
		return "queue"
	case "outbox_events":
		return "outbox"
	case "idempotency_keys":
		return "ledger"
	default:
		return "table"
	}
}

type rowScanner interface {
	Scan(...any) error
}

func scanSandbox(row rowScanner) (Sandbox, error) {
	var sandbox Sandbox
	err := row.Scan(
		&sandbox.ID,
		&sandbox.SchemaName,
		&sandbox.RuntimeRole,
		&sandbox.DisplayName,
		&sandbox.Kind,
		&sandbox.Profile,
		&sandbox.Status,
		&sandbox.Seed,
		&sandbox.ExpectedRows,
		&sandbox.CreatedAt,
		&sandbox.SeededAt,
	)
	return sandbox, err
}

func grantRuntimeAccess(ctx context.Context, tx pgx.Tx, schemaName, roleName string) error {
	statements := []string{
		"grant usage, create on schema " + pgx.Identifier{schemaName}.Sanitize() + " to " + pgx.Identifier{roleName}.Sanitize(),
		"grant select, insert, update, delete on all tables in schema " + pgx.Identifier{schemaName}.Sanitize() + " to " + pgx.Identifier{roleName}.Sanitize(),
		"grant usage, select, update on all sequences in schema " + pgx.Identifier{schemaName}.Sanitize() + " to " + pgx.Identifier{roleName}.Sanitize(),
		"grant execute on all functions in schema " + pgx.Identifier{schemaName}.Sanitize() + " to " + pgx.Identifier{roleName}.Sanitize(),
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return fmt.Errorf("grant sandbox runtime access: %w", err)
		}
	}
	return nil
}

func newID() (string, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate sandbox ID: %w", err)
	}
	return "sbx_" + hex.EncodeToString(random), nil
}
