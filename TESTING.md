# Testing

This project requires testing for every feature, bug, and chore. Every approved plan includes a test approach; every handoff includes test results and a manual smoke-test checklist.

## Automated checks

- Code changes add or extend automated tests and are implemented in small red-green TDD slices.
- Docs/config-only changes use deterministic checks where available (validator, static checks, link checks). Do not contrive assertions for prose.
- If no executable or automated check is possible, the plan and handoff state why and name the concrete check or verification that replaces it.

Commands for this project:

```sh
# Regenerate Go + TypeScript API code from contracts/openapi.yaml
make contracts

# Lint the OpenAPI contract and verify generated code is in sync
make contract-lint
make contract-check

# Go API tests (fixtures, mock pipeline, real pipeline, caption helpers, Instagram profile fixtures, website fetcher, geocoder, store, HTTP handlers)
cd services/api && go test ./...

# Web test bench unit/component tests, typecheck, production build
cd web && pnpm test
cd web && pnpm typecheck
cd web && pnpm build

# All automated checks (contract + Go + web tests/typecheck/build)
make test
```

First-time setup for the web package:

```sh
pnpm install --dir web
```

## Test layers and seams

- **OpenAPI contract:** `contracts/openapi.yaml` is the source of truth (`Submission.extractions`/`Submission.pins` arrays, `Fixture.expectedExtractions`/`expectedPins` arrays, `Provenance`, `SubmissionMode`, `name_city_search` evidence type, `fetch_caption`/`fetch_profile`/`fetch_website`/`search_name_city` stages, `source`/`mode` fields, 502 error response). `scripts/contract-check.sh` regenerates Go and TypeScript outputs in a temp directory and diffs them against committed files, so generated code cannot silently drift.
- **Go fixtures/pipeline:** `internal/fixtures` tests fixture loading/validation (including `expectedExtraction.source: mock`) and media paths; `internal/pipeline` tests payload-type detection, validation errors, evidence-profile overrides, and deterministic mock stages/extraction/pin/provenance.
- **Cache:** `internal/cache` tests TTL expiry, max-entry eviction, clear, nil-receiver no-op, and concurrent access for the bounded in-memory resolver cache.
- **Instagram caption + profile fetch:** `internal/instagram` tests post/reel/profile URL normalization (profile URLs accepted, reserved paths rejected), escaped caption HTML parsing, post author handle extraction from caption embed HTML (`UsernameText`/JSON fallback), caption fetch paths/User-Agent/limits, caption/profile caches + `ClearCache`, concurrent profile page+embed fetch, `@handle`/profile URL extraction, anonymous profile page (`title`/meta/bio `_ap3a`/links) and profile embed (`full_name` + multiple captions) parsing using `httptest` and synthetic HTML, including ignoring body/SVG titles for blank profile display names. Automated tests never call live Instagram.
- **Caption helpers:** `internal/caption` tests cover US/Canada full addresses, full directional words (`West`, etc.), **multi-restaurant `ExtractAll`** (all address/name pairs), partial street candidates (`577 College St`), numbered/bulleted caption candidates (including Df3 list parsing), conservative brand-hashtag handle hints (`Lambos Deli` + `#lambosdeli`; generic/city hashtags excluded), city hints from hashtags only when present (composite tags like `#bestfoodtoronto` ignored; restaurant list words excluded), bio intersection extraction, trailing parenthetical cleanup, name-before-address extraction, emoji/multiline/punctuation, and explicit failure cases.
- **Name validation:** `internal/naming` tests reject generic/UI labels (`Posts`, `Down chevron icon`, `2,126 Followers`), handles/URLs/street addresses, and validate geocoder place-name extraction, humanized handles, and possessive/punctuation-normalized search names; name/city results are also validated against the requested restaurant name.
- **Dedupe:** `internal/dedupe` tests normalized street canonicalization (`St`/`Street`, punctuation/locality/postal) and duplicate rules for address match, name+city fallback, repeated branches, display-name variants, and distinct restaurants.
- **Website fetcher:** `internal/website` tests external-link filtering (social/Instagram/CDN), safe URL validation blocking localhost/private/file/169.254 targets, `httptest` fetch/User-Agent/size/non-200 behavior, page caching + `ClearCache`, HTML visible-text extraction, JSON-LD `Restaurant`/`PostalAddress` parsing including multiple structured places, and same-site location/contact link selection for bounded location-page following.
- **Geocoder:** `internal/geocode` tests Nominatim query encoding (including `addressdetails=1`), User-Agent, structured concise address formatting (`house_number road, locality, state postcode`) with display_name fallback, coordinate parsing, no-result/HTTP/JSON/range/size failures, query caching + `ClearCache`, and the rate limiter via `httptest` and an injected fake clock/sleeper. Automated tests never call live Nominatim.
- **Places fallback:** `internal/places` tests the optional Google Places Text Search client via `httptest` (POST `/v1/places:searchText`, API key/field-mask/User-Agent headers, request body, response parsing, query caching + `ClearCache`, missing-key `ErrNotConfigured`, HTTP/JSON errors) without live credentials.
- **Real pipeline + API:** `internal/realflow` tests caption-address success, manual-caption fetch skip, fetch/validation failures, **multiple caption restaurants**, **cross-tier aggregation + dedupe**, multiple profile handles, **bounded concurrent profile/website/Places fetching with deterministic ordering**, **query-plan trimming (BBQ alias-first, comma-component-first, Dhdc ≤10 OSM attempts)**, direct profile URL flow (caption fetch skipped, profile evidence runs directly), caption-to-profile brand hashtag/author inference + profile identity mismatch rejection, bio/meta multi-location profile extraction, bio/meta address priority over profile captions, followed same-site website location pages producing multiple branches, multiple website structured addresses, **fair name/city search per listed candidate with possessive/comma/Barbeque→BBQ alias variants, Ontario/GTA fallback, and result-name validation** (Dhdc synthetic: `Fuego’s`, `Plaza Latina`, `Crosstown Craft Barbeque`, `Brasas Churrasqueira`, `Il Postino Ristorante` resolved via OSM; mismatched `The Sandwich Table`/`The King Sandwich` rejected; `The Sandwich King` reported unresolved or resolved via fake Places provider), **post author metadata + partial caption-address clues** (DgSk synthetic: `Notte Ristorante` at `9 Church Street`), multiple name/city searches, partial geocode failure and address-match validation, tier 1/2/3 behavior, all-fail stored state, bounded geocoding/pages, provenance/mode, **Df3 synthetic regression** (5 validated restaurants, no `Posts`/unrelated event addresses, classifier count/labels), **CvAonmztJ8 synthetic multi-location regression** (2 `Lambo’s Deli` branches with shared name, creator author ignored), and bio intersection fallback (pin and extraction-without-pin paths); `internal/httpapi` tests fixture regression, multi-fixture arrays, real success/tier/direct-profile handlers, 502 fetch failure with no store, failed states, persistence, media endpoints, and `DELETE /v1/submissions` clear behavior including resolver-cache clearing.
- **Go store:** `internal/store` tests JSON persistence, newest-first ordering, corrupt files, duplicate ids, copy semantics, concurrent writes, **legacy singular `extraction`/`pin` migration to array fields**, and `Clear()` persistence.
- **Web API client:** `src/lib/api/client.test.ts` stubs `fetch` and verifies generated client paths/bodies, `DELETE /v1/submissions`, and `ApiError` mapping from the contract's error envelope.
- **Web UI:** Vitest + jsdom + React Testing Library cover fixture simulator, Real Share form, mode switch, real submit without simulation, caption-fetch error/manual-caption retry, provenance badges, payload/caption display, **multi-fixture extraction cards + multiple map pins**, history switching/counts, stage timeline/classifier summary, **Clear stored pins** confirmation/cancel/success/error behavior, **copyable readable Logs section** (formatting, collapsible output, clipboard success/failure), and pin flattening with unique IDs. `MapView` tests mock `react-leaflet`/`leaflet`.
- **Manual smoke:** real Leaflet/OSM rendering, live Instagram caption fetch (manual fallback), and live Nominatim geocoding are verified by the checklist below.

