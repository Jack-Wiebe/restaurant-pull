# Backlog

All known unfinished work belongs here: phases, tasks, slices, ideas, and follow-ups that are not active or completed. Phase headings group related items; standalone tasks and ideas are also allowed.

## Standalone tasks and ideas

- [ ] **Optimize Real Share resolution latency** (chore; parked 2026-12-31 for Windows Makefile feature)
  - **Status:** In review — implementation, automated checks, race tests, and live timing smoke complete; awaiting user manual smoke confirmation.
  - **Approved plan:** Behavior-preserving performance optimization of Real Share flow: parallelize independent network work (profile page+embed fetch, bounded multiple profile handle prefetch, bounded website/location page fetching, bounded Places unresolved-name plans), trim redundant OSM queries (alias-first Barbeque/Barbecue→BBQ, comma-component-first before combined string, dedupe variants; Dhdc OSM attempts ≤10 from 12), and add bounded in-memory TTL caches (web/profile/caption/Places 10 min, geocode 1 hour; failures not cached; defensive copies; `ClearCache` wired into `DELETE /v1/submissions` / Clear stored pins). Preserve all results, ordering, stage summaries, provenance, contract schemas, and Nominatim 1 req/sec limit.
  - **Slices (all done):** Query-plan trimming; TTL cache package + client caches + ClearCache integration; bounded parallel network fetching; docs/tracker/final verification and live timing smoke.
  - **Latest checkpoint:**
    - Done: Query plan trims `Dhdc32ntHwc` OSM attempts from 12 to 10; added bounded TTL cache (`internal/cache`) with caption/profile/website/geocode/Places caches and `ClearCache` wired into `DELETE /v1/submissions`; parallelized profile page+embed, profile handle prefetch (cap 4), website initial/location pages (cap 3), and Places unresolved plans (cap 3) with deterministic output ordering; updated GLOSSARY/TESTING/tracker.
    - Current state: In review; awaiting user manual smoke confirmation.
    - Checks/tests run: `make test` passed (contract lint/codegen drift; all Go packages incl cache and concurrency tests; Vitest 9 files/37 tests; `tsc --noEmit`; `next build`); `go vet ./...` passed; `go test -race` passed for cache/instagram/realflow/website/geocode/places/httpapi; live keyless smoke passed with timings: `Dhdc32ntHwc` first 9.54s, repeat 3.00s (cache), after `DELETE /v1/submissions` 10.03s (caches cleared), same 5 pins/addresses; `DgSkZO7svba`, `CvAonmztJ8-`, `/lambosdeli/`, Df3, `DhOpK6Yskz7`, `DgaqWb_B-O8` regressions unchanged.
    - Next action: User runs manual smoke R23 (repeat/cache/clear timing) plus R20/R21/R22 and prior regressions; report results, then confirm completion for `planning/completed.md` (user handles Git commit).
    - Open decisions: none.

