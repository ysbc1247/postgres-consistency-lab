package sandbox

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var basicDDL = []string{
	`create table tenants (
		tenant_id bigint generated always as identity primary key,
		slug text not null unique,
		plan text not null,
		region text not null,
		status text not null,
		created_at timestamptz not null
	)`,
	`create table users (
		user_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		external_key text not null,
		email text not null,
		status text not null,
		last_seen_at timestamptz,
		created_at timestamptz not null,
		profile jsonb not null default '{}',
		unique (tenant_id, external_key)
	)`,
	`create unique index users_tenant_email_active_idx
		on users (tenant_id, lower(email)) where status = 'active'`,
	`create index users_tenant_last_seen_idx
		on users (tenant_id, last_seen_at desc)`,
	`create table products (
		product_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		sku text not null,
		name text not null,
		category text not null,
		price numeric(12,2) not null check (price >= 0),
		status text not null,
		attributes jsonb not null default '{}',
		created_at timestamptz not null,
		unique (tenant_id, sku)
	)`,
	`create index products_tenant_category_status_idx
		on products (tenant_id, category, status, created_at desc)`,
	`create index products_active_covering_idx
		on products (tenant_id, created_at desc) include (name, price, category)
		where status = 'active'`,
	`create index products_attributes_gin_idx on products using gin (attributes)`,
	`create table inventory (
		tenant_id bigint not null references tenants(tenant_id),
		product_id bigint not null references products(product_id),
		warehouse_id bigint not null,
		available integer not null check (available >= 0),
		reserved integer not null check (reserved >= 0),
		sold integer not null check (sold >= 0),
		version bigint not null default 0,
		updated_at timestamptz not null,
		primary key (tenant_id, product_id, warehouse_id)
	)`,
	`create index inventory_product_idx on inventory (product_id, warehouse_id)`,
	`create table orders (
		order_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		user_id bigint not null references users(user_id),
		status text not null,
		currency text not null,
		total_amount numeric(14,2) not null check (total_amount >= 0),
		version bigint not null default 0,
		idempotency_key text not null,
		created_at timestamptz not null,
		updated_at timestamptz not null,
		unique (tenant_id, idempotency_key)
	)`,
	`create index orders_tenant_created_idx on orders (tenant_id, created_at desc)`,
	`create index orders_user_created_idx on orders (user_id, created_at desc)`,
	`create index orders_open_covering_idx
		on orders (tenant_id, created_at desc) include (user_id, total_amount)
		where status in ('pending', 'paid')`,
	`create table order_items (
		order_item_id bigint generated always as identity primary key,
		order_id bigint not null references orders(order_id),
		product_id bigint not null references products(product_id),
		quantity integer not null check (quantity > 0),
		unit_price numeric(12,2) not null check (unit_price >= 0)
	)`,
	`create index order_items_order_idx on order_items (order_id)`,
	`create index order_items_product_idx on order_items (product_id, order_id)`,
	`create table payments (
		payment_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		order_id bigint not null references orders(order_id),
		provider_key text not null,
		status text not null,
		amount numeric(14,2) not null,
		attempt_count integer not null default 0,
		created_at timestamptz not null,
		updated_at timestamptz not null,
		unique (tenant_id, provider_key)
	)`,
	`create index payments_order_idx on payments (order_id, created_at desc)`,
	`create table idempotency_keys (
		tenant_id bigint not null references tenants(tenant_id),
		key text not null,
		operation text not null,
		request_hash text not null,
		status text not null,
		response jsonb,
		expires_at timestamptz not null,
		created_at timestamptz not null,
		primary key (tenant_id, key)
	)`,
	`create index idempotency_expiry_idx on idempotency_keys (expires_at)`,
	`create table job_queue (
		job_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		queue text not null,
		payload jsonb not null,
		priority integer not null default 0,
		status text not null,
		attempts integer not null default 0,
		available_at timestamptz not null,
		lease_owner text,
		lease_expires_at timestamptz,
		created_at timestamptz not null
	)`,
	`create index job_queue_ready_idx
		on job_queue (queue, priority desc, available_at, job_id)
		where status = 'ready'`,
	`create index job_queue_lease_idx
		on job_queue (lease_expires_at) where status = 'leased'`,
	`create table outbox_events (
		event_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		aggregate_type text not null,
		aggregate_id bigint not null,
		event_type text not null,
		payload jsonb not null,
		occurred_at timestamptz not null,
		published_at timestamptz,
		attempt_count integer not null default 0
	)`,
	`create index outbox_unpublished_idx
		on outbox_events (occurred_at, event_id) where published_at is null`,
	`create index outbox_aggregate_idx
		on outbox_events (tenant_id, aggregate_type, aggregate_id, occurred_at)`,
	`create table api_requests (
		request_id bigint generated always as identity primary key,
		tenant_id bigint not null references tenants(tenant_id),
		user_id bigint references users(user_id),
		route text not null,
		method text not null,
		status_code integer not null,
		duration_ms integer not null,
		database_ms integer not null,
		query_count integer not null,
		created_at timestamptz not null
	)`,
	`create index api_requests_created_brin_idx on api_requests using brin (created_at)`,
	`create index api_requests_tenant_created_idx on api_requests (tenant_id, created_at desc)`,
	`create index api_requests_route_created_idx on api_requests (route, created_at desc)`,
	`create function touch_updated_at() returns trigger language plpgsql as $$
	begin
		new.updated_at = clock_timestamp();
		return new;
	end
	$$`,
	`create trigger orders_touch_updated_at
		before update on orders for each row execute function touch_updated_at()`,
	`create trigger payments_touch_updated_at
		before update on payments for each row execute function touch_updated_at()`,
	`create function reserve_inventory(
		p_tenant_id bigint,
		p_product_id bigint,
		p_warehouse_id bigint,
		p_quantity integer
	) returns boolean language plpgsql as $$
	declare
		changed integer;
	begin
		update inventory
		set reserved = reserved + p_quantity,
			version = version + 1,
			updated_at = clock_timestamp()
		where tenant_id = p_tenant_id
		  and product_id = p_product_id
		  and warehouse_id = p_warehouse_id
		  and available - reserved >= p_quantity;
		get diagnostics changed = row_count;
		return changed = 1;
	end
	$$`,
	`create function claim_jobs(p_queue text, p_limit integer, p_owner text)
	returns setof job_queue language sql as $$
		update job_queue jobs
		set status = 'leased',
			lease_owner = p_owner,
			lease_expires_at = clock_timestamp() + interval '30 seconds',
			attempts = attempts + 1
		from (
			select job_id
			from job_queue
			where queue = p_queue
			  and status = 'ready'
			  and available_at <= clock_timestamp()
			order by priority desc, available_at, job_id
			for update skip locked
			limit p_limit
		) candidates
		where jobs.job_id = candidates.job_id
		returning jobs.*
	$$`,
}