## Local dev run

```sh
# Both servers (Go API on 127.0.0.1:8080, Next.js on 127.0.0.1:3000)
make dev

# Or separately
cd services/api && go run ./cmd/server
cd web && pnpm dev
```

Optional server config (flags or env):

- `-instagram-user-agent` / `INSTAGRAM_USER_AGENT` — User-Agent for public Instagram embed fetches (default `restaurant-pull-local-test-bench/0.1`).
- `-nominatim-url` / `NOMINATIM_URL` — Nominatim base URL (default `https://nominatim.openstreetmap.org`).
- `-nominatim-user-agent` / `NOMINATIM_USER_AGENT` — identifying User-Agent for Nominatim requests.
- `-web-user-agent` / `WEB_USER_AGENT` — User-Agent for external website fetches and profile requests (default `restaurant-pull-local-test-bench/0.1`).
- `-google-places-api-key` / `GOOGLE_PLACES_API_KEY` — optional Google Places API key for unresolved name/city candidates after OpenStreetMap/OSM lookup fails. Leave unset to keep keyless mode; the key is never logged or persisted. With no key, unresolved names are reported explicitly in the `search_name_city` stage summary.

The Go API defaults to `-fixtures ../../fixtures -data data/submissions.json` when run from `services/api`. `make clean-local-data` removes the local persistence file so the test bench starts empty; the test bench's **Clear stored pins** button calls `DELETE /v1/submissions` to clear all stored mock and real submissions and the in-memory resolver caches while keeping fixtures. Resolver caches are process-local, bounded, TTL-based, and explicitly cleared on restart or Clear stored pins; they are not persisted to disk. The API binds to `127.0.0.1` only and has no auth; this is a local mock/experimental test bench, not a production service. Real Share mode accepts public Instagram post/reel URLs (caption fetch) and public profile URLs (direct profile evidence), and requires outbound network access to Instagram public embed/profile pages, external restaurant websites when tier 2 is used (including bounded same-site location pages), and OpenStreetMap/Nominatim. Anonymous profile access only; no session cookie/login is supported.

