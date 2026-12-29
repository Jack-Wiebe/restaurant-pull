# In progress

Exactly one active Task belongs here. Definitions for Backlog, Phase, Task, Plan, Slice, Dependency, Checkpoint, and session todos live in the project `GLOSSARY.md`.

## Task: Multi-location branch extraction, caption-to-profile discovery, and direct profile URLs

- **Classification:** feature
- **Phase:** None (standalone task)
- **Status:** In review — implementation, automated checks, and live smoke complete; awaiting user manual smoke confirmation
- **Approved plan:**
  - **Goal:** Resolve one restaurant/profile into a pin for each location using evidence-backed branches, infer restaurant profiles from caption brand hashtags when no explicit handle exists, and accept Instagram profile URLs directly in Real Share.
  - **Locked decisions (user-approved):**
    - Evidence-backed branches only: profile bio/meta addresses, linked website pages, bounded same-site location/contact/branch/find-us pages, multiple JSON-LD/HTML address entries. No ambiguous Nominatim name-search fan-out.
    - One extraction + pin per distinct branch address with the shared validated restaurant name; no branchName contract field.
    - When a caption has no explicit `@handle`/profile URL, infer a conservative profile handle from a brand hashtag matching caption wording (for example `Lambos Deli` + `#lambosdeli` → `@lambosdeli`), excluding city/generic tags and validating fetched profile identity.
    - Accept direct Instagram profile URLs in Real Share (`https://www.instagram.com/lambosdeli/`): skip live caption fetch, use profile handle directly, then profile/website/name-city fallbacks. Optional manual caption is extra city-hint context only.
    - Live smoke example: `https://www.instagram.com/p/CvAonmztJ8-/` and direct `https://www.instagram.com/lambosdeli/` should resolve `Lambo’s Deli` at `176 Bellwoods Avenue, Toronto, Ontario M6J 2K6` and `1372 Queen Street East, Toronto, Ontario M4L 1E2`.
    - Pending tracker cleanup completed: parked multi-restaurant task moved from backlog to completed.
  - **Backend:** `instagram` profile URL parsing (`Kind: "profile"`, handle) + caption brand-hashtag hints; `caption` conservative brand hashtag matching/generic exclusion; `realflow` profile-URL flow/stages, inferred-profile identity validation, profile meta/bio multiple-address extraction, bounded same-site website location-page following, distinct-branch dedupe tests; `website` location-link selection/multi-JSON-LD/multi-address parsing.
  - **Web:** Real Share URL validation/copy/placeholder updated for post, reel, or profile URLs; tests updated for multi-card/multi-pin display (existing) and profile URL input.
  - **Contract:** No schema change; Keep SharePayload/ExtractionResult/MapPin shapes. OpenAPI wording unchanged unless needed.
  - **Docs/tests:** GLOSSARY (profile URL input, caption-to-profile discovery, multi-location branch), TESTING R18/R19 and updated URL copy, tracker. Go/web tests for URL parsing, hashtag inference/identity validation, direct profile flow, multi-address profile, website location pages, Df3/regression preservation. Live smoke post + direct profile + Df3 + `DhOpK6Yskz7` + `DgaqWb_B-O8`.
  - **Risks:** false-positive hashtag→profile inference (bounded + identity validation); website crawl/SSRF (same-site location-like paths, caps, existing safe client); Instagram HTML/meta changes; same-name branch dedupe; direct profile UI messaging; no DB migration.
- **Slices:**
  - [x] Slice 1 — Profile URL parsing + direct-profile Real Share flow + UI copy/tests
    - **Done when:** Instagram `ParseURL` accepts profile URLs/rejects reserved paths; realflow skips caption fetch for profile URLs and runs profile tier directly; web validation/placeholder/copy tests pass; post/reel behavior unchanged.
    - **Depends on:** nothing
    - **Status:** done
  - [x] Slice 2 — Conservative caption-to-profile hashtag inference + identity validation
    - **Done when:** captions without explicit handles infer valid brand hashtags only; city/generic tags excluded; fetched profile identity validated/rejected with stage note; CvAonmztJ8-style synthetic post resolves `@lambosdeli`; Df3 explicit handles behavior preserved.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 3 — Multi-location profile + website branch extraction
    - **Done when:** profile bio/meta multiple addresses yield one extraction/pin per distinct address with shared name; website tier follows bounded same-site location/contact links, parses multiple JSON-LD/HTML addresses, and dedupes repeated branches; tests pass.
    - **Depends on:** Slices 1–2
    - **Status:** done
  - [x] Slice 4 — Docs/tracker/final verification and live smoke
    - **Done when:** GLOSSARY/TESTING/tracker updated; `make test`, `go vet ./...`, live `CvAonmztJ8-` (2 Lambo pins), direct profile URL, Df3, and regression smokes pass; handoff with smoke checklist and commit message.
    - **Depends on:** Slice 3
    - **Status:** done
- **Latest checkpoint:**
  - Done: Implemented profile URL parsing + direct-profile flow with skipped caption stages; conservative brand-hashtag caption→profile inference with profile identity validation; profile bio/meta multi-address branch extraction; bounded same-site website location page following with multiple structured/text addresses; partial-address geocode validation, bare-address fallback, MetaDescription hint filtering; web Real Share copy/tests; GLOSSARY/TESTING/tracker updates. Pending multi-restaurant tracker cleanup completed.
  - Current state: In review; awaiting user manual smoke confirmation.
  - Checks/tests run: `make test` passed (Redocly lint + codegen drift; all Go packages; Vitest 7 files/34 tests; `tsc --noEmit`; `next build`); `go vet ./...` passed; live API smoke passed: `CvAonmztJ8-` → 2 `Lambo’s Deli` pins (`176 Bellwoods Avenue, Toronto, Ontario M6J 2K6`, `1372 Queen Street East, Toronto, Ontario M4L 1E2`) via inferred `@lambosdeli`; direct `https://www.instagram.com/lambosdeli/` → same 2 pins with `fetch_caption`/`extract_candidate` skipped; `Df3UfaED6Ny` → 5/5; `DhOpK6Yskz7` → `J's Steak Frites`; `DgaqWb_B-O8` → `Quetzal`.
  - Next action: User runs manual smoke checklist R18/R19 plus R16/R17/R11/R12 regressions; report results, then confirm completion for `planning/completed.md` (user handles Git commit).
  - Open decisions: none.
