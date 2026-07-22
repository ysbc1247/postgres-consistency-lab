begin;

create table if not exists public.pg_consistency_lab_marker (
    marker_id boolean primary key default true check (marker_id),
    instance_id text not null,
    environment text not null check (environment = 'lab'),
    created_at timestamptz not null default now()
);

insert into public.pg_consistency_lab_marker (marker_id, instance_id, environment)
values (true, 'local-docker-postgres-16', 'lab')
on conflict (marker_id) do nothing;

create schema if not exists lab_control;

create extension if not exists pg_stat_statements;

create table if not exists lab_control.sandboxes (
    sandbox_id text primary key,
    schema_name text not null unique,
    display_name text not null,
    kind text not null check (kind in ('basic', 'custom')),
    profile text not null check (profile in ('smoke', 'local')),
    status text not null check (status in ('creating', 'ready', 'failed')),
    seed bigint not null,
    expected_rows bigint not null default 0,
    created_at timestamptz not null default now(),
    seeded_at timestamptz
);

alter table lab_control.sandboxes
    add column if not exists runtime_role text;

do $$
declare
    sandbox record;
    role_name text;
begin
    for sandbox in
        select sandbox_id, schema_name, runtime_role
        from lab_control.sandboxes
    loop
        role_name := coalesce(sandbox.runtime_role, 'lab_role_' || replace(sandbox.sandbox_id, 'sbx_', ''));
        if not exists (select 1 from pg_roles where rolname = role_name) then
            execute format('create role %I nologin nosuperuser nocreatedb nocreaterole noinherit', role_name);
        end if;
        execute format('alter schema %I owner to %I', sandbox.schema_name, role_name);
        execute format('grant usage, create on schema %I to %I', sandbox.schema_name, role_name);
        execute format('grant select, insert, update, delete on all tables in schema %I to %I', sandbox.schema_name, role_name);
        execute format('grant usage, select, update on all sequences in schema %I to %I', sandbox.schema_name, role_name);
        execute format('grant execute on all functions in schema %I to %I', sandbox.schema_name, role_name);
        update lab_control.sandboxes set runtime_role = role_name where sandbox_id = sandbox.sandbox_id;
    end loop;
end
$$;

create table if not exists lab_control.experiments (
    experiment_id text primary key,
    sandbox_id text not null,
    experiment_type text not null check (experiment_type in ('scenario', 'workload', 'query', 'index', 'function', 'manual')),
    name text not null,
    definition_id text,
    configuration jsonb not null default '{}',
    status text not null check (status in ('created', 'running', 'cancelling', 'completed', 'failed', 'cancelled')),
    invariant_result jsonb,
    sqlstate_summary jsonb not null default '{}',
    cancellation_reason text,
    safe_error_code text,
    created_at timestamptz not null default now(),
    started_at timestamptz,
    finished_at timestamptz
);

alter table lab_control.experiments
    drop constraint if exists experiments_experiment_type_check;
alter table lab_control.experiments
    add constraint experiments_experiment_type_check
    check (experiment_type in ('scenario', 'composition', 'workload', 'query', 'index', 'function', 'manual'));

create index if not exists experiments_sandbox_created_idx
    on lab_control.experiments (sandbox_id, created_at desc);

create table if not exists lab_control.experiment_events (
    event_id bigint generated always as identity primary key,
    experiment_id text,
    sandbox_id text,
    event_type text not null,
    payload jsonb not null default '{}',
    occurred_at timestamptz not null default clock_timestamp()
);

create index if not exists experiment_events_experiment_idx
    on lab_control.experiment_events (experiment_id, event_id);

create table if not exists lab_control.actors (
    actor_id text primary key,
    sandbox_id text not null,
    experiment_id text,
    display_name text not null,
    role_name text not null,
    backend_pid integer not null,
    application_name text not null,
    isolation_level text not null,
    state text not null check (state in ('open', 'in_transaction', 'holding', 'committed', 'rolled_back', 'expired', 'closed', 'failed')),
    current_operation_id text,
    created_at timestamptz not null default now(),
    last_activity_at timestamptz not null default now(),
    expires_at timestamptz not null,
    cleanup_state text not null default 'active' check (cleanup_state in ('active', 'cleaning', 'cleaned', 'failed')),
    closed_at timestamptz
);

create index if not exists actors_sandbox_state_idx
    on lab_control.actors (sandbox_id, state, created_at desc);

create table if not exists lab_control.actor_operations (
    operation_id text primary key,
    actor_id text not null,
    operation_type text not null,
    normalized_parameters jsonb not null default '{}',
    state text not null check (state in ('queued', 'running', 'completed', 'failed', 'cancelled', 'timed_out')),
    sqlstate text,
    rows_affected bigint,
    safe_error text,
    created_at timestamptz not null default now(),
    started_at timestamptz,
    finished_at timestamptz
);

create index if not exists actor_operations_actor_idx
    on lab_control.actor_operations (actor_id, created_at desc);

create table if not exists lab_control.workload_runs (
    workload_id text primary key,
    experiment_id text not null,
    sandbox_id text not null,
    preset text,
    configuration jsonb not null,
    status text not null check (status in ('created', 'warming_up', 'measuring', 'cooling_down', 'cancelling', 'completed', 'failed', 'cancelled', 'safety_stopped')),
    attempted bigint not null default 0,
    succeeded bigint not null default 0,
    failed bigint not null default 0,
    retried bigint not null default 0,
    timed_out bigint not null default 0,
    sqlstate_summary jsonb not null default '{}',
    latency_summary jsonb not null default '{}',
    safety_limit text,
    cancellation_reason text,
    cleanup_result text,
    created_at timestamptz not null default now(),
    started_at timestamptz,
    finished_at timestamptz
);

create index if not exists workload_runs_sandbox_created_idx
    on lab_control.workload_runs (sandbox_id, created_at desc);

create table if not exists lab_control.workload_metric_samples (
    sample_id bigint generated always as identity primary key,
    workload_id text not null,
    phase text not null,
    sampled_at timestamptz not null default clock_timestamp(),
    metrics jsonb not null
);

create index if not exists workload_samples_run_idx
    on lab_control.workload_metric_samples (workload_id, sample_id);

create table if not exists lab_control.artifacts (
    artifact_id text primary key,
    experiment_id text,
    sandbox_id text not null,
    artifact_type text not null,
    label text not null,
    media_type text not null default 'application/json',
    content jsonb not null,
    content_bytes bigint not null,
    created_at timestamptz not null default now()
);

create index if not exists artifacts_experiment_created_idx
    on lab_control.artifacts (experiment_id, created_at desc);

create table if not exists lab_control.audit_log (
    audit_id bigint generated always as identity primary key,
    sandbox_id text,
    action text not null,
    source text not null,
    parameters jsonb not null default '{}',
    outcome text not null,
    error_code text,
    created_at timestamptz not null default now()
);

alter table lab_control.audit_log
    add column if not exists started_at timestamptz;
alter table lab_control.audit_log
    add column if not exists finished_at timestamptz;
alter table lab_control.audit_log
    add column if not exists duration_ms bigint;

update lab_control.audit_log set started_at = created_at where started_at is null;
update lab_control.audit_log set finished_at = created_at where finished_at is null;

alter table lab_control.audit_log alter column started_at set default clock_timestamp();

create index if not exists audit_log_sandbox_created_idx
    on lab_control.audit_log (sandbox_id, created_at desc);

commit;
