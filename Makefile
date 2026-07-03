SHELL := /bin/bash
DATABASE_URL ?= postgres://urlbase:urlbase@localhost:5432/urlbase?sslmode=disable
MIGRATE := go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3

.PHONY: dev-stack migrate dev-apid dev-redirectd fmt lint test-unit test-integration test-web test-e2e test coverage loadtest

dev-stack:
	docker compose -f deploy/docker-compose.yml up -d --wait

migrate:
	$(MIGRATE) -path deploy/migrations -database "$(DATABASE_URL)" up

dev-apid:
	go run ./cmd/apid

dev-redirectd:
	go run ./cmd/redirectd

fmt:
	gofmt -l -w cmd internal
	cd web && npm run format

lint:
	test -z "$$(gofmt -l cmd internal)" || (gofmt -l cmd internal && exit 1)
	go vet ./...
	cd web && npm run lint && npm run typecheck && npm run format:check

test-unit:
	go test -short ./internal/... ./cmd/...

test-integration:
	go test -run Integration ./internal/... ./cmd/...

test-web:
	cd web && npm run typecheck && npm run lint

test-e2e:
	cd web && npm run test:e2e

# Coverage floor (SC-012): 80% on internal/ domain packages.
COVER_PKGS := ./internal/links/...,./internal/analytics/...,./internal/safety/...,./internal/identity/...
coverage:
	go test -coverprofile=coverage.out -coverpkg=$(COVER_PKGS) ./internal/...
	@total=$$(go tool cover -func=coverage.out | awk '/^total:/ {gsub(/%/,"",$$3); print $$3}'); \
	echo "coverage: $$total% (floor 80%)"; \
	awk "BEGIN {exit !($$total >= 80)}" || (echo "FAIL: coverage below 80%" && exit 1)

test: test-unit test-integration test-web coverage

loadtest:
	k6 run loadtest/redirects.js
