# In progress

Exactly one active Task belongs here. Definitions for Backlog, Phase, Task, Plan, Slice, Dependency, Checkpoint, and session todos live in the project `GLOSSARY.md`.

## Task: Real caption fetch, address extraction, geocoding, and provenance

- **Classification:** feature
- **Phase:** None (standalone task)
- **Status:** In review — implementation complete, automated checks pending final run; awaiting user live smoke confirmation
- **Approved plan:**
  - **Goal:** Add a separate Real Share mode: paste a public Instagram post/reel URL, fetch its caption from the public embed page (manual caption fallback), extract restaurant name + US/Canada address with deterministic Go rules, geocode with free OpenStreetMap/Nominatim, and show real vs mock provenance throughout API/UI. Fixture mode remains deterministic mock regression baseline.
  - **Contract changes:** OpenAPI 3.0.3 updates: `StageName` adds `fetch_caption`; add `Provenance` (`mock`/`real`) and `SubmissionMode` (`mock`/`hybrid`/`real`); add required `source` to `PipelineStage` and `ExtractionResult`; replace `Submission.mock` with `Submission.mode`; add 502 ErrorResponse for `POST /v1/submissions` caption fetch failure; fixture `expectedExtraction.source` must be `mock`. `POST /v1/submissions` with `simulation` runs fixture/mock pipeline; without `simulation` runs real pipeline. Real request requires public Instagram `/p/` or `/reel/` URL (`/reels/` normalized), optional manual caption in `payload.text`.
  - **Real pipeline stages (all source real):** capture → fetch_caption (fetch embed caption; skipped when manual caption supplied) → classify_evidence (`caption`) → extract_candidate (rule parser; failure stored `status: failed`) → resolve_restaurant (caption candidate accepted; no external directory lookup yet) → geocode (Nominatim; failure stored `status: failed`, no pin) → create_pin. Caption fetch failure returns 502 `caption_fetch_failed`; no submission stored. UI guides manual caption retry.
  - **Extraction rules:** US + Canada street addresses (street number/name/suffix, optional unit, city, state/province code, ZIP/postal); deterministic restaurant-name cues from caption text preceding the address (`at`, `try`, `from`, etc.); documented supported patterns; explicit failure rather than fabricated data.
  - **Caption fetch:** restrict to Instagram hosts/post/reel paths, HTTPS canonical embed URL, timeout, size cap, identifying User-Agent, parse escaped caption JSON from embed HTML; typed errors.
  - **Geocoder:** `Geocoder` interface + Nominatim client with configurable base URL, required identifying User-Agent, timeout, size cap, ≤1 request/sec limiter; tests use `httptest` fake; server flags/env provide defaults.
  - **Web UI:** mode switch between Fixture simulator (existing behavior, updated `mode`/`source` badges) and Real Share mode (URL + optional manual caption field, submit without simulation, fetch-error guidance/manual retry, payload caption display, mode badge, per-stage source badges, real extraction heading, real pin). Map/pins shared; history includes both modes.
  - **Acceptance criteria:** contract lint + Go/TS drift checks pass; Go unit/handler tests cover URL parsing/fetch parser/extractor/geocoder/real & fixture pipeline/provenance/failure states; Vitest/RTL tests cover mode switch/real flow/manual fallback/error states/provenance badges/fixture regression; typecheck/build pass; docs/glossary/TESTING updated; manual smoke includes user-provided public Instagram URL(s) (live network).
  - **Test approach:** offline deterministic Go tests with synthetic/recorded embed HTML + httptest geocoder + injected fetcher/geocoder; contract lint/codegen; Vitest/RTL; live manual smoke only with user URLs.
  - **Likely files/seams:** `contracts/openapi.yaml`; `services/api/internal/{instagram,caption,geocode,realflow,pipeline,httpapi,fixtures}`; `services/api/cmd/server/main.go`; `fixtures/scenarios/*.json`; `web/src/components/{TestBench,RealShareForm,SubmissionDetail,PipelineStages,SimulatorForm}.tsx`; tests; `GLOSSARY.md`; `TESTING.md`; `planning/`.
  - **Risks/mitigations:** unofficial/fragile Instagram embed (manual fallback, typed errors, no live tests); Nominatim policy/availability (UA, throttle, configurable endpoint, test fakes); rule extractor limits (documented patterns, explicit failures, synthetic + user-sample tests); contract breaking changes (no external consumers yet); security (host restriction, timeout/size cap, no SSRF, local-only store).
- **Slices:**
  - [x] Slice 1 — Contract + provenance codegen and fixtures
    - **Done when:** contract includes new enum/fields/502; fixtures include `source: mock`; Go/TS generated code compiles and contract-check passes.
    - **Depends on:** nothing
    - **Status:** done
  - [x] Slice 2 — Instagram caption fetch package
    - **Done when:** URL parsing/normalization, embed fetch client, caption HTML parser, typed errors; unit/httptest tests pass.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 3 — Caption-address rule extractor
    - **Done when:** US/Canada address + restaurant-name extraction and failure cases covered by table tests.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 4 — Nominatim geocoder package
    - **Done when:** client + interface with UA/timeout/size/rate limit; httptest tests pass.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 5 — Real pipeline + Go API integration
    - **Done when:** fixture/real branching, provenance/mode, fetch failure 502, failed extraction/geocode states, handler/pipeline tests and server config pass.
    - **Depends on:** Slices 2, 3, 4
    - **Status:** done
  - [x] Slice 6 — Web Real Share mode + provenance UI
    - **Done when:** mode switch, real form/manual fallback, payload caption, mode/source badges, real pin, updated fixture tests, Vitest/typecheck/build pass.
    - **Depends on:** Slice 5
    - **Status:** done
  - [x] Slice 7 — Docs, tracker, verification
    - **Done when:** GLOSSARY/TESTING/tracker updated; full checks pass; manual smoke checklist + commit message prepared; task in review until user confirms smoke.
    - **Depends on:** Slice 6
    - **Status:** done
- **Latest checkpoint:**
  - Done: Slices 1–7 implemented: contract provenance/mode/fetch_caption/502 + fixture source updates + Go/TS codegen; `internal/instagram` caption fetch/parser; `internal/caption` rule extractor; `internal/geocode` Nominatim client; `internal/realflow` real pipeline; `httpapi` fixture/real branching + 502/failed persistence; server flags/env; web mode switch + Real Share form + manual caption fallback + payload display + mode/source badges + updated tests; docs (`GLOSSARY.md`, `TESTING.md`, tracker).
  - Current state: In review; awaiting user live smoke using public Instagram URL(s).
  - Checks/tests run: `make test` passed — contract lint + codegen drift; Go tests all packages; Vitest 7 files / 28 tests; `tsc --noEmit`; `next build`. `go vet ./...` and `go test -count=1 ./...` passed. Live Go API smoke passed: real embed fetch of public example URL produced caption and failed honestly on no-address extraction; manual caption + live Nominatim geocode resolved with real pin. Headless Chromium real-flow smoke passed: Real Share switch, fetch-failure 502 guidance/manual fallback, manual caption retry, Real output/extraction/pin, map marker/popup; expected 502 network console log from intentional failure path.
  - Next action: User runs manual smoke checklist in `TESTING.md` (fixture regression + Real Share with provided public URL(s)); report results, then confirm completion for `planning/completed.md` (user handles Git commit).
  - Open decisions: none; awaiting user-provided public Instagram URL(s) for live smoke.