func installBasicTemplate(ctx context.Context, tx pgx.Tx, schemaName string) error {
	if _, err := tx.Exec(ctx, "set local search_path to "+pgx.Identifier{schemaName}.Sanitize()+", pg_catalog"); err != nil {
		return fmt.Errorf("set sandbox search path: %w", err)
	}
	for _, statement := range basicDDL {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return fmt.Errorf("install basic sandbox template: %w", err)
		}
	}
	return nil
}

func seedBasicTemplate(ctx context.Context, tx pgx.Tx, schemaName string, profile Profile, seed int64) error {
	if _, err := tx.Exec(ctx, "set local search_path to "+pgx.Identifier{schemaName}.Sanitize()+", pg_catalog"); err != nil {
		return fmt.Errorf("set sandbox search path: %w", err)
	}

	statements := []struct {
		sql  string
		args []any
	}{
		{`insert into tenants (slug, plan, region, status, created_at)
		  select 'tenant-' || g,
		         (array['starter','growth','enterprise'])[(g % 3) + 1],
		         (array['kr','us','eu'])[(g % 3) + 1],
		         'active',
		         timestamptz '2025-01-01 00:00:00+00' + (g || ' minutes')::interval
		  from generate_series(1, $1) g`, []any{profile.Tenants}},
		{`insert into users (tenant_id, external_key, email, status, last_seen_at, created_at, profile)
		  select ((g - 1) % $2) + 1,
		         'user-' || g,
		         'user-' || g || '@example.test',
		         case when g % 20 = 0 then 'inactive' else 'active' end,
		         timestamptz '2025-07-01 00:00:00+00' - ((g + $3) % 1440 || ' minutes')::interval,
		         timestamptz '2024-01-01 00:00:00+00' + (g % 525600 || ' minutes')::interval,
		         jsonb_build_object('segment', (array['casual','regular','power'])[(g % 3) + 1])
		  from generate_series(1, $1) g`, []any{profile.Users, profile.Tenants, seed}},
		{`insert into products (tenant_id, sku, name, category, price, status, attributes, created_at)
		  select ((g - 1) % $2) + 1,
		         'sku-' || g,
		         'Product ' || g,
		         (array['food','digital','service','retail'])[(g % 4) + 1],
		         ((g % 50000) + 100)::numeric / 100,
		         case when g % 25 = 0 then 'inactive' else 'active' end,
		         jsonb_build_object('color', (array['red','blue','green'])[(g % 3) + 1], 'weight', g % 100),
		         timestamptz '2024-01-01 00:00:00+00' + (g % 525600 || ' minutes')::interval
		  from generate_series(1, $1) g`, []any{profile.Products, profile.Tenants}},
		{`insert into inventory (tenant_id, product_id, warehouse_id, available, reserved, sold, version, updated_at)
		  select tenant_id, product_id, (product_id % 4) + 1,
		         100 + (product_id % 900), product_id % 20, product_id % 100, 0,
		         timestamptz '2025-07-01 00:00:00+00'
		  from products`, nil},
		{`insert into orders (tenant_id, user_id, status, currency, total_amount, idempotency_key, created_at, updated_at)
		  select ((g - 1) % $2) + 1,
		         ((g - 1) % $3) + 1,
		         (array['pending','paid','shipped','completed','cancelled'])[(g % 5) + 1],
		         'KRW',
		         1000 + (g % 200000),
		         'order-key-' || g,
		         timestamptz '2025-01-01 00:00:00+00' + (g % 259200 || ' minutes')::interval,
		         timestamptz '2025-01-01 00:00:00+00' + (g % 259200 || ' minutes')::interval
		  from generate_series(1, $1) g`, []any{profile.Orders, profile.Tenants, profile.Users}},
		{`insert into order_items (order_id, product_id, quantity, unit_price)
		  select order_id,
		         ((order_id * 2 + item_no - 2) % $2) + 1,
		         1 + ((order_id + item_no) % 3),
		         500 + ((order_id + item_no) % 10000)
		  from generate_series(1, $1) order_id
		  cross join generate_series(1, 2) item_no`, []any{profile.Orders, profile.Products}},
		{`insert into payments (tenant_id, order_id, provider_key, status, amount, attempt_count, created_at, updated_at)
		  select tenant_id, order_id, 'provider-' || order_id,
		         case when order_id % 10 = 0 then 'failed' else 'captured' end,
		         total_amount, 1 + (order_id % 3), created_at, updated_at
		  from orders
		  where order_id % 5 <> 0`, nil},
		{`insert into idempotency_keys (tenant_id, key, operation, request_hash, status, response, expires_at, created_at)
		  select ((g - 1) % $2) + 1, 'idem-' || g, 'create-order', md5(g::text), 'completed',
		         jsonb_build_object('orderId', g * 10),
		         timestamptz '2026-01-01 00:00:00+00',
		         timestamptz '2025-01-01 00:00:00+00'
		  from generate_series(1, greatest($1 / 10, 1)) g`, []any{profile.Orders, profile.Tenants}},
		{`insert into job_queue (tenant_id, queue, payload, priority, status, available_at, created_at)
		  select ((g - 1) % $2) + 1, (array['email','outbox','billing'])[(g % 3) + 1],
		         jsonb_build_object('job', g), g % 10, 'ready',
		         timestamptz '2025-07-01 00:00:00+00' - (g % 60 || ' seconds')::interval,
		         timestamptz '2025-07-01 00:00:00+00' - (g % 86400 || ' seconds')::interval
		  from generate_series(1, greatest($1 / 100, 1)) g`, []any{profile.HistoryRows, profile.Tenants}},
		{`insert into outbox_events (tenant_id, aggregate_type, aggregate_id, event_type, payload, occurred_at, published_at)
		  select ((g - 1) % $2) + 1, 'order', ((g - 1) % $3) + 1,
		         'order.updated', jsonb_build_object('sequence', g),
		         timestamptz '2025-01-01 00:00:00+00' + (g % 2592000 || ' seconds')::interval,
		         case when g % 10 = 0 then null else timestamptz '2025-07-01 00:00:00+00' end
		  from generate_series(1, greatest($1 / 2, 1)) g`, []any{profile.HistoryRows, profile.Tenants, profile.Orders}},
		{`insert into api_requests (tenant_id, user_id, route, method, status_code, duration_ms, database_ms, query_count, created_at)
		  select ((g - 1) % $2) + 1, ((g - 1) % $3) + 1,
		         (array['/orders','/products','/inventory','/payments'])[(g % 4) + 1],
		         case when g % 5 = 0 then 'POST' else 'GET' end,
		         case when g % 100 = 0 then 500 else 200 end,
		         5 + ((g * 17 + $4) % 900),
		         1 + ((g * 7 + $4) % 300),
		         1 + (g % 12),
		         timestamptz '2025-06-01 00:00:00+00' + (g % 2592000 || ' seconds')::interval
		  from generate_series(1, $1) g`, []any{profile.HistoryRows, profile.Tenants, profile.Users, seed}},
	}

	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
			return fmt.Errorf("seed basic sandbox template: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `analyze tenants, users, products, inventory, orders,
		order_items, payments, idempotency_keys, job_queue, outbox_events, api_requests`); err != nil {
		return fmt.Errorf("analyze basic sandbox template: %w", err)
	}
	return nil
}
