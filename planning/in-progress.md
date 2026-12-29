# In progress

Exactly one active Task belongs here. Definitions for Backlog, Phase, Task, Plan, Slice, Dependency, Checkpoint, and session todos live in the project `GLOSSARY.md`.

## Task: Multi-restaurant extraction, aggregation, dedupe, and test bench UI

- **Classification:** feature
- **Phase:** None (standalone task)
- **Status:** In review — implementation and automated checks complete; awaiting user manual smoke confirmation
- **Approved plan:**
  - **Goal:** One shared post can contain multiple restaurants. Aggregate results across caption, profile, website, and name/city tiers; suppress duplicates; represent multiple extractions/pins in the contract, fixtures, store, and test bench UI.
  - **Locked decisions:**
    - Aggregate across all applicable tiers (caption all addresses; profile all handles/profile content; website all links/pages; name/city search only for unresolved candidates).
    - Dedupe by normalized street address match OR normalized name+city match; priority `caption` > `linked_profile` > `website` > `name_city_search`; keep distinct branches; merge missing pin/name details into preferred result.
    - Contract arrays: `Submission.extractions: [ExtractionResult]`, `Submission.pins: [MapPin]`; `Fixture.expectedExtractions`, `Fixture.expectedPins`.
    - Add `multi-caption-address` fixture (two restaurants) + migrate legacy stored JSON singular extraction/pin to arrays on load.
    - Bounded external work: up to 10 captured restaurants, bounded handles/links/geocode attempts per tier.
  - **Backend:** `internal/caption` adds `ExtractAll` with multi address/name pairing and connector cleanup; shared normalization/dedupe package; realflow collector aggregates all tiers with dedupe/priority/bounds, multiple geocodes/extractions/pins, stage/status semantics (`resolved` if >=1 pin, `failed` otherwise; extract_candidate failed only means no caption candidates but fallback continues); fixture pipeline returns arrays; store migrates legacy JSON; httpapi returns arrays.
  - **Web:** `SubmissionDetail` lists all extractions and pins; `pinsFromSubmissions` flattens all pins with unique IDs; history shows multi count; fixture mode shows multi fixture; tests updated.
  - **Docs:** GLOSSARY (multi-restaurant submission, aggregated extraction results, duplicate suppression/dedupe key), TESTING multi smoke, tracker.
  - **Contract/fixture changes:** OpenAPI update; regenerate Go/TS; update existing 5 fixture JSONs to arrays; add `multi-caption-address`; loader validates arrays/consistency/source mock.
  - **Risks:** false merges from dedupe (user-approved rule), external call expansion/bounds, profile/website noise, breaking array contract (no external clients yet; legacy store migration), partial geocode/status semantics, UI multiple cards/pins.
- **Slices:**
  - [x] Slice 1 — Contract arrays + fixture schema/fixtures/codegen + loader
    - **Done when:** OpenAPI arrays, 5 fixtures migrated + multi fixture added, loader validates arrays, Go/TS regenerated, contract lint/drift pass.
    - **Depends on:** nothing
    - **Status:** done
  - [x] Slice 2 — Caption multi-extraction + dedupe helpers
    - **Done when:** `ExtractAll`, connector cleanup, shared normalization/dedupe tests pass.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 3 — Store migration
    - **Done when:** legacy singular JSON loads into arrays; arrays roundtrip; tests pass.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 4 — Realflow multi-tier aggregation/dedupe
    - **Done when:** all-tier aggregation, dedupe priority/merge, multi geocode/pin, bounds, stage/status tests pass.
    - **Depends on:** Slice 2
    - **Status:** done
  - [x] Slice 5 — Fixture pipeline + HTTP API multi results
    - **Done when:** fixture pipeline arrays, handler multi fixture/real tests, persistence pass.
    - **Depends on:** Slices 1, 3, 4
    - **Status:** done
  - [x] Slice 6 — Web multi extraction/pin UI + tests
    - **Done when:** multi cards/pins/list/map flatten/history tests, typecheck/build pass.
    - **Depends on:** Slice 5
    - **Status:** done
  - [x] Slice 7 — Docs/tracker/final verification
    - **Done when:** GLOSSARY/TESTING/tracker updated; full checks pass; live smoke multi fixture + regressions; handoff.
    - **Depends on:** Slice 6
    - **Status:** done
- **Latest checkpoint:**
  - Done: Slices 1–7 implemented: OpenAPI arrays (`extractions`/`pins`, `expectedExtractions`/`expectedPins`), 5 fixtures migrated + `multi-caption-address`, codegen; caption `ExtractAll` + connector cleanup; `internal/dedupe` normalization/duplicate rule; legacy store JSON migration; realflow all-tier aggregation/dedupe/bounds/multi pins; fixture pipeline arrays; HTTP API arrays + multi tests; web multi extraction cards/pins, map flattening with unique IDs, history counts; GLOSSARY/TESTING/tracker updated.
  - Current state: In review; awaiting user manual smoke confirmation.
  - Checks/tests run: `make test` passed (Redocly lint + codegen drift; all Go packages including new dedupe/multi tests; Vitest 7 files/29 tests; `tsc --noEmit`; `next build`); live API smoke passed: multi fixture → 2 extractions/pins, real two-address manual caption → 2 live-geocoded extractions/pins, `DhOpK6Yskz7` → J's Steak Frites concise address, `DgaqWb_B-O8` → Quetzal regression.
  - Next action: User runs manual smoke (TESTING.md F8 multi fixture, R14 multi real caption, R15 optional live multi URL, R11/R12 regressions); report results, then confirm completion for `planning/completed.md` (user handles Git commit).
  - Open decisions: none; optional real multi-restaurant URL for live smoke R15.
