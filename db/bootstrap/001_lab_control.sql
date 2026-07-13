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

create index if not exists audit_log_sandbox_created_idx
    on lab_control.audit_log (sandbox_id, created_at desc);

commit;