- [ ] **Fix multi-name caption search and partial-address/author profile resolution** (bug; parked 2026-12-29 for optimization chore; follow-up work includes OSM aliases/GTA/Places optional fallback and Logs section)
  - **Status:** In review — implementation/checks/live keyless smoke complete; user moved to optimization before confirmation; changes uncommitted at optimization start.
  - **Done:** CityHints cleanup; fair name/city search with possessive/comma/BBQ aliases and Ontario/GTA fallback; result-name validation and unresolved reporting; post author metadata + conservative author profile inference; partial caption addresses; optional `internal/places` Google Places provider behind `GOOGLE_PLACES_API_KEY`/`-google-places-api-key`; copyable readable Logs section; GLOSSARY/TESTING/tracker updates.
  - **Checks run earlier:** `make test` passed (contract lint/codegen drift, all Go packages incl `internal/places`, Vitest 9 files/37 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; keyless live smoke `Dhdc32ntHwc` → 5 pins + unresolved `The Sandwich King (Places fallback not configured)`; `DgSkZO7svba`, `CvAonmztJ8-`, `/lambosdeli/`, Df3, `DhOpK6Yskz7`, `DgaqWb_B-O8` regressions passed. Places 6/6 covered by fake/httptest tests only (no API key configured).
  - **Next action:** Confirm completion after optimization chore and manual smoke; then move to `planning/completed.md`.
  - **Open decisions:** None; The Sandwich King resolution deferred to backlog follow-up because no API key/billing desired.

- [ ] **Multi-location branch extraction, caption-to-profile discovery, and direct profile URLs** (feature; parked 2026-12-29 for follow-up bug task; committed as `c0064bf`)
  - **Status:** In review — implementation/automated checks/live API smoke complete; user committed `c0064bf` and reported follow-up bugs (`Dhdc32ntHwc`, `DgSkZO7svba`) now handled by active bug task; user confirmation pending.
  - **Done:** Profile URL parsing/direct-profile flow, conservative brand-hashtag caption→profile inference + identity validation, profile bio/meta multi-address branch extraction, bounded same-site website location-page following + multi JSON-LD/HTML addresses, geocode address validation/bare fallback, web Real Share copy/tests, GLOSSARY/TESTING/tracker updates; pending multi-restaurant tracker cleanup completed.
  - **Checks run earlier:** `make test` passed (contract lint/codegen drift, all Go packages, Vitest 7 files/34 tests, `tsc --noEmit`, `next build`); `go vet ./...` passed; live API smoke passed for `CvAonmztJ8-` (2 `Lambo’s Deli` pins), `/lambosdeli/` direct profile (2 pins), Df3 (5 pins), `DhOpK6Yskz7`, `DgaqWb_B-O8`.
  - **Next action:** Confirm completion after active bug task and manual smoke; then move to `planning/completed.md`.
  - **Open decisions:** none.

- [ ] **Delivery spike — no-Mac, $0 iOS share extension** (feature/spike; parked 2026-12-27; local share-flow test bench completed, this is the next active candidate)
  - **Status:** Parked — Spike 1a scaffold written (2026-12-02); repo pushed and latest CI run passed; Supabase/Sideloadly setup and device smoke not yet done. Delivery route decision changed to Linux + iloader if/when resumed.
  - **Goal:** Prove build → sign → install → custom share sheet → token POST → persistence, from Linux with a free Apple ID, before investing in the resolver.
  - **Acceptance criteria:**
    - [ ] GitHub Actions macOS builds an unsigned IPA with a nested `.appex`; artifact downloads.
    - [ ] Signing tool (iloader on Linux planned; replaces Sideloadly) signs and installs with a free Apple ID; the app launches.
    - [ ] The extension appears in the Instagram and Safari share sheets.
    - [ ] Sharing opens a custom SwiftUI sheet (not the default compose view).
    - [ ] Send POSTs the URL + personal token to the stub endpoint; server log shows both.
    - [ ] Data persists across relaunch and reinstall (same bundle ID).
    - [ ] No App Groups or Keychain-sharing entitlements are required.
    - [ ] $0 recurring cost; build/sign work stays no-Mac.
  - **Sequence:** Spike 1a — pure SwiftUI app + native share extension (gate). Spike 1b — Expo app + config plugin (only if 1a passes).
  - **Out of scope:** Scraping, LLM, geocoding, maps, tags, real auth, real screens.
  - **Key decisions:** Public GitHub repo → GitHub Actions unsigned IPA → free Apple ID signing/re-sign every 7 days; extension posts directly to backend with baked disposable token and no App Groups/Keychain; stub endpoint Supabase Edge Function `ingest-stub` → `spike_posts`; bundle IDs `com.jackwiebe.restaurantpull` and `com.jackwiebe.restaurantpull.share`.
  - **Setup (user-run):**
    1. Repo push is done.
    2. Supabase: run `supabase/spike_posts.sql`, deploy `supabase/functions/ingest-stub`, set function secret `APP_TOKEN`.
    3. GitHub secrets: `SUPABASE_INGEST_URL` and `APP_TOKEN` (same disposable value; public artifact contains baked token — delete/rotate after spike).
    4. Linux (changed from Windows): install `usbmuxd` + `iloader`, enable Developer Mode on iPhone, sign in with free Apple ID, import the CI-built IPA.
    5. Run the `iOS delivery spike` workflow, download the IPA artifact, install preserving bundle IDs.
  - **Local validation:** `project.yml` and workflow parse as valid YAML; `Info.plist` valid XML; no secret-like strings committed; CI runs `swift test` + `xcodebuild`.
  - **CI history:** 2026-12-02 macOS runner provisioning issue (no runner); `swift test` failed due ambiguous `SharePayload` initializer (fixed by making `urlString` required); 2026-12-02 latest run `876fc10` successful (1m21s).
  - **Latest checkpoint (2026-12-27):**
    - Done: Spike 1a code scaffolded; repo pushed; CI green.
    - Current state: Parked for local web test bench. Not sideloaded.
    - Checks/tests run: prior CI green; no device smoke.
    - Next action: when resumed, configure Supabase/secrets, install iloader on Linux, sideload, run smoke checklist, then scope Spike 1b or pivot to Shortcut + PWA.
    - Open decisions: none for parked task; route updated from Windows/Sideloadly to Linux/iloader.

## Follow-ups

- [ ] **Resolve OSM-missing restaurant names (The Sandwich King / Dhdc32ntHwc)** (follow-up; queued 2026-12-29)
  - **Context:** `Dhdc32ntHwc` keyless now resolves 5 of 6 restaurants via OpenStreetMap aliases/GTA fallback (`Fuego’s`, `Plaza Latina`, `Crosstown Craft Barbeque`, `Brasas Churrasqueira`, `Il Postino Ristorante`). `The Sandwich King` is absent from OSM and remains unresolved with `Places fallback not configured`. Public web/Instagram lists it at `1967 Taunton Rd, Clarington, ON L0B 1J0` (`@thesandwichkingfoodtruck`).
  - **Current decision:** Do not configure API keys or billing for now. Optional Google Places provider code is already wired behind `GOOGLE_PLACES_API_KEY` / `-google-places-api-key` (disabled when unset) and tested with fake/`httptest` providers.
  - **Options when resumed:** enable the optional Places key; add a keyless manual-address fallback in the test bench that geocodes pasted addresses with Nominatim (OSM has the `1967 Taunton Road` address node); or add another provider with acceptable terms.
  - **Acceptance when picked up:** `Dhdc32ntHwc` can return all 6 pins including The Sandwich King at the verified address while retaining the explicit unresolved/keyless behavior without a provider.
- [ ] Check whether ReciMe-style native SwiftUI/Kotlin clients need any contract changes once real share payloads/uploads are known — after local test bench smoke.
