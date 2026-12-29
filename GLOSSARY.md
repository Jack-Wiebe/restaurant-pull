# Glossary

This glossary defines the shared workflow vocabulary used by agents and project work, plus project-specific domain terms. Read it before classifying or tracking work.

When installing this pack into a project that already has a `GLOSSARY.md`, do not overwrite it: merge the Workflow terms section into the existing glossary. Install it as-is only when the project has no glossary.

## Workflow terms

- **Backlog** — All known unfinished work, recorded in `planning/backlog.md`: phases, tasks, slices, ideas, and follow-ups that are not currently active or completed. Phase headings may group related items; standalone tasks and ideas are allowed. Queued work stays here until it becomes the active task.
- **Phase** — A named collection of related tasks (and related items such as slices or ideas) working toward a milestone. A phase is a grouping, not an active unit: it appears as a heading in the backlog and completed tracker, and an active task records `Phase:` when it belongs to one. At most one Task is active at a time.
- **Task** — One unit of intended work with a single approved Plan and acceptance criteria. Exactly one active Task belongs in `planning/in-progress.md`; queued tasks belong in the backlog; user-confirmed finished tasks are recorded in `planning/completed.md`.
- **Plan** — The approved ordered Slices, acceptance criteria, test approach, likely files/seams, and risks recorded in the active Task entry before implementation begins. Approval of a plan is required before editing.
- **Slice** — The smallest independently verifiable piece of a Task. Slices are listed inline under their Task with a done-when check, status, and any dependency line; they are never separate ticket files.
- **Dependency** — A slice, task, or decision that must be finished before another slice can proceed. Record it explicitly on the dependent slice as `Depends on: <slice or decision>`; if blocked, record what unblocks it.
- **Checkpoint** — A short resume record written at the end of a work session or before parking a task: what is done, current state, checks/tests run, next action, and open decisions. A new session resumes by reading the active Task entry and its latest Checkpoint.
- **Park** — Moving the active Task back to the backlog when the user asks to switch tasks, preserving its latest Checkpoint. Resume by moving it back into the active entry.
- **Session todos** — The harness's temporary task list (for example, opencode's todo list or Claude Code's task list). When the harness provides one, mirror the active Task's remaining Slices there. Session todos are disposable working state; the Markdown tracker is authoritative and is updated at Checkpoints and completion.

## Project domain terms