## Windows support

On Windows (`OS=Windows_NT`), the Makefile selects PowerShell equivalents so every target works from `cmd.exe` or PowerShell with GNU Make 3.81 and Windows PowerShell 5.1+. Prerequisites: GNU Make 3.81 (`make` on `PATH`), PowerShell (`powershell.exe`), Go, Node.js with `pnpm`, and Git (used for readable unified diffs in `contract-check.ps1`).

- `scripts/contract-check.ps1` regenerates Go and TypeScript outputs into a temp directory and compares them with the committed files, printing the same success message as `scripts/contract-check.sh` and a readable diff on mismatch.
- `scripts/dev.ps1` mirrors `scripts/dev.sh`: resolves `API_ADDR`/`WEB_HOST`/`WEB_PORT` defaults and overrides, builds the API to a temp directory, starts the API and `pnpm exec next dev` with `GO_API_URL`, prints both URLs, stops both process trees with `taskkill /T /F`, removes the temp directory, and propagates nonzero exit codes.
- `clean-local-data` uses PowerShell `Remove-Item` when the file exists and succeeds when absent.
- `make -n` on Windows lists the PowerShell recipes; `make OS= -n test` lists the Unix `.sh`/`rm -f` recipes so the Unix branch can be checked without a POSIX shell.
- PowerShell script tests: `powershell -NoProfile -ExecutionPolicy Bypass -File scripts/tests/ps-scripts.tests.ps1` (also runs as `ps-test` from `make test` on Windows only).

### Windows manual smoke checklist

