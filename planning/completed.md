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

### Task: Linked-profile / `@handle` 3-tier address resolution

- **Classification:** feature
- **Completed:** 2026-12-28
- **Outcome:** Added anonymous 3-tier fallback for handle-only/website-linked posts: profile page/head/bio + profile embed caption scan with partial-address + city-hint geocoding, safe external website link scrape with HTML/JSON-LD address extraction, and Nominatim name/city top-result search. Added `fetch_profile`/`fetch_website`/`search_name_city` stages and `name_city_search` evidence type across OpenAPI/Go/TS; wired profile/website clients into API/server, updated web evidence list/hints, tests, glossary, TESTING and tracker.
- **Verification:** `make test` passed (contract lint/codegen drift, all Go packages including caption/profile/website/realflow/httpapi tests, Vitest 7 files/28 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; live API smoke resolved `DhOpK6Yskz7` to `J's Steak Frites` via `linked_profile` and preserved `DgaqWb_B-O8` → `Quetzal` regression; user confirmed profile/caption extraction and tests worked, with only address display verbosity reported for follow-up bug fix.
- **Follow-ups:** Concise address formatting bug task completed separately (below); parked native delivery spike and native-client contract follow-up remain in `planning/backlog.md`.

### Task: Concise geocoded address formatting

- **Classification:** bug
- **Completed:** 2026-12-28
- **Outcome:** Nominatim requests now include `addressdetails=1`; geocoder parses structured `address` fields (including US `state` and Canadian `province`) into `Location.ConciseAddress` formatted as `house_number road, locality, state postcode` with raw `display_name` fallback. Realflow uses concise address for tier-based `ExtractionResult.address` and `MapPin.address`; caption/fixture results unchanged; no contract/UI changes.
- **Verification:** `make test` passed (contract lint/codegen drift, all Go packages, Vitest 7 files/28 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; live API smoke on `DhOpK6Yskz7` returned `J's Steak Frites` with extraction and pin address `577 College Street, Toronto, Ontario M6G 1B2`; regression `DgaqWb_B-O8` returned `Quetzal` with `419 College St, Toronto, ON M5T 1T1`; user confirmed "looks good".
- **Follow-ups:** Future Google Maps adapter should populate the same concise-address field from Google `address_components`/formatted address and coordinates/optional place ID from Google geometry; old local stored submissions retain old strings until re-submitted.

### Task: Multi-restaurant extraction, aggregation, dedupe, and test bench UI

- **Classification:** feature
- **Completed:** 2026-12-29
- **Outcome:** Added multi-restaurant support across the contract and pipeline: OpenAPI arrays (`extractions`/`pins`, `expectedExtractions`/`expectedPins`), 5 migrated fixtures plus `multi-caption-address`, caption `ExtractAll`, shared `internal/dedupe` street/name-city duplicate rules preserving distinct branches, legacy store JSON migration, realflow cross-tier aggregation/dedupe/bounds with multiple geocodes/pins, fixture pipeline/HTTP API arrays, and web multi extraction cards, multiple map pins, unique map IDs, and history counts. Updated glossary/TESTING/tracker.
- **Verification:** `make test` passed (contract lint/codegen drift, all Go tests, Vitest 7 files/29 tests, `tsc --noEmit`, `next build`); live API smoke passed for the multi fixture, manual two-address caption, `DhOpK6Yskz7`, and `DgaqWb_B-O8`; follow-up Df3 smoke bugs fixed in the next completed task and user confirmed smoke passed (commit `5e7e342` plus follow-up `863ee23`).
- **Follow-ups:** Df3 follow-up completed separately; multi-location profile/website branch extraction handled by the next feature task.

### Task: Fix Df3 multi-restaurant capture, restaurant-name validation, classifier count, and clear stored pins

- **Classification:** bug
- **Completed:** 2026-12-29
- **Outcome:** Fixed `https://www.instagram.com/p/Df3UfaED6Ny/` to capture all 5 restaurants with validated names: head-only profile title parsing, `internal/naming` validation/query normalization, full directional address words, caption list/classifier extraction, cleaned city hints, bio/meta address priority over profile captions, geocoder-name fallback, and bio intersection fallback for Lou Fast Food. `classify_evidence` now shows initial candidate count/labels. Added OpenAPI `DELETE /v1/submissions` (`clearSubmissions`, 204), persistent store `Clear`, web client support, and a confirmed **Clear stored pins** button that clears history/map/latest result while keeping fixtures. Updated `GLOSSARY.md`, `TESTING.md` (R16/R17), and planning tracker. No database migrations required.
- **Verification:** `make test` passed (Redocly lint/codegen drift, all Go packages, Vitest 7 files/33 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; live API smoke returned 5 validated Df3 extractions/pins (`Shawarma AL Mouna`, `Lou Fast Food`, `Moo Shu Ice Cream & Kitchen`, `Di Rienzo’s Grocery`, `Nagi Sushi 🍣`) with `classify_evidence` count 5, preserved `DhOpK6Yskz7`/`DgaqWb_B-O8` regressions, and verified `DELETE /v1/submissions` returned 204 with an empty list; user confirmed manual smoke test passed.
- **Follow-ups:** Prior multi-restaurant extraction task remains parked in `planning/backlog.md` pending any remaining broader manual confirmation; user handles Git commit.

### Task: Windows support for the Makefile

- **Classification:** feature
- **Completed:** 2026-12-31
- **Outcome:** Added Windows support for all Make targets via `ifeq ($(OS),Windows_NT)` dispatch in `Makefile` while preserving Unix `.sh`/`rm -f` recipes; added `scripts/contract-check.ps1` (temp regenerate-and-diff with readable unified diff and cleanup), `scripts/dev.ps1` (env defaults/overrides, temp API build, API + Next dev processes, URL output, `taskkill /T /F` cleanup, exit-code propagation), and `scripts/tests/ps-scripts.tests.ps1` wired into Windows `make test` as `ps-test`; Windows `clean-local-data` uses PowerShell `Remove-Item`; documented Windows prerequisites/scripts/smoke rows in `TESTING.md`.
- **Verification:** `make test` passed on Windows (contract lint and codegen drift check, all Go packages, Vitest 9 files/37 tests, `tsc --noEmit`, `next build`, PowerShell script tests 44 passed); `make contract-check` matched with tracked files unchanged; temp-copy drift simulation exited 1 with readable diff; `make dev` defaults and overrides (`API_ADDR=127.0.0.1:8099`, `WEB_PORT=3100`) served HTTP 200 and cleaned process tree/temp dir on exit; `make clean-local-data` passed present/absent; Review Round 1 found no source issues and reran Redocly lint, TypeScript typecheck, and PowerShell tests (44 passed); user confirmed manual smoke checklist passed.
- **Follow-ups:** Testing stage skipped at user direction (waived); parked optimization task remains in `planning/backlog.md`; user handles Git commit.