- **Share sheet** — the OS surface where a user chooses a destination for shared content from a source app.
- **Share source (sender)** — the app or page where sharing starts and the payload it exposes.
- **Share receiver / share target** — our surface accepting a share payload: native share extension, Shortcut, or local share simulator.
- **Share payload** — raw content exposed by a share source, classified by **payload type** (`url`, `text`, `image`, `audio`).
- **Payload type** — the form of content in a share payload (`url`, `text`, `image`, `audio`), separate from where resolving evidence lives.
- **Share simulator / test bench** — local web UI and fixtures standing in for the iOS share sheet and source apps.
- **Capture** — turning a share payload into a persisted submission.
- **Ingest** — the server endpoint/process that validates and accepts a submission.
- **Submission** — our stored record for one share; avoids using bare “post”, which is overloaded with social posts and HTTP POST.
- **Source post** — the original social post being shared (for example, an Instagram post or reel).
- **Evidence type** — where useful information for resolution lives: `caption`, `linked_profile`, `website`, `image`, `audio`, `name_city_search`. Multiple evidence types may apply to one submission.
- **Evidence profile** — the set of evidence types present in a submission; supports multiple labels and fallback paths.
- **Evidence item** — a concrete artifact or field from a submission, such as caption text, a linked URL, a fixture image, or a fixture transcript.
- **Extraction** — deriving structured fields or candidates from evidence items.
- **Restaurant candidate** — an extracted restaurant name/place hypothesis not yet verified.
- **Resolution** — confirming a restaurant candidate and finding its address/location.
- **Geocoding** — converting a resolved address or place into coordinates. Real Share mode uses OpenStreetMap/Nominatim; fixture mode keeps mock coordinates.
- **Pin** — the map marker for a resolved restaurant using its coordinates.
- **Fixture** — a bundled deterministic sample share case: payload template, media, evidence items/profile, and expected mock resolution. Replaces ambiguous “content type” terminology.
- **Resolution path** — the ordered evidence/extraction steps attempted for a submission.
- **Mock extraction** — fixture-declared pipeline outputs used to validate flow and data shape; never real parsing.
- **Real Share mode** — simulator path that accepts a real Instagram post/reel URL for live caption retrieval or a direct Instagram profile URL, for real extraction, linked-profile/website fallbacks, and real geocoding, as opposed to fixture mode.
- **Profile URL input** — a Real Share submission whose URL is an Instagram profile (`/<handle>/`); it skips live caption fetch/extraction, uses the profile handle as the initial candidate, and runs profile/website/name-city resolution directly. Optional pasted text is city-hint context only.
- **Caption-to-profile discovery** — when a caption has no explicit `@handle` or profile URL, conservatively inferring candidate profile handle(s) from brand hashtags whose normalized text matches contiguous caption wording (for example “Lambos Deli” + `#lambosdeli` → `@lambosdeli`) or from the public post author handle when a caption hashtag matches it (for example `#NotteRistorante` + author `notte.ristorante`), while excluding city/generic tags and validating fetched profile identity against the caption before accepting results.
- **Partial caption-address clue** — a street-level address without state/province/postal code (for example `9 Church Street, Toronto`) extracted from a caption as a resolution clue. It is geocoded with city hints and paired with a validated caption-listed or linked-profile restaurant name (or deferred to the profile tier until the name is known).
- **Multi-location branch** — a distinct branch address for a restaurant profile/website; the pipeline emits one extraction and pin per distinct address while sharing the validated restaurant name. Sources include profile bio/meta addresses, linked websites, bounded same-site location/contact/branch/find-us pages, and multiple JSON-LD/HTML address entries; duplicate addresses are merged.
- **Caption fetch** — retrieving a post's caption from its public Instagram embed page; distinct from manually supplied caption fallback.
- **Manual caption fallback** — caption text supplied by the user when automatic caption fetching fails or is skipped.
- **Source / provenance** — whether a pipeline stage or result is fixture-derived mock data (`mock`) or produced from real input, logic, or external calls (`real`).
- **Submission mode** — `mock` (all mock), `hybrid` (mix of mock and real), or `real` (all real) summary derived from stage/result provenance.
- **Linked-profile resolution** — three-tier anonymous fallback used when a caption has no full address but mentions `@handle`/profile link or yields a conservative inferred brand-handle profile, or when a direct profile URL is submitted: tier 1 public profile/head/bio/meta address clues first (including multiple branch addresses) and profile-embed caption scan only when bio/meta has no address, tier 2 external website link scrape including bounded same-site location pages, tier 3 name/city search.
- **Profile embed scan** — parsing the anonymous public profile embed page (`/<handle>/embed/`) for profile identity (such as `full_name`) and recent post captions that contain address clues, used without overriding bio/meta address clues.
- **Initial classifier** — deterministic caption classification before resolution that identifies restaurant candidates from full address pairs, numbered/bulleted list entries (names without handles and `@handle` entries), or caption mentions when no list exists; reports candidate count and labels in the `classify_evidence` stage summary.
- **City hint** — city or locality token derived from hashtags or (when no hashtag hints exist) capitalized text (for example `#torontofoodies` → `toronto`, `#MyOttawa` → `ottawa`; generic tags such as `#foodies` and composite tags like `#bestfoodtoronto` ignored) used to disambiguate partial street addresses and name/city searches.
- **Website scrape** — safely fetching external website links found in the profile bio/header or post caption and parsing visible text/JSON-LD for restaurant name and address clues.
- **Name/city search** — tier 3 fallback querying free OpenStreetMap/Nominatim by restaurant name or handle plus city hints, including caption-listed names, possessive/comma variants, and aliases such as `Barbeque` → `BBQ`. Queries are scheduled fairly across candidates, an `Ontario` fallback allows validated GTA/out-of-Toronto matches when the caption city hint fails, and a result is accepted only when its place name matches the requested candidate; unresolved names are reported in the stage summary.
- **Places fallback** — optional Google Places Text Search provider used only for name/city candidates still unresolved after OpenStreetMap/Nominatim. Configured with `-google-places-api-key` / `GOOGLE_PLACES_API_KEY`; results are name-validated and keep `name_city_search` evidence. Without a key, unresolved names are reported with a Places-not-configured note.
- **Logs section** — collapsible test-bench panel on the latest submission that formats the payload, extraction cards, pins, and numbered pipeline stages as readable plain text with a **Copy logs** action for easy sharing.
- **Resolver cache** — bounded, process-local, TTL-based in-memory cache for caption, profile, website, geocode, and Places results used to accelerate repeated submissions. Caches are not persisted, never store failures, return defensive copies, and are cleared by **Clear stored pins** or process restart.
- **Restaurant name validation** — rejecting blank, generic/UI-label, handle-only, URL-only, or street-address names; fallback prefers a valid geocoder place/business name, then a caption-listed name, then a humanized handle, with validation notes surfaced in stage summaries.
- **Intersection fallback** — conservative profile-bio fallback for venues such as food trucks whose address is an intersection (for example `📍 Kent & Slater`): query Nominatim with `Kent / Slater, <city>`; use the geocoded result as a pin if found, otherwise retain the extraction with bio location text and no pin.
- **Stored pins clear** — `DELETE /v1/submissions` / "Clear stored pins" test-bench action that removes all locally persisted mock and real submissions and their derived map pins after confirmation; fixtures remain available.
- **Multi-restaurant submission** — one share whose evidence resolves to more than one restaurant, producing multiple `extractions` and `pins`.
- **Aggregated extraction results** — combined list of extractions/pins collected across all applicable resolution tiers for a submission.
- **Duplicate suppression / dedupe key** — normalized street-address or normalized name+city matching that collapses repeated restaurant instances across tiers while preserving distinct branches.