| # | Action or command | Expected result | Result |
|---|---|---|---|
| W1 | On Windows from `cmd.exe`, run `make test` | Contract check, Go tests, PowerShell script tests, web tests/typecheck/build all pass and exit code is 0. | [ ] |
| W2 | On Windows, run `make contract-check` | Prints `Generated Go and TypeScript API files match contracts/openapi.yaml.` and leaves tracked files unchanged. | [ ] |
| W3 | On Windows, run `make -n test` and `make OS= -n test` | First lists PowerShell script commands; second lists the Unix `.sh`/`rm -f` commands. | [ ] |
| W4 | On Windows, run `make dev`, then open `http://127.0.0.1:3000` and call `http://127.0.0.1:8080` | Both respond; Ctrl+C stops both processes and removes the temp directory. | [ ] |
| W5 | On Windows, with `API_ADDR=127.0.0.1:8099` and `WEB_PORT=3100` set, run `make dev` | Servers bind to the overridden addresses and print matching URLs. | [ ] |
| W6 | On Windows, run `make clean-local-data` with and without `services/api/data/submissions.json` | File is removed when present and exit code is 0 when absent. | [ ] |
| W7 | On Unix, run `make -n test && make -n dev` | Commands still invoke `./scripts/contract-check.sh`, `./scripts/dev.sh`, and `rm -f`. | [ ] |

## Manual smoke-test checklist

Run after starting `make dev` and opening `http://127.0.0.1:3000`.

### Fixture mode regression (default mode)

