# Backlog

All known unfinished work belongs here: phases, tasks, slices, ideas, and follow-ups that are not active or completed. Phase headings group related items; standalone tasks and ideas are also allowed.

## Standalone tasks and ideas

- [ ] **Multi-restaurant extraction, aggregation, dedupe, and test bench UI** (feature; parked 2026-12-29 for the Df3 bug task; committed as `5e7e342`)
  - **Status:** In review — implementation and automated checks complete; user smoke on `https://www.instagram.com/p/Df3UfaED6Ny/` found follow-up bugs now handled by the active bug task; user confirmation pending.
  - **Done:** OpenAPI arrays (`extractions`/`pins`, `expectedExtractions`/`expectedPins`) and codegen; 5 fixtures migrated + `multi-caption-address`; `ExtractAll` + `internal/dedupe`; legacy store JSON migration; realflow multi-tier aggregation/dedupe/bounds; fixture pipeline/HTTP API arrays; web multi extraction cards/pins/map flattening/history counts; GLOSSARY/TESTING updates.
  - **Checks run earlier:** `make test` passed (contract lint/codegen drift, all Go tests, Vitest 7 files/29 tests, `tsc --noEmit`, `next build`); live API smoke passed for multi fixture, manual two-address caption, `DhOpK6Yskz7`, `DgaqWb_B-O8`; Df3 live smoke exposed bugs.
  - **Next action:** Confirm completion after active bug task (`Df3` capture/validation/classifier/clear) and manual smoke; then move to `planning/completed.md`.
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

- [ ] Check whether ReciMe-style native SwiftUI/Kotlin clients need any contract changes once real share payloads/uploads are known — after local test bench smoke.
