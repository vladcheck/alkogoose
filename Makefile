.PHONY: proto gen-check swagger lint test build migrate-up migrate-down run dev redeploy ci web-install web-lint web-test web-build web-e2e ci-web

# Mirrors CI jobs.

proto:
	buf lint && buf generate

gen-check:
	buf generate && git diff --exit-code gen/

swagger:
	python3 -c "from openapi_spec_validator import validate; import yaml; validate(yaml.safe_load(open('api/swagger.yaml'))); print('spec OK')"
	npx -y @redocly/cli lint api/swagger.yaml --config .redocly.yaml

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

web-install:
	cd web && pnpm install --frozen-lockfile

web-lint:
	cd web && pnpm run lint && pnpm run typecheck

web-test:
	cd web && pnpm run coverage

web-build:
	cd web && pnpm run build

web-e2e:
	cd web && pnpm run build && pnpm exec playwright install --with-deps chromium && pnpm exec playwright test

ci-web: web-lint web-test web-build

ci: proto gen-check swagger build lint test web-lint web-test web-build
