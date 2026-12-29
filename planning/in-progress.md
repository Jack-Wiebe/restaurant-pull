# In progress

Exactly one active Task belongs here. Definitions for Backlog, Phase, Task, Plan, Slice, Dependency, Checkpoint, and session todos live in the project `GLOSSARY.md`.

## Task: Fix multi-name caption search and partial-address/author profile resolution

- **Classification:** bug
- **Phase:** None (standalone task)
- **Status:** In review — implementation, automated checks, and live API smoke complete; awaiting user manual smoke confirmation
- **Approved plan:**
  - **Reported failures:**
    - `https://www.instagram.com/p/Dhdc32ntHwc/`: numbered list of 6 Toronto restaurants with no addresses/handles; name/city search wasted budget on noisy hints and repeated first candidate, failed to resolve available OSM matches, and accepted mismatched names.
    - `https://www.instagram.com/p/DgSkZO7svba/`: partial caption address `📍 9 Church Street, Toronto`, no explicit handle; author `@notte.ristorante` and hashtag `#NotteRistorante` identify profile; current pipeline ignores partial addresses and discards author metadata.
  - **Locked decisions (user-approved):**
    - Fix name/city search fairness + city hints + possessive/comma variants + result-name validation; resolve `Fuego’s` and `Plaza Latina` via OSM, reject mismatched `The Sandwich Table`, clearly report remaining unresolved names. No new external Places/web provider.
    - Capture public post author handle from caption embed, allow it as inferred profile only when matching caption brand hashtag, validate profile identity, and support partial caption addresses with city hints so `Notte Ristorante` resolves at `9 Church Street, Toronto, Ontario M5E 1M2`.
    - No OpenAPI schema changes or database migrations.
  - **Backend:** `caption.CityHints` clean hashtag-only behavior + skip hashtags containing city hints; `realflow` fair round-robin name/city query variants (`Fuego's` apostrophe preserve, normalized form, comma aliases) and result-name validation; post metadata `PostContent{Caption, AuthorHandle}` from Instagram embed; author/brand-hashtag profile inference + stronger identity check; partial caption address clues carried to profile tier / caption tier when named; summary unresolved names.
  - **Tests:** caption CityHints regression; realflow Dhdc synthetic (2 resolved, mismatch rejected, unresolved reported); author metadata parsing; DgSk synthetic (author + hashtag + partial address resolves Notte, creator author excluded); CvAonmzt/Df3 regressions; HTTP fakes update; live smokes.
  - **Docs:** GLOSSARY (partial caption-address clue, author-handle profile inference, name/city validation), TESTING R20/R21, tracker.
  - **Risks:** author inference false positives (conservative hashtag match + profile identity); partial address ambiguity (require valid profile/name + city hint + address match validation); name/city validation may reject differing OSM labels (preferred to wrong pins); changing internal fetcher interface requires test fake updates only.
- **Slices:**
  - [x] Slice 1 — CityHints cleanup, fair name/city search, alias/possessive variants, name validation, unresolved reporting + Dhdc regression
    - **Done when:** CityHints(Dhdc) is `[toronto]`; every listed name gets a primary attempt; `Fuego’s` and `Plaza Latina` resolve; `The Sandwich Table` rejected; Dhdc live/synthetic regression reports unresolved names.
    - **Depends on:** nothing
    - **Status:** done
  - [x] Slice 2 — Author metadata capture, conservative author profile inference, partial caption addresses, DgSk regression
    - **Done when:** embed fetcher returns caption+author; author accepted only with matching brand hashtag and profile identity; partial caption addresses resolve with validated profile name; DgSk synthetic/live resolves `Notte Ristorante` at `9 Church Street, Toronto, Ontario M5E 1M2`; creator authors not accepted.
    - **Depends on:** Slice 1
    - **Status:** done
  - [x] Slice 3 — Docs/tracker/final verification and live smoke
    - **Done when:** GLOSSARY/TESTING/tracker updated; `make test`, `go vet ./...`, live Dhdc/DgSk plus multi-location/profile/Df3/regression smokes pass; handoff with smoke checklist and commit message.
    - **Depends on:** Slice 2
    - **Status:** done
- **Latest checkpoint:**
  - Done: Implemented CityHints hashtag-only/composite filtering; fair round-robin name/city search with apostrophe/normalized/comma alias variants, result-name validation, and unresolved-name stage summaries; post author metadata from Instagram embeds; conservative author-handle profile inference when caption hashtag matches; stronger inferred-profile identity validation; partial caption-address clues carried to profile resolution; GLOSSARY/TESTING/tracker updates.
  - Current state: In review; awaiting user manual smoke confirmation.
  - Checks/tests run: `make test` passed (Redocly lint + codegen drift; all Go packages; Vitest 7 files/34 tests; `tsc --noEmit`; `next build`); `go vet ./...` passed; live API smoke passed: `Dhdc32ntHwc` → 2 pins (`Fuego’s` Danforth Ave, `Plaza Latina` Milvan Dr) with unresolved `Crosstown Craft Barbeque, Brasas Churrasqueira, Il Postino Ristorante, The Sandwich King`; `DgSkZO7svba` → `Notte Ristorante` at `9 Church Street, Toronto, Ontario M5E 1M2`; regressions `CvAonmztJ8-` (2 Lambo pins), `/lambosdeli/` (2), Df3 (5), `DhOpK6Yskz7`, `DgaqWb_B-O8` all passed.
  - Next action: User runs manual smoke R20/R21 plus R18/R19/R16/R17/R11/R12 regressions; report results, then confirm completion for `planning/completed.md` (user handles Git commit).
  - Open decisions: none.
