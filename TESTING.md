# Testing

This project requires testing for every feature, bug, and chore. Every approved plan includes a test approach; every handoff includes test results and a manual smoke-test checklist.

## Automated checks

- Code changes add or extend automated tests and are implemented in small red-green TDD slices.
- Docs/config-only changes use deterministic checks where available (validator, static checks, link checks). Do not contrive assertions for prose.
- If no executable or automated check is possible, the plan and handoff state why and name the concrete check or verification that replaces it.

Commands for this project:

```sh
# Regenerate Go + TypeScript API code from contracts/openapi.yaml
make contracts

# Lint the OpenAPI contract and verify generated code is in sync
make contract-lint
make contract-check

# Go API tests (fixtures, mock pipeline, JSON store, HTTP handlers)
cd services/api && go test ./...

# Web test bench unit/component tests, typecheck, production build
cd web && pnpm test
cd web && pnpm typecheck
cd web && pnpm build

# All automated checks (contract + Go + web tests/typecheck/build)
make test
```

First-time setup for the web package:

```sh
pnpm install --dir web
```

## Test layers and seams

- **OpenAPI contract:** `contracts/openapi.yaml` is the source of truth. `scripts/contract-check.sh` regenerates Go and TypeScript outputs in a temp directory and diffs them against committed files, so generated code cannot silently drift.
- **Go fixtures/pipeline:** `internal/fixtures` tests fixture loading, validation failures, and media path resolution; `internal/pipeline` tests payload-type detection, validation errors, evidence-profile override, and deterministic mock stages/extraction/pin for every scenario.
- **Go store/API:** `internal/store` uses temp directories to test JSON persistence, newest-first ordering, corrupt files, duplicate ids, and concurrent writes. `internal/httpapi` uses `httptest` against the generated strict server for success/error/media/not-found/routing behavior plus persistence across a store restart.
- **Web API client:** `src/lib/api/client.test.ts` stubs `fetch` and verifies generated client paths/bodies and `ApiError` mapping from the contract's error envelope.
- **Web UI:** Vitest + jsdom + React Testing Library cover the simulator form (fixture payload/media, editing, evidence toggles, validation), `TestBench` load/submit/history/error flows, stage timeline rendering, and the pure pin mapper. `MapView` tests mock `react-leaflet`/`leaflet` to assert tile URL, marker positions, and popup contents without needing a real browser layout.
- **Manual smoke:** real Leaflet/OSM rendering and the full browser flow are verified by the checklist below.

## Local dev run

```sh
# Both servers (Go API on 127.0.0.1:8080, Next.js on 127.0.0.1:3000)
make dev

# Or separately
cd services/api && go run ./cmd/server
cd web && pnpm dev
```

The Go API defaults to `-fixtures ../../fixtures -data data/submissions.json` when run from `services/api`. `make clean-local-data` removes the local persistence file so the test bench starts empty. The API binds to `127.0.0.1` only and has no auth; this is a local mock test bench, not a production service.

## Manual smoke-test checklist

Run after starting `make dev` and opening `http://127.0.0.1:3000`.

| # | Action or command | Expected result | Result |
|---|---|---|---|
| 1 | Open `http://127.0.0.1:3000` | Page shows "Restaurant Pull", "Local share-flow test bench", the simulator form, empty latest-submission state, empty map, and "No submissions yet." | [ ] |
| 2 | Inspect the Fixture scenario selector | Exactly 5 fixtures: Address in caption, Address on linked restaurant profile, Address only on restaurant website, Restaurant only visible in image, Restaurant only named in audio. | [ ] |
| 3 | Select each fixture in turn | URL/caption fields update to that fixture's payload; evidence checkboxes match its evidence profile; image/audio fixture media previews load through `/api/v1/fixtures/...`. | [ ] |
| 4 | Submit each of the 5 fixtures with defaults | Each returns a submission with "Mock output" badge, 6 succeeded pipeline stages, mock restaurant/address, and a pin marker on the Leaflet/OSM map; clicking a marker shows restaurant name and address. | [ ] |
| 5 | Edit a caption or URL and submit | Stored submission shows the edited payload and computed payload types; mock extraction remains fixture-defined and still labeled "Mock output". | [ ] |
| 6 | Clear URL and caption on a fixture with no media, then submit | Inline alert "Add a URL or caption to share."; no new submission created. | [ ] |
| 7 | Uncheck all evidence types, then submit | Inline alert "Select at least one evidence type."; no new submission created. | [ ] |
| 8 | Submit one fixture, stop and restart `make dev`, reload the page | Previous submission and its map pin are still listed (persisted in `services/api/data/submissions.json`). | [ ] |
| 9 | `curl -s http://127.0.0.1:8080/v1/submissions` and `make contract-check` | API returns JSON submissions; contract lint and Go/TS generation match `contracts/openapi.yaml`. | [ ] |
| 10 | `curl -s -X POST http://127.0.0.1:8080/v1/submissions -H 'content-type: application/json' -d '{"payload":{},"simulation":{"fixtureId":"caption-address"}}'` | HTTP 400 with JSON `{"error":{"code":"empty_payload","message":"..."}}`. | [ ] |
