.PHONY: contracts gen-go gen-ts contract-lint contract-check api-test web-test web-typecheck web-build ps-test test dev clean-local-data

OPENAPI := contracts/openapi.yaml

ifeq ($(OS),Windows_NT)
PS := powershell -NoProfile -ExecutionPolicy Bypass -File
CONTRACT_CHECK := $(PS) scripts/contract-check.ps1
DEV := $(PS) scripts/dev.ps1
CLEAN_LOCAL_DATA := powershell -NoProfile -ExecutionPolicy Bypass -Command "if (Test-Path 'services/api/data/submissions.json') { Remove-Item -Force 'services/api/data/submissions.json' }"
PS_TEST := ps-test
else
CONTRACT_CHECK := ./scripts/contract-check.sh
DEV := ./scripts/dev.sh
CLEAN_LOCAL_DATA := rm -f services/api/data/submissions.json
PS_TEST :=
endif

contracts: gen-go gen-ts

gen-go:
	cd services/api && go tool oapi-codegen -config oapi-codegen.yaml ../../$(OPENAPI)

gen-ts:
	cd web && pnpm run gen:api

contract-lint:
	cd web && pnpm exec redocly lint --config ../.redocly.yaml ../$(OPENAPI)

contract-check: contract-lint
	$(CONTRACT_CHECK)

api-test:
	cd services/api && go test ./...

web-test:
	cd web && pnpm test

web-typecheck:
	cd web && pnpm typecheck

web-build:
	cd web && pnpm build

ps-test:
	$(PS) scripts/tests/ps-scripts.tests.ps1

test: contract-check api-test web-test web-typecheck web-build $(PS_TEST)

dev:
	$(DEV)

clean-local-data:
	$(CLEAN_LOCAL_DATA)