| # | Action or command | Expected result | Result |
|---|---|---|---|
| F1 | Open `http://127.0.0.1:3000` | Page shows "Restaurant Pull", mode switch (Fixture simulator / Real Share), simulator form, empty latest-submission state, empty map, "No submissions yet." | [ ] |
| F2 | Inspect the Fixture scenario selector | 6 fixtures: Address in caption, Address on linked restaurant profile, Address only on restaurant website, Restaurant only visible in image, Restaurant only named in audio, Two restaurants in one caption. | [ ] |
| F3 | Select each fixture in turn | URL/caption fields update; evidence checkboxes match; image/audio fixture media previews load through `/api/v1/fixtures/...`. | [ ] |
| F4 | Submit each fixture with defaults | Submission shows "Mock output" badge, 6 mock stages (each stage source badge `mock`), "Mock extraction"/"Mock pin", and a marker on the Leaflet/OSM map with name/address popup; map count increases. | [ ] |
| F5 | Edit a caption/URL and submit | Stored payload shows edited URL/caption and computed payload types; extraction remains fixture-defined and labeled mock. | [ ] |
| F6 | Clear URL/caption on a no-media fixture and submit | Inline alert "Add a URL or caption to share."; no new submission. | [ ] |
| F7 | Uncheck all evidence types and submit | Inline alert "Select at least one evidence type."; no new submission. | [ ] |
| F8 | Select **Two restaurants in one caption** (`multi-caption-address`) and submit | **Mock extractions** shows 2 cards (Joe's Pizza, Via Carota) and **Mock pins** shows 2 pins; map displays 2 markers/popups; history shows `Joe's Pizza +1` / `2 restaurants`. | [ ] |

### Real Share mode

| # | Action or command | Expected result | Result |
|---|---|---|---|
| R1 | Click "Real Share" mode button | Form shows "Instagram URL" and "Caption (optional manual fallback)" with hint; fixture selector is gone. | [ ] |
| R2 | Click "Send real share" with empty URL | Inline alert "Paste an Instagram post, reel, or profile URL."; no API call/submission. | [ ] |
| R3 | Submit a public Instagram post/reel URL whose caption contains a supported US/Canada address (leave caption blank) | Caption is fetched and appears under "Captured payload"; submission shows "Real output" badge, 10 real stages (`fetch_caption` succeeded; `fetch_profile`/`fetch_website`/`search_name_city` skipped), "Real extraction", geocoded "Real pin", and map marker/popup. | [ ] |
| R4 | Submit a public post URL with manual caption `Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014` (leave URL valid) | `fetch_caption` stage is skipped/real with "manual" summary; no live caption fetch; extraction/geocode/pin succeed with real provenance. | [ ] |
| R5 | Force fetch failure: submit a valid-format but nonexistent/private post URL like `https://www.instagram.com/p/DoesNotExist123/` with blank caption | Alert explains caption fetch failed and tells you to paste the caption manually; no submission created for the failed fetch. Then paste a caption and send again → succeeds with manual caption and no further fetch error. | [ ] |
| R6 | Submit a non-Instagram URL (e.g. `https://example.com/p/ABC/`) | Alert reports unsupported Instagram URL; no submission created. | [ ] |
| R7 | Submit a public post whose caption has no address and no resolvable handle/website (or use a manual caption without address) | Submission is created with `status: failed`, "Real output" badge, explicit tier stage summaries (`fetch_profile`/`fetch_website`/`search_name_city`), no fabricated extraction/pin; map unchanged. | [ ] |
| R8 | Restart `make dev`, reload | Previously created real submissions/pins persist from `services/api/data/submissions.json` and appear in history/map. | [ ] |
| R9 | `make test` | Contract lint/codegen drift, Go tests, web tests/typecheck/build all pass. | [ ] |
| R10 | `curl -s -X POST http://127.0.0.1:8080/v1/submissions -H 'content-type: application/json' -d '{"payload":{}}'` | HTTP 400 JSON `{"error":{"code":"invalid_payload","message":"Real Share requires an Instagram post, reel, or profile URL"}}`. | [ ] |
| R11 | Regression smoke: submit `https://www.instagram.com/p/DgaqWb_B-O8/` (caption contains `📍Quetzal (419 College St, Toronto, ON M5T 1T1)`) | Caption fetched; **Real extraction** shows restaurant `Quetzal` (no trailing `(`) and address `419 College St, Toronto, ON M5T 1T1`. | [ ] |
| R12 | Handle-only regression: submit `https://www.instagram.com/p/DhOpK6Yskz7/` with blank caption | Caption fetched; caption-address extraction fails then tier 1 `fetch_profile` succeeds using anonymous profile page/embed (`@jssteakfrites`, `577 College St.` + Toronto city hint); **Real extraction** shows restaurant `J's Steak Frites` and concise address `577 College Street, Toronto, Ontario M6G 1B2`; **Real pin** popup shows concise address; `fetch_profile` succeeded (other handles/tiers may show failed/skipped summaries without duplicates); map marker/popup. | [ ] |
| R13 | Optional tier 2 live check: submit a public post with a caption or profile bio linking a restaurant website (if you have one) | If tier 1 has no address, `fetch_website` fetches the external site, extracts address, and resolves with `website` evidence; otherwise tier 3 name/city search or explicit failure stage summaries appear. Automated tests cover tier 2 with local fixtures. | [ ] |
| R14 | Multi-restaurant real caption: submit any valid public Instagram URL with manual caption `Lunch at Joe's Pizza, 7 Carmine St, New York, NY 10014, then Via Carota, 51 Grove St, New York, NY 10014` | **Real extractions** shows 2 cards (Joe's Pizza, Via Carota) and **Real pins** shows 2 pins; map displays 2 markers/popups; history shows both/count. | [ ] |
| R15 | Optional live multi URL: submit a public post whose caption/profile/website names multiple restaurants | All distinct restaurants are aggregated across tiers with no duplicate cards/pins; stage summaries show tier counts; if no multi URL is available, synthetic tests and R14 cover the flow. | [ ] |
| R16 | Df3 multi-restaurant regression: submit `https://www.instagram.com/p/Df3UfaED6Ny/` with blank caption | `classify_evidence` summary shows `Initial classifier found 5 restaurant candidate(s): Di Rienzo’s Grocery, @shawarma.almouna, @loufastfood, @nagisushiorleans, @mooshuicecream` and excludes `@insta.noodls`; **Real extractions/pins** show 5 distinct restaurants: `Shawarma AL Mouna` (`1266 Wellington Street West, Ottawa, Ontario K1Y 3A5`), `Lou Fast Food` (intersection pin `Kent & Slater, Ottawa`), `Moo Shu Ice Cream & Kitchen` (`1130 Wellington Street West, Ottawa, Ontario K1Y 2Y2`), `Di Rienzo’s Grocery` (`111 Beech Street, Ottawa, Ontario K1S 4P1`), `Nagi Sushi 🍣` (`2208 St. Joseph Boulevard, Ottawa, Ontario K1C 1C3`). No `Posts`, no `Clement Leung`, no `79 Sparks Street`/`255 Centrum Blvd` results; map shows 5 pins. | [ ] |
| R17 | Clear stored pins: with both mock and real submissions stored, click **Clear stored pins**, first cancel and then confirm; reload after confirming | Cancel keeps history/pins/latest result unchanged; confirm calls `DELETE /v1/submissions`, clears the submission list, map pins, latest result detail (shows empty submission state), and disables the button when empty; fixtures remain available; after reload history/map stay empty. | [ ] |
| R18 | Multi-location profile via inferred brand hashtag: submit `https://www.instagram.com/p/CvAonmztJ8-/` with blank caption | `classify_evidence` shows 1 initial restaurant candidate `@lambosdeli` (creator/intro not fetched; generic `#torontofood`/`#torontoeats` tags ignored); `fetch_profile` resolves 2 branch candidates; `fetch_website` and `search_name_city` skipped; **Real extractions/pins** shows 2 `Lambo’s Deli` cards/pins with `176 Bellwoods Avenue, Toronto, Ontario M6J 2K6` and `1372 Queen Street East, Toronto, Ontario M4L 1E2`; map shows 2 pins. | [ ] |
| R19 | Direct profile URL: submit `https://www.instagram.com/lambosdeli/` with blank caption | `fetch_caption` is skipped/real with profile-input summary; `extract_candidate` skipped; `classify_evidence` shows `@lambosdeli` with `linked_profile` evidence; **Real extractions/pins** shows the same 2 `Lambo’s Deli` branch cards/pins and map markers; payload types show only `url`; no caption fetch request occurs. | [ ] |
| R20 | Multi-name caption search: submit `https://www.instagram.com/p/Dhdc32ntHwc/` with blank caption | Keyless: `search_name_city` resolves **5** extractions/pins — `Fuego’s` (`Danforth Avenue, Toronto, Ontario M4J 1L9`), `Plaza Latina` (`Milvan Drive, Toronto, Ontario M9M 2A8`), `Crosstown Craft Barbeque` (`51 Comstock Road, Toronto, Ontario M1L 2G6`), `Brasas Churrasqueira` (`Glen Erin Drive, Mississauga, Ontario L5L 3T6`), `Il Postino Ristorante` (`Main Street Unionville, Markham, Ontario L3R 2G8`) — and reports unresolved `The Sandwich King (Places fallback not configured)`. With `GOOGLE_PLACES_API_KEY` configured, a 6th pin `The Sandwich King` (`1967 Taunton Rd, Clarington, ON L0B 1J0, Canada`) resolves and no unresolved names remain. No `The Sandwich Table` or `The King Sandwich` pin. | [ ] |
| R21 | Partial caption address + author profile: submit `https://www.instagram.com/p/DgSkZO7svba/` with blank caption | `classify_evidence` finds 1 candidate `@notte.ristorante` with `caption, linked_profile` evidence; `extract_candidate` reports `Caption partial address clue(s): 1`; `fetch_profile` succeeds; **Real extraction/pin** is `Notte Ristorante` at `9 Church Street, Toronto, Ontario M5E 1M2`; no `Amano Trattoria` name. | [ ] |
| R22 | Copyable logs: submit any share, open the latest submission, expand **Logs → Show readable logs**, click **Copy logs** | Logs section shows readable text with URL/caption, extraction cards (name/address/evidence/source), pins with coordinates, and numbered pipeline stages (name/source/status/summary); clicking **Copy logs** copies that text and changes the button to **Copied**; clipboard failure shows an inline error without losing the logs. | [ ] |
| R23 | Performance/cache smoke: submit `https://www.instagram.com/p/Dhdc32ntHwc/` twice, then click **Clear stored pins** and submit again | Both keyless submissions return the same 5 verified pins with ≤10 OSM query attempts on the first run; the second run is faster and reuses caches (same results); **Clear stored pins** clears submissions and process-local resolver caches so the next submission performs fresh lookups. | [ ] |
