.PHONY: contracts gen-go gen-ts contract-lint contract-check api-test web-test web-typecheck web-build test dev clean-local-data

OPENAPI := contracts/openapi.yaml

contracts: gen-go gen-ts

gen-go:
	cd services/api && go tool oapi-codegen -config oapi-codegen.yaml ../../$(OPENAPI)

gen-ts:
	cd web && pnpm run gen:api

contract-lint:
	cd web && pnpm exec redocly lint --config ../.redocly.yaml ../$(OPENAPI)

contract-check: contract-lint
	./scripts/contract-check.sh

api-test:
	cd services/api && go test ./...

web-test:
	cd web && pnpm test

web-typecheck:
	cd web && pnpm typecheck

web-build:
	cd web && pnpm build

test: contract-check api-test web-test web-typecheck web-build

dev:
	./scripts/dev.sh

clean-local-data:
	rm -f services/api/data/submissions.json
