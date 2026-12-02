# In progress

## Delivery spike — no-Mac, $0 iOS share extension

**Status:** Active — Spike 1a scaffold written (2026-12-02); awaiting repo push + Supabase/Sideloadly setup
**Classification:** feature (spike)
**Goal:** Prove build → sign → install → custom share sheet → token POST → persistence, from Windows with a free Apple ID, before investing in the resolver.

### Acceptance criteria

- [ ] GitHub Actions macOS builds an unsigned IPA with a nested `.appex`; artifact downloads.
- [ ] Sideloadly signs and installs with a free Apple ID; the app launches.
- [ ] The extension appears in the Instagram and Safari share sheets.
- [ ] Sharing opens a custom SwiftUI sheet (not the default compose view).
- [ ] Send POSTs the URL + personal token to the stub endpoint; server log shows both.
- [ ] Data persists across relaunch and reinstall (same bundle ID).
- [ ] No App Groups or Keychain-sharing entitlements are required.
- [ ] $0 recurring cost; all build/sign work is Windows-only.

### Sequence

1. **Spike 1a** — pure SwiftUI app + native share extension (gate).
2. **Spike 1b** — Expo app + config plugin (only if 1a passes).

### Out of scope

Scraping, LLM, geocoding, maps, tags, real auth, real screens.

### Key decisions

- Delivery: public GitHub repo → GitHub Actions unsigned IPA → Sideloadly (free Apple ID) → re-sign every 7 days.
- Extension posts directly to the backend with a baked token; **no App Groups/Keychain entitlements**.
- Stub endpoint: Supabase Edge Function `ingest-stub` writing to `spike_posts`.
- Bundle IDs: `com.jackwiebe.restaurantpull` and `com.jackwiebe.restaurantpull.share`.

### Setup (user-run)

1. `git init` + create a **public** repo (free macOS Actions minutes) + push.
2. Supabase: run `supabase/spike_posts.sql`, deploy `supabase/functions/ingest-stub`, set function secret `APP_TOKEN`.
3. GitHub secrets: `SUPABASE_INGEST_URL` (the deployed function URL) and `APP_TOKEN` (same value).
   - Use a **disposable spike token** (e.g. a random string), not a real credential: the public repo's workflow artifact contains the built IPA with the token baked in. Treat it as burned; delete/rotate after the spike.
4. Windows: install iTunes + Sideloadly; enable Developer Mode on the iPhone.
5. Run the `iOS delivery spike` workflow, download the IPA artifact, sideload with Sideloadly (do not change the bundle ID).

### Local validation

- `project.yml` and the workflow parse as valid YAML; `Info.plist` is valid XML.
- No secret-like strings committed; `Secrets.swift` holds placeholders and is overwritten in CI.
- Swift/Xcode checks cannot run on this Windows machine; CI (`swift test` + `xcodebuild`) is the first real verification.

### CI history

- 2026-12-02: macOS runner provisioning issue — first job cancelled after ~15 min with no runner (GitHub Actions incident + known macOS queue bug).
- 2026-12-02: `swift test` failed — ambiguous `SharePayload` init (both initializers had all-defaulted parameters). Fixed by making `urlString` required.

### Next

1. User: init/push the public repo, set up Supabase + secrets, install Sideloadly/iTunes, enable Developer Mode.
2. Run the workflow; sideload the IPA; execute the smoke checklist.
3. If all criteria pass, scope Spike 1b (Expo + config plugin); otherwise pivot to iOS Shortcut + PWA.
