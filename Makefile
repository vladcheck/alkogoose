.PHONY: proto gen-check swagger lint test build migrate-up migrate-down run ci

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
	if [ -z "$$DATABASE_URL" ]; then echo "DATABASE_URL is empty" >&2; exit 1; fi
	psql "$$DATABASE_URL" -f db/migrations/0001_init.up.sql

migrate-down:
	if [ -z "$$DATABASE_URL" ]; then echo "DATABASE_URL is empty" >&2; exit 1; fi
	psql "$$DATABASE_URL" -f db/migrations/0001_init.down.sql

run:
	go run ./cmd/gateway

ci: proto gen-check swagger build lint test
