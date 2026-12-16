# Operations

How to run, test and change things. Commands assume the repo root unless they
`cd site`.

## Run the site

```sh
cd site && npm run dev        # http://localhost:3000, uses site/.env.local (production Supabase + R2)
```

There is no separate staging: local dev talks to the production database and
bucket. The e2e tests create throwaway users and delete everything they made.

## Checks

| What | Command | Notes |
|---|---|---|
| Types | `cd site && npm run typecheck` | |
| Lint | `cd site && npm run lint` | 0 errors expected (warnings are `<img>` in the builders) |
| Unit | `cd site && npm test` | Vitest: spec port vs vectors, storage, redirects, username and profile-field checks |
| E2E | `cd site && npm run test:e2e` | Needs `npm run dev` running; api, ui (album), moderation, versions, builders (Daypack + Weekpack, uses samples/), journey (creator → moderator → visitor by clicking only: zip upload, changes requested, notice, resubmit, approve, gallery, report, takedown), profile (sign-up username checks without submitting, profile editing with avatar/cover and removing them, visitor view), owner (unlist/list, delete, withdraw, account deletion both ways), reports (report → moderator sees it in the Reports tab → takedown with a reason → owner sees the reason → restore from the Published tab → pack history; an update's diff against the live version in the Queue), notices (submit → moderator approves/requests changes via RPC → owner sees the navbar dot and the note on `/notices` → dot clears; empty state for someone with no packs) suites (each also runnable alone: `test:e2e:<name>`; `SHOTS=dir` saves screenshots; `BASE=http://localhost:<port>` for another dev server). R2's CORS allows ports 3000 and 3101–3110, so run extra dev servers on those. Cleanup also deletes `profiles/<id>/` images |
| DB security | `supabase/scripts/test_security.sh` | Every migration on a scratch local Postgres, then the attack checks in `supabase/tests/security.sql` |
| Spec | `pytest spec/tests` | Needs `pip install -r spec/requirements.txt` |
| CLI | `cd cli && go vet ./... && go test ./...` | Runs `spec/vectors/vectors.json`; after changing `spec/schedule.schema.json`, copy it to `cli/internal/spec/` (a test checks) |
| CLI look | `cd cli && go run ./cmd/wallpy` in a dark **and** a light terminal; `vhs <tape>` records both (needs `brew install vhs`) | Every screen goes through `internal/ui`; piped output must be plain (`go run ./cmd/wallpy \| cat -v`) |
| CLI against dev | `WALLPY_SITE=http://localhost:3000 WALLPY_HOME=$(mktemp -d) go run ./cmd/wallpy get zelda-wind-waker` | `WALLPY_SITE` points at another site (downloads aren't counted there: dev shares the production DB); `WALLPY_HOME` keeps test packs out of your real library |
| CLI desktop check | `cd cli && WALLPY_TEST_DESKTOP=1 go test ./internal/wallpaper` | Really changes the wallpaper, verifies, restores the original (refuses if the original file can't be found) |
| Build | `cd site && npm run build` | |

Local Postgres for the security tests: Homebrew `postgresql@17` on
`localhost:54329`, user `postgres`.

## Change the database

1. Add `supabase/migrations/<yyyymmddhhmmss>_<name>.sql`.
2. Add attack checks to `supabase/tests/security.sql`; run `supabase/scripts/test_security.sh`.
3. Apply: `supabase/scripts/prod_sql.py migrate supabase/migrations/<file>.sql` (one transaction, recorded in `supabase_migrations.schema_migrations`).
4. Regenerate types: `cd site && npm run db:types`.

`supabase db dump` and direct connections don't work on this restored project;
`prod_sql.py` goes through the Management API using the Supabase CLI login.
Read-only queries: `supabase/scripts/prod_sql.py query "select ..."`.

## Storage (R2)

- Bucket `wallpy-public`, public at `https://wallpy-cdn.siphyshu.me`.
  Keys: `blobs/<sha256>` (pack images, thumbnails), `profiles/<uid>/<sha>.<ext>`, `artists/<sha>.<ext>`.
- Bucket `wallpy-packs` (private): `recovered/` originals and `archive/` zip. Keep.
- CORS allows `https://wallpy.siphyshu.me`, `http://localhost:3000` and, for parallel dev servers (worktrees), `http://localhost:3101`–`3110` (added 2026-10-17; remove before launch). Change it with the S3 API (`GetBucketCors`/`PutBucketCors`) using the R2 keys in `site/.env.local`.
- Browser `fetch()`es of CDN files use `cache: 'reload'`: `<img>` tags cache copies without CORS headers.

### Cloudflare cache (set up 2026-10-20)

1. Caching → Cache Rules: hostname `wallpy-cdn.siphyshu.me` → eligible for cache, edge TTL from origin `Cache-Control`, browser TTL respect origin.
2. Rules → Transform Rules → modify response header: set `Access-Control-Allow-Origin: *` for the same hostname.

Both live on zone `siphyshu.me` (Rules → Cache Rules and Transform Rules, descriptions start "Wallpy CDN"). They go together: R2 only adds CORS headers when a request has `Origin`, and the
edge cache doesn't vary on it, so without step 2 a cached copy can lack them.
`*` is fine: files are public and content-addressed.

## Image renditions

Uploads make a 640px thumbnail and a 1920px preview WebP of every image
(`lib/packs/client-upload.ts`). Files stored without them (before 2026-10-17,
or packs made through the API without renditions) can be backfilled; it's
idempotent and dry-runs without `--apply`:

```sh
cd site && node --env-file=.env.local ../supabase/seed/backfill_file_renditions.mjs --apply [--only slug,slug]
```

Use `--only` while e2e suites may be running, so their throwaway packs are left alone.

## Moderation

Make someone a moderator: `update public.profiles set role = 'moderator' where username = '...'`
(admins: `role = 'admin'`). The queue is `/moderation` (404 for everyone else).

## Sample packs

`samples/` (see its README) has a Daypack and a Weekpack for trying workflows by
hand; `node samples/make.mjs` regenerates them.

## Seed real packs

For adding curated packs to production in bulk (2026-10-20: six packs and two
new versions). Build a folder per pack (`schedule.toml` spec 2 with name,
author, description + `images/`), check each with `wallpy check <folder>`, set
the details in `PACKS` at the top of `site/scripts/seed-packs.mjs`, then
`cd site && node --env-file=.env.local scripts/seed-packs.mjs --dir <folder>`
(`--only slug,...`, `--no-approve`). It signs in as siphyshu with an admin
magic-link token (no email, no password), uploads through the live API exactly
as the wizard does (originals + 640/1920 WebP renditions), submits, and
approves with `moderate()`. Entries with `slug` submit a new version of that
pack. The 2026-10-20 pack folders are kept in `_src/seed-packs-2026-10-20/`.

macOS dynamic wallpapers (`.heic`) hold every frame plus their timings:
`site/scripts/heic-frames.swift` extracts them (instructions at the top).
Dynamic Wallpaper Club (dynamicwallpaper.club) hosts the full-size originals of
most popular packs; its 1600px previews are what older packs were made from.

## Refresh the CLI's city list

`internal/geo/cities.tsv.gz` comes from GeoNames. To refresh it, download
`cities15000.zip` (unzip it), `admin1CodesASCII.txt` and `countryInfo.txt`
from https://download.geonames.org/export/dump/ into a folder, then
`cd cli/internal/geo && go run gen/main.go <folder>` and run `go test ./internal/geo`.

`internal/geo/windows_zones.tsv` (Windows time zone → IANA, for `location
auto` on Windows) comes from CLDR's
[`windowsZones.xml`](https://github.com/unicode-org/cldr/blob/main/common/supplemental/windowsZones.xml):
the `territory="001"` `mapZone` lines as `name<TAB>zone`, with the old IANA
names CLDR keeps (Asia/Calcutta and others) replaced by zone.tab's.
`go test ./internal/geo` fails on any zone without a city.

## Release the CLI

Config: `cli/.goreleaser.yaml`; it ignores the `python-*` tags (the old CLI's
archive). Dry run (everything but publishing, no tag needed):
`cd cli && goreleaser release --snapshot --clean`, then look in `cli/dist/`.

Publishing runs in GitHub Actions (`.github/workflows/release.yml`) when a
`v*` tag is pushed. Ask first; it's public and permanent:

1. One-time (done 2026-10-27): `siphyshu/homebrew-tap` and
   `siphyshu/scoop-bucket` (each with a README, so they have a branch), the
   `siphyshu/winget-pkgs` fork of `microsoft/winget-pkgs`, and the repo
   secret `RELEASE_TOKEN`: a classic token with `public_repo` (it pushes the
   cask and the Scoop manifest and opens the winget pull request; fine-grained
   tokens can't open pull requests on Microsoft's repo). The release itself
   uses the workflow's own `GITHUB_TOKEN`.
2. `git tag v3.0.0 && git push origin v3.0.0` (the Go CLI starts at v3: the
   Python CLI was 2.x on PyPI). Watch it with `gh run watch`.
3. winget: the first pull request to `microsoft/winget-pkgs` is reviewed by
   hand and takes a few days; later versions are usually merged automatically.

AUR (`wallpy-bin`) is off: registrations were closed on 2026-10-27. When they
reopen: make the account, add `~/.ssh/aur.pub` to it,
`gh secret set AUR_KEY --repo siphyshu/wallpy < ~/.ssh/aur`, pass `AUR_KEY` in
`release.yml`, delete `disable: true` under `aurs` in `.goreleaser.yaml`, and
put the `yay -S wallpy-bin` line back in `site/lib/install.ts` and
`cli/README.md`.

Tags `v*` version the CLI (the site isn't versioned). Binaries are unsigned:
the Homebrew cask clears macOS's quarantine flag; signing and notarizing
(macOS) and code signing (Windows SmartScreen) are on the roadmap.

## Retire the Python CLI on PyPI

`cli/python/farewell/` is `wallpy` 2.26.1, the last PyPI release (the original 2.25.0 README under a "moved" note): no
dependencies; any command prints how to move to the new app (remove with
pip/pipx, the Windows `WallpyService` task, install with brew/winget) and
exits 1; `python -m wallpy.service` (what the old Windows task runs) exits
quietly. Build and upload (needs a PyPI API token for the `wallpy` project):

```
cd cli/python/farewell
python3 -m venv /tmp/twine && /tmp/twine/bin/pip install build twine
/tmp/twine/bin/python -m build && /tmp/twine/bin/twine upload dist/*
```

## CI

`.github/workflows/ci.yml` on every push to `main` and every pull request: the
CLI's `go vet` and `go test` on macOS, Linux and Windows, and the site's
typecheck, lint and unit tests. The site's e2e suites need production
Supabase + R2, so they stay local.

## Hosting (Vercel)

- Vercel project `wallpy` (team siphyshu's projects). Pushing `main` deploys production; other branches get preview URLs. The local `.vercel/` link sits at the repo root.
- Project root `site/`, production domain `wallpy.siphyshu.me` (DNS: `CNAME wallpy → cname.vercel-dns.com`, DNS only in Cloudflare).
- Environment variables: everything in `site/.env.local`, plus `CRON_SECRET`.
- Functions run in `bom1` (Mumbai, `regions` in `site/vercel.json`), next to the Supabase project (`ap-south-1`). They ran in `iad1` (US East) until 2026-10-27, so every database read crossed the globe (~1s per gallery request). If either moves, move the other.
- `site/vercel.json` runs `/api/keepalive` daily (06:17 UTC): one public read so the Supabase free plan never pauses for inactivity. Vercel sends `Authorization: Bearer $CRON_SECRET`; other callers get 401 when the secret is set.

## SEO

- `/robots.txt` (`app/robots.ts`) blocks only `/api/`; private pages (sign-in, upload, moderation, notices, editing) say `noindex` in their own metadata, and so do unlisted packs, packs not yet public and gallery searches. `/sitemap.xml` (`app/sitemap.ts`, rebuilt hourly) lists the public pages, gallery categories that have packs, every listed pack and the profiles that own them.
- Canonical links: each public page sets `alternates.canonical`; the gallery's canonical keeps only the category (in the path), `tag` and `page`.
- Share cards (1200 × 630 JPEG, ~30–100 KB; drawn by `next/og`, converted by `sharp`; shared parts in `lib/og.tsx`):
  - Homepage `app/opengraph-image.tsx`: the hero island as a framed time slice, logo, headline, macOS / Windows / Linux. Also the fallback for every page without its own card (privacy, terms, sign-in).
  - Pack `app/packs/[slug]/opengraph-image.tsx`: the placard (kind and image count, title, credit, `wallpy use <slug>`, the cover at 700 px, a sky strip of up to six images in schedule order, `lib/share.ts`).
  - Gallery and categories `app/og/gallery/[[...category]]/route.tsx` (a route, since Next allows no opengraph-image under an optional catch-all; the gallery page's metadata points to it): the gallery is a bento of the six most downloaded covers (one over 2 × 2 cells, five around it) under a wallpack count; a category is a wall of its own covers, or the gallery card while it has none.
  - Profile `app/profile/[username]/opengraph-image.tsx`: cover banner, avatar, name, pack count, four packs. Docs `app/docs/opengraph-image.tsx`: a terminal with the install and `wallpy use deku-tree`, in the CLI's own output format, rebuilt daily.
  - Data-driven cards are CDN-cached for an hour. Fonts in `site/assets/fonts/` (Instrument Serif, Inter; OFL); glyphs outside them (e.g. Chinese titles) are fetched by `next/og` from Google Fonts. Preview any card at its URL (e.g. `/packs/<slug>/opengraph-image`, `/og/gallery/games`); after a change, re-scrape with the platforms' debuggers (e.g. https://developers.facebook.com/tools/debug/).
- Icons: `app/favicon.ico` (16, 32, 48 px), `app/icon.png` (512), `app/apple-icon.png` (180, on `#111111`), `public/icon-192.png` and `app/manifest.ts`. All come from `public/waves.png`; after changing the logo, run `node scripts/icons.mjs` in `site/` and commit the outputs.
- After going live: submit `https://wallpy.siphyshu.me/sitemap.xml` in Google Search Console and Bing Webmaster Tools (needs a DNS TXT record to verify the domain).

## Test the CLI on Windows

The Windows setter and agent are compile-checked and unit-tested only. This
is the end-to-end pass, run by Claude Code (or a person) **on the Windows
machine, in the logged-in desktop session** (not over SSH: a wallpaper set
from a non-interactive session doesn't reach the screen). Turn on Remote
Control so the session on the Mac can message it. Log each step as pass/fail
with what you saw; for a failure, keep the command, its output and
`%LOCALAPPDATA%\Wallpy\agent.log`.

Where things live: data in `%LOCALAPPDATA%\Wallpy` (`state.json`, packs,
`agent.log`); the agent starts from `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
value `Wallpy` = `"…\wallpyw.exe" run` (3.0.0 used a Task Scheduler task
`Wallpy` instead, which only an admin can delete: `schtasks /Delete /TN Wallpy /F`);
the wallpaper is `HKCU\Control Panel\Desktop\Wallpaper` (style Fill, every
monitor). Check the screen with a screenshot, not just the registry.

1. **Install.** `winget install siphyshu.Wallpy` once
   microsoft/winget-pkgs#462820 is merged, else
   `scoop bucket add siphyshu https://github.com/siphyshu/scoop-bucket; scoop install wallpy`.
   Note any SmartScreen or Defender warning (the binary is unsigned).
   `wallpy --version` says 3.0.0; `wallpy doctor` is all green or says how
   to fix what isn't.
2. **First run.** `wallpy` alone: the welcome and next steps read well in
   Windows Terminal and in the old console (`conhost`); colours and symbols
   render, no mojibake.
3. **Location.** `wallpy location auto` (from the Windows time zone), then
   `wallpy location "Pune"` (search) and `wallpy location 18.52,73.86`;
   sunrise/sunset in `wallpy show <daypack>` match the place.
4. **Packs.** `wallpy browse`, then `wallpy get` a Daypack from the live
   site. `wallpy list` and `wallpy show <pack>` are right. Re-running `get` is
   a no-op. The gallery may have no Weekpack or Album: use
   `samples\colour-week` (Weekpack) and `samples\quick-album` (Album, every
   5 minutes) by folder with `wallpy use` (`get` takes names only).
5. **Use.** `wallpy use <daypack>`: the screen changes at once to the image
   for now, the registry points into the pack folder, and the Run key has
   `Wallpy`. Repeat with the Weekpack and the Album. `wallpy doctor` is all
   ✓ (a 3.0.0 leftover task shows as a `!` note with its admin command).
   With a 3.0.0 task left over, `use` asks to remove it: "Not now" prints the
   command; "Remove" brings up Windows' admin prompt; No there prints the
   command; Yes removes it (`schtasks /Query /TN Wallpy` fails afterwards).
6. **Agent.** With the Album, watch it change by itself at least twice. Sign
   out and back in, once on AC and once on battery: the agent comes back
   (`wallpy doctor`, `agent.log`) and the right image is showing. No console
   window flashes up at login. Turn Wallpy off in Settings › Apps › Startup:
   doctor says so; turn it back on.
7. **Pause / resume.** `wallpy pause`: no more changes. `wallpy resume`:
   catches up to the image for now.
8. **Update / remove.** `wallpy update` (nothing new is fine),
   `wallpy remove <pack>` on a pack that isn't active. `wallpy stop`: no
   agent left (`doctor`), wallpaper unchanged; `scoop update wallpy` (or a
   file swap) now works; `wallpy resume` starts the agent again.
9. **Awkward paths.** Run once with `WALLPY_HOME` set to a folder with a
   space and a non-ASCII character (e.g. `C:\Users\Public\Wallpy tést`):
   `get` + `use` still set the wallpaper.
10. **Multiple monitors**, if there are two: both show the image.
    **Virtual desktops**, if there are two (Win+Ctrl+D): the current one
    changes; the others keep their own wallpaper (by design).
11. **Pack check.** Clone the repo, `wallpy check samples\colour-week` and
    `wallpy check samples\harbour-lights` both pass.
12. **Uninstall.** `wallpy uninstall`, answering Delete: the Run key entry
    is gone, no agent is running, the data folder is deleted, and the
    wallpaper on screen survives (copied to the Pictures folder, which may be
    in OneDrive; check it isn't black after a sign-out). Then
    `winget uninstall siphyshu.Wallpy` (or `scoop uninstall wallpy`).

When done: tick the Windows half of "Run on a real … Windows machine" in
`ROADMAP.md` with the date and Windows version, add a ROADMAP item per bug,
and commit. Fixes go out as a patch release (see "Release the CLI").

## Releases

- The Python CLI's last version is archived as tag/release `python-v2.25.0`. The Go CLI is versioned from `v3.0.0` (tags `v*`).
