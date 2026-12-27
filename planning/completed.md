# Completed

Record tasks here only after the user confirms completion, grouped by phase when a phase finishes.

## Standalone tasks

### Task: Local share-flow test bench

- **Classification:** feature
- **Completed:** 2026-12-27
- **Outcome:** Added OpenAPI 3.0.3 contract and Go/TypeScript codegen (`contracts/openapi.yaml`, `scripts/contract-check.sh`); Go service with 5 fixture scenarios/synthetic media, validated loader, deterministic mock pipeline (6 stages, `mock: true`), JSON-persisted submission store, strict HTTP handlers and tests (`services/api/`, `fixtures/`); Next.js test bench with editable simulator form, evidence-profile toggles, media previews, submission history, pipeline timeline, mock labels, and Leaflet/OSM pin map (`web/`); updated `GLOSSARY.md`, `TESTING.md`, `Makefile`, `scripts/dev.sh`, `.gitignore`, and planning tracker.
- **Verification:** `make test` passed (Redocly contract lint + codegen drift check, Go fixtures/pipeline/store/httpapi tests, Vitest 6 files/20 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; headless Chromium dev smoke passed; user manual smoke checklist in `TESTING.md` passed (confirmed 2026-12-27).
- **Follow-ups:** Native delivery spike remains parked in `planning/backlog.md`; out-of-scope real extraction/uploads/auth/Google Maps stay for future slices.
