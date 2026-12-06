.PHONY: proto gen-check swagger format lint test build migrate-up migrate-down run dev redeploy ci web-install web-format web-typecheck web-lint web-test web-build web-e2e ci-web split-up split-up-alt split-down split-e2e

# Mirrors CI jobs.

proto:
	buf lint && buf generate

gen-check:
	buf generate && git diff --exit-code gen/

swagger:
	python3 -c "from openapi_spec_validator import validate; import yaml; validate(yaml.safe_load(open('api/swagger.yaml'))); print('spec OK')"
	npx -y @redocly/cli lint api/swagger.yaml --config .redocly.yaml

format:
	golangci-lint fmt

lint:
	go vet ./... && golangci-lint run ./...

test:
	go test -race -coverprofile=coverage.out ./...

build:
	go build ./...

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

run:
	go run ./cmd/gateway

dev:
	./scripts/dev.sh

redeploy:
	./scripts/redeploy.sh

# Split microservices stack (ADR-0005): thin gateway :8080 + services :8081-8084.
split-up:
	docker compose --profile frontend up -d --build

# Same stack on :28080-28084 for machines with busy default ports.
split-up-alt:
	docker compose -f docker-compose.yml -f docker-compose.alt-ports.yml --profile frontend up -d --build

split-down:
	docker compose --profile frontend down

# End-to-end flows against the split stack (override BASE for alt ports).
split-e2e:
	./scripts/microservices-e2e.sh

web-install:
	cd web && pnpm install --frozen-lockfile

web-format:
	cd web && pnpm run format

web-typecheck:
	cd web && pnpm run typecheck

web-lint:
	cd web && pnpm run lint

web-test:
	cd web && pnpm run coverage

web-build:
	cd web && pnpm run build

web-e2e:
	cd web && pnpm run build && pnpm exec playwright install --with-deps chromium && pnpm exec playwright test

ci-backend: format lint test build

ci-web: web-format web-lint web-typecheck web-test web-build

ci: proto gen-check swagger ci-backend ci-web
