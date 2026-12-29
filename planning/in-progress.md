# In progress

Exactly one active Task belongs here. Definitions for Backlog, Phase, Task, Plan, Slice, Dependency, Checkpoint, and session todos live in the project `GLOSSARY.md`.

## Task: Optimize Real Share resolution latency

- **Classification:** chore
- **Phase:** None (standalone task)
- **Status:** In review — implementation, automated checks, race tests, and live timing smoke complete; awaiting user manual smoke confirmation
- **Approved plan:**
  - **Goal:** Behavior-preserving performance optimization of Real Share flow: parallelize independent network work, trim redundant OSM queries, and add bounded in-memory TTL caches cleared by Clear stored pins.
  - **Locked decisions:**
    - Preserve all current results, ordering, stage summaries, provenance, contract schemas, and Nominatim 1 req/sec rate limit.
    - Parallelize profile page+embed fetch, bounded multiple profile handle prefetch, bounded website/location page fetching, bounded Places unresolved-name plans.
    - Trim query plan: alias-first for Barbeque/Barbecue→BBQ; comma-component-first before combined string; dedupe variants. Target Dhdc OSM attempts ≤10 from 12.
    - Add bounded in-memory TTL caches for caption fetch, profile, website page, geocode query, and Places query; sizes bounded; failures not cached; defensive copies where values contain slices; ClearCache methods wired into `DELETE /v1/submissions` / Clear stored pins. TTL defaults: web/profile/caption/Places 10 min, geocode 1 hour.
  - **Likely files/seams:** new `internal/cache` TTL cache; `instagram` EmbedFetcher/ProfileClient parallel fetch+cache; `website` Client parallel fetch+cache; `geocode` Nominatim cache; `places` cache; `realflow` query plan trimming + concurrent profile/website/Places orchestration; `httpapi` cache clearing; tests/docs/tracker.
  - **Risks:** concurrency races/fake test guards; cache staleness/aliasing; call order nondeterminism; Nominatim rate limit remains dominant for unique uncached lookups; expect first-run OSM savings moderate, repeats near-instant.
- **Slices:**
  - [x] Slice 1 — Query-plan trimming for alias-first/comma-first and reduced Dhdc OSM attempts
    - **Done when:** Dhdc synthetic test uses ≤10 OSM attempts while still resolving same 5 restaurants/addresses; alias-first/comma-first assertions pass; regressions unaffected.
    - **Depends on:** nothing
    - **Status:** done
  - [x] Slice 2 — TTL cache package + client caches + ClearCache integration
    - **Done when:** cache package TTL/size/clear/concurrency tests pass; caption/profile/website/geocode/Places caches hit on repeats, skip caching failures, return clones; Clear stored pins clears caches; tests pass.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 3 — Bounded parallel network fetching
    - **Done when:** page+embed fetch overlaps; multiple profile handles overlap capped and preserve order; website initial/location pages overlap capped and preserve order; Places unresolved plans overlap capped and preserve order; delayed/barrier fake tests prove concurrency and order; all regressions pass.
    - **Depends on:** Slice 2
    - **Status:** done
  - [x] Slice 4 — Docs/tracker/final verification and live timing smoke
    - **Done when:** GLOSSARY/TESTING/tracker updated; `make test`, `go vet ./...`, live `Dhdc32ntHwc`/DgSk/multi-location/Df3/regressions pass; repeated submission cache hit verified; handoff with smoke checklist and commit message.
    - **Depends on:** Slice 3
    - **Status:** done
- **Latest checkpoint:**
  - Done: Query plan trims `Dhdc32ntHwc` OSM attempts from 12 to 10 (alias-first BBQ, comma-component-first, deduped variants); added bounded TTL cache (`internal/cache`) with caption/profile/website/geocode/Places caches and `ClearCache` wired into `DELETE /v1/submissions`; parallelized profile page+embed, profile handle prefetch (cap 4), website initial/location pages (cap 3), and Places unresolved plans (cap 3) with deterministic output ordering; updated GLOSSARY/TESTING/tracker.
  - Current state: In review; awaiting user manual smoke confirmation.
  - Checks/tests run: `make test` passed (contract lint/codegen drift; all Go packages incl cache and concurrency tests; Vitest 9 files/37 tests; `tsc --noEmit`; `next build`); `go vet ./...` passed; `go test -race` passed for cache/instagram/realflow/website/geocode/places/httpapi; live keyless smoke passed with timings: `Dhdc32ntHwc` first 9.54s, repeat 3.00s (cache), after `DELETE /v1/submissions` 10.03s (caches cleared), same 5 pins/addresses; `DgSkZO7svba`, `CvAonmztJ8-`, `/lambosdeli/`, Df3, `DhOpK6Yskz7`, `DgaqWb_B-O8` regressions unchanged.
  - Next action: User runs manual smoke R23 (repeat/cache/clear timing) plus R20/R21/R22 and prior regressions; report results, then confirm completion for `planning/completed.md` (user handles Git commit).
  - Open decisions: none.
