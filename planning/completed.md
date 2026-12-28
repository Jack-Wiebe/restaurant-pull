# Completed

Record tasks here only after the user confirms completion, grouped by phase when a phase finishes.

## Standalone tasks

### Task: Local share-flow test bench

- **Classification:** feature
- **Completed:** 2026-12-27
- **Outcome:** Added OpenAPI 3.0.3 contract and Go/TypeScript codegen (`contracts/openapi.yaml`, `scripts/contract-check.sh`); Go service with 5 fixture scenarios/synthetic media, validated loader, deterministic mock pipeline (6 stages, `mock: true`), JSON-persisted submission store, strict HTTP handlers and tests (`services/api/`, `fixtures/`); Next.js test bench with editable simulator form, evidence-profile toggles, media previews, submission history, pipeline timeline, mock labels, and Leaflet/OSM pin map (`web/`); updated `GLOSSARY.md`, `TESTING.md`, `Makefile`, `scripts/dev.sh`, `.gitignore`, and planning tracker.
- **Verification:** `make test` passed (Redocly contract lint + codegen drift check, Go fixtures/pipeline/store/httpapi tests, Vitest 6 files/20 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; headless Chromium dev smoke passed; user manual smoke checklist in `TESTING.md` passed (confirmed 2026-12-27).
- **Follow-ups:** Native delivery spike remains parked in `planning/backlog.md`; out-of-scope real extraction/uploads/auth/Google Maps stay for future slices.

### Task: Real caption fetch, address extraction, geocoding, and provenance

- **Classification:** feature
- **Completed:** 2026-12-27
- **Outcome:** Added Real Share mode: OpenAPI contract provenance/mode/fetch_caption/502 updates with Go/TS codegen; `internal/instagram` public embed caption fetch and parser with manual fallback; `internal/caption` deterministic US/Canada caption-address extraction; `internal/geocode` Nominatim client; `internal/realflow` real pipeline; fixture/real branch in HTTP API with failure persistence; Next.js mode switch, Real Share form, payload/caption display, provenance badges, and real pin/map integration; docs/glossary/TESTING updates.
- **Verification:** `make test` passed (contract lint/codegen drift, Go tests, Vitest 7 files/28 tests, `tsc --noEmit`, `next build`); `go vet ./...` and `go test -count=1 ./...` passed; live Go API and headless Chromium Real Share smoke passed; user manual smoke run found a name-cleanup bug (fixed in next task) and confirmed results after the fix.
- **Follow-ups:** Linked-profile/`@handle` address resolution recorded in `planning/backlog.md` after `https://www.instagram.com/p/DhOpK6Yskz7/` showed caption-only `@jssteakfrites` mention with address elsewhere.

### Task: Fix trailing parenthetical/bracket cleanup in caption restaurant name

- **Classification:** bug
- **Completed:** 2026-12-27
- **Outcome:** Updated `internal/caption` name cleanup to strip trailing balanced/unmatched parentheticals and surrounding separators while preserving interior parentheses; added regression tests for the Quetzal caption (`https://www.instagram.com/p/DgaqWb_B-O8/`) and parenthetical variants; added `TESTING.md` R11 regression smoke.
- **Verification:** `go test ./internal/caption`, `go vet ./...`, `go test -count=1 ./...`, and `make test` passed; live Go API smoke on the reported URL resolved `Quetzal` with address `419 College St, Toronto, ON M5T 1T1` and a real geocoded pin; user confirmed "looks good".
- **Follow-ups:** Linked-profile/`@handle` resolution remains in `planning/backlog.md`.
