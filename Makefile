GO_IMAGE ?= golang:1.25-alpine
NODE_IMAGE ?= node:24-alpine
DATABASE_URL ?= postgres://lab:lab@host.docker.internal:54329/consistency_lab?sslmode=disable
GO_MOD_CACHE ?= pg-consistency-lab-go-mod
GO_BUILD_CACHE ?= pg-consistency-lab-go-build
GO_DOCKER = docker run --rm --add-host=host.docker.internal:host-gateway -v "$(GO_MOD_CACHE):/go/pkg/mod" -v "$(GO_BUILD_CACHE):/root/.cache/go-build" -v "$(CURDIR):/workspace" -w /workspace $(GO_IMAGE)
GO_DOCKER_DB = docker run --rm --add-host=host.docker.internal:host-gateway -e DATABASE_URL="$(DATABASE_URL)" -v "$(GO_MOD_CACHE):/go/pkg/mod" -v "$(GO_BUILD_CACHE):/root/.cache/go-build" -v "$(CURDIR):/workspace" -w /workspace $(GO_IMAGE)

.PHONY: fmt test test-integration postgres bootstrap run api mcp dashboard-install dashboard-typecheck dashboard-test dashboard-build dashboard clean

fmt:
	$(GO_DOCKER) sh -c 'gofmt -w $$(find . -name "*.go" -type f)'

test:
	$(GO_DOCKER) go test ./...

test-integration: bootstrap
	$(GO_DOCKER_DB) go test -tags=integration ./...

postgres:
	docker compose up -d --wait postgres

bootstrap: postgres
	docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U lab -d consistency_lab -f /bootstrap/001_lab_control.sql

run: bootstrap
	$(GO_DOCKER_DB) go run ./cmd/pg-consistency-lab $(ARGS)

api: bootstrap
	docker run --rm --add-host=host.docker.internal:host-gateway -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 -e DATABASE_URL="$(DATABASE_URL)" -v "$(GO_MOD_CACHE):/go/pkg/mod" -v "$(GO_BUILD_CACHE):/root/.cache/go-build" -v "$(CURDIR):/workspace" -w /workspace $(GO_IMAGE) go run ./cmd/pg-consistency-api

mcp: bootstrap
	$(GO_DOCKER_DB) go run ./cmd/pg-consistency-mcp

dashboard-install:
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace/dashboard $(NODE_IMAGE) npm ci

dashboard-typecheck: dashboard-install
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace/dashboard $(NODE_IMAGE) npm run typecheck

dashboard-test: dashboard-install
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace/dashboard $(NODE_IMAGE) npm test

dashboard-build: dashboard-install
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace/dashboard $(NODE_IMAGE) npm run build

dashboard: dashboard-install
	docker run --rm --add-host=host.docker.internal:host-gateway -p 127.0.0.1:5173:5173 -v "$(CURDIR):/workspace" -w /workspace/dashboard $(NODE_IMAGE) npm run dev -- --host 0.0.0.0

clean:
	docker compose down -v
