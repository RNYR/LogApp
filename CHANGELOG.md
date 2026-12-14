# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.0.12] - 2026-12-14

Fixes from the second round of outside reviews (backend, frontend, operations)
and the live probe of 2026-12-14. No database migrations: an upgrade from
2.0.9–2.0.11 keeps the data as it is.

### Fixed

- **HTTPS by IP / VPN.** A normal upgrade now checks before anything changes:
  `SKLAD_LAN_IP` must be set, `sklad-app` and `sklad-caddy` must use the
  `sklad_sklad_data` / `sklad_caddy_data` volumes, and the Caddy image is pulled
  first. A hand-recreated `sklad-caddy` (wrong project label) is replaced. After
  the switch, the new `sklad-stack tls` proves HTTPS works by IP and by name;
  `check` runs it too.
- **A new rental inherited the previous one.** Saving an item out of
  Feasibility kept the old renter, dates and note (an instantly overdue return
  date). Leaving Feasibility now clears them; the form asks for a renter.
- **Refresh in the rental form overwrote other people's changes.** Individual
  edits now send only the fields you changed, rebased on the fresh values.
- **New inventory entries were created twice** when a later one failed and you
  retried. Each entry leaves the list as soon as it is saved.
- **Signed out without noticing.** An expired session now shows the sign-in
  page instead of silently browsing as a guest. The CSRF token comes from the
  server (fixes 403s on the test stack, whose cookie has another name).
- **Camera stayed on** when you left the Scan page while it was starting, and a
  double tap on Start opened two streams.
- **Overdue report** retried partly delivered reports (duplicates in Discord)
  and permanent errors such as a deleted webhook. It no longer does.
- **Admin lock-out:** failed sign-ins from one address no longer block the
  Admin from every address.
- **Public scan log** could grow without limit: codes over 128 characters are
  refused, anonymous resolves are limited (1200 per 10 minutes), and scan
  events older than 180 days and Discord deliveries older than a year are
  pruned before each backup.
- **Legacy import** matched types and statuses case-sensitively and accepted
  malformed dates.
- The app's own one-year HSTS header is gone (Caddy decides; it sends 0).
- Wrong current password on the change-password page says so. The overdue hint
  now says "0 = due today or overdue". Renaming a person survives (de)activating
  another. Archived items drop out of the rental form on Refresh.

### Operations

- `restore-db` checks the file with the new `sklad inspect-db` (schema version
  and that `SKLAD_ADMIN_USERNAME` is an active Admin), keeps a never-rotated
  `Backup/sklad/pre-restore-<time>/`, puts the old database back by itself if
  the restored one does not come up, and backs up after success.
- A test-stack wipe saves the test database to
  `Backup/sklad-test/pre-wipe-<time>/` first (`--force-wipe` to skip), treats a
  failed volume removal as fatal and no longer starts the stack. `test-stack up`
  on an empty volume refuses an admin other than the live one.
  `.env.test.example` defaults to `pekat`.
- `check`: timeouts, a lock, alerts only after 2 failures in a row, an alert
  when the newest backup is older than 36 h, log rotation. **After upgrading,
  run `sudo ./scripts/sklad-stack schedule` once** (new cron line).
- `prune` removes only Sklad images (label `sklad=1`). The pre-deploy backup
  saves the installed `.env` and Caddyfile, not the new bundle's.
- Base image `alpine:3.23.8`. Docs: two operator flows (upgrade live keeping
  the data; fresh test database → promote), "Verifying HTTPS by IP".

## [2.0.11] - 2026-12-03

Fixes from the outside review of 2026-12-02.

### Fixed

- **"Apply to all" could erase notes and dates.** Typing into Note or a date
  and deleting it again sent an empty value, which cleared that field on every
  selected item. In apply-to-all mode an empty field now means "keep current".
  Individual edits still clear a field you empty on purpose.
- **Return date before the sent date was accepted.** The server and the rental
  form now reject it whenever a save sets a date. Older rows with inverted
  dates stay editable in other fields.
- **Refresh in the rental form threw away typed input** (the way out of a
  "changed by someone else" conflict). It now keeps the shared fields and the
  per-item drafts of items that are still selected.
- **Typed IDs:** only `PV` codes are completed (`pv5`, `PV-0005` → `PV-005`);
  other codes such as `CAM1` are no longer rewritten.
- **Health check** only pinged SQLite. It now also runs a query, writes a file
  in the data directory and reports less than 64 MB free as unhealthy.
- **Backups at every start:** a restart loop replaced the 50 kept daily
  backups with copies of the current state. A start now skips the backup when
  one younger than the interval exists. Leftover `.pending` files from a killed
  backup are removed after an hour.
- **A failed daily overdue report was lost for the day.** It is retried every
  15 minutes; per-item dedupe prevents duplicates.
- **Rental alerts:** new entries created already out (status other than
  Feasibility) are announced; the delivery outcome is recorded even if the
  request ended meanwhile (no rows stuck in "pending").
- **Discord markdown:** item names, notes, renters, types and statuses are
  escaped, so text such as `[Return form](https://…)` cannot post a disguised
  link.
- **Anonymous rental saves are rate-limited** (120 per 10 minutes per client;
  HTTP 429 with Retry-After). Signed-in users are not limited.
- **Passwords:** new users and password changes need 12+ characters, like the
  seeded admin.
- **HSTS fallback is 0.** A missing `SKLAD_HSTS_MAX_AGE` used to mean one year,
  which with the private CA could lock browsers out after a CA loss.
- **Test-stack safety:** `nas-replace` and `push-test-to-nas` only accept an
  absolute path whose last folder is `sklad-test` (a typo could have deleted
  the live folder). `test-stack` no longer executes `.env.test` as a script
  and checks its ports against the right files.
- **Docs:** `SKLAD_ADMIN_USERNAME` (`pekat` on the live NAS) is in
  DEPLOY-QNAP §2 and the CUTOVER table; the emergency rollback and PATH lines
  find Container Station's `docker-compose`.

### Added

- `sklad-stack backup` also saves `.env` (mode 600) and the Caddyfile in use.
- `sklad-stack restore-db` prints where its safety backup went.
- `sklad-stack schedule` / `unschedule` (as root): nightly backup at 02:30
  and a health check every 5 minutes in QNAP's persistent crontab.
- `sklad-stack check [--quiet]`: exits 1 when a container is down or
  unhealthy or the data disk is low (`SKLAD_MIN_FREE_MB`, default 1024); with
  the new optional `.env` key `SKLAD_ALERT_WEBHOOK_URL` it posts once to
  Discord when a problem starts and once when it is over.
- `sklad-stack prune`: removes old sklad images (keeps the current, the
  rollback image and `SKLAD_KEEP_IMAGES`, default 3, others), dangling images
  and build cache older than a week. `nas-deploy` runs it after a healthy
  deploy.

### Changed

- Base images pinned (`node:22.23.5-alpine3.23`, `golang:1.26.9-alpine3.23`,
  `alpine:3.21.10`, `caddy:2.11.9-alpine`); `npm ci` and `go mod download`
  retry up to three times.
- `react-router-dom` 7.18 (fixes a high-severity ReDoS and open-redirect
  advisories), `i18next` 26.7 and `react-i18next` 17.1; `npm audit` of the
  shipped dependencies is clean.

## [2.0.10] - 2026-12-02

### Fixed

- **Zombie processes exhausted the NAS.** The Caddy containers (live and test)
  had no init process. Their HTTPS health check runs busybox `wget`, which
  starts an `ssl_client` helper; Caddy, as PID 1, never reaped it, so every
  check (every 30 s) left a zombie behind — 15,781 by the time the NAS
  struggled to start new processes. Both Caddy services now set `init: true`
  (the app containers already did), and CI checks it in both compose files.

## [2.0.9] - 2026-11-18

### Added

- **Fresh start on the test copy** ([docs/FRESH-START.md](docs/FRESH-START.md)):
  build the inventory on an empty test stack, then make that database the live
  one. `./scripts/test-stack export` writes a consistent copy of the test
  database to `<share>/Backup/sklad-test/<time>/sklad.db`.
- New inventory entries can take a typed ID — e.g. the one already printed on
  the item's label (`pv-17` → `PV-017`); empty still picks the next number.

### Changed

- `sklad-stack restore-db` backs up the live database first, and refuses a
  database without the live Admin account (`SKLAD_ADMIN_USERNAME`), which
  would otherwise lock the Admin out (`SKLAD_SKIP_ADMIN_CHECK=1` overrides).
- `test-stack` finds QNAP's `docker-compose` inside Container Station and warns
  when run from the RAM disk, like the live scripts.

## [2.0.8] - 2026-11-04

### Changed

- **Phones:** the inventory fits a phone screen without sideways scrolling in
  the public Editor view. SN, type, sent date, renter and note columns are
  hidden below 768 px; renter and note appear under the item name, the return
  date under the status.
- **"Rented to" column** on wider screens (it used to be a small line inside
  the Note cell).
- **Selecting items no longer moves the list.** On Inventory the rental form
  sits below the list; a bar pinned to the bottom ("Selected: N · Open rental
  form") leads to it. On Scan the form stays on top.
- **Manual code entry** completes hand-typed tags (`pv-5`, `PV5`, `pv 005` →
  `PV-005`) and keeps an unknown code in the field so it can be corrected.

## [2.0.7] - 2026-11-03

### Added

- **Discord rental alerts.** New switch "Post rental changes" in Admin →
  Settings (`discord.rental_alerts`, off by default, needs "Enabled"). Every
  save that starts or changes a rental — a status other than Feasibility, or
  edited dates, note or renter on a rented item — posts one message to the
  existing webhook with asset ID, name, old → new status, renter, dates, note
  and who saved it. A bulk save is one message; returns and item-record edits
  are not posted. Delivery runs in the background after the save commits and
  is listed in the delivery log (trigger `rental`).

### Fixed

- The overdue report's per-item/per-day dedupe now only counts overdue
  deliveries, so a rental message can never hide an item from that day's
  overdue report.
- The delivery log shows readable trigger names.

## [2.0.6] - 2026-11-03

### Fixed

- **Stalls and dropped requests in Chrome/Brave.** Caddy advertised HTTP/3
  (`Alt-Svc: h3=":443"`) on its container port, but HTTP/3 needs UDP, which
  the compose files do not publish — and on the NAS host port 443 belongs to
  QTS (Sklad answers on 8443). Browsers kept retrying HTTP/3 against the wrong
  service. All Caddyfiles now serve HTTP/1.1 and HTTP/2 only; CI checks it and
  also validates `deploy/Caddyfile.test`.

## [2.0.5] - 2026-11-03

### Fixed

- **Deployment survived no reboot.** On QNAP, `/share` is a RAM disk rebuilt at
  boot; only shared folders under `/share/CACHEDEV1_DATA` persist. The scripts
  installed to `/share/Container/sklad` and backed up to `/share/Backup/sklad`,
  so a reboot wiped the release folder (scripts, Caddyfile, `.env`) and the
  backups; Caddy then could not start. Defaults are now
  `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad` (and `sklad-test`),
  backups go to `<share>/Backup/sklad` next to the install, and `nas-deploy`,
  `nas-replace` and `sklad-stack backup` refuse RAM-disk paths. Data in Docker
  volumes was not affected.
- The scripts find `docker-compose` inside the Container Station package when
  the `/share/Container/bin` symlink is gone (it also lives on the RAM disk).
- `nas-cutover finish` creates a fresh archive of the legacy app when the one
  recorded by `go` is missing, before deleting anything.

## [2.0.4] - 2026-11-02

### Fixed

- `nas-cutover finish` removes the legacy image by ID when its tag has moved
  on (the live `equipment-log` container runs an untagged image), so the old
  app is deleted completely; `status` reports such an image instead of
  calling it deleted.
- `nas-cutover status` / `sklad-stack` print `missing` on one line for a
  container that does not exist yet.

## [2.0.3] - 2026-11-02

### Fixed

- The NAS deploy scripts (`nas-deploy`, `sklad-stack`) now work with QNAP's
  standalone `docker-compose`; they required the `docker compose` plugin, which
  Container Station does not ship, so the first install stopped with
  "'docker compose' is not available".
- `push-to-nas` / `push-test-to-nas` no longer send macOS extended attributes,
  which made the NAS's tar print hundreds of harmless warnings.

### Added

- `./scripts/sklad-stack build` builds `sklad:<SKLAD_IMAGE_TAG>` with the
  release metadata (used by the first install; replaces the manual
  `docker compose build` step in CUTOVER.md and DEPLOY-QNAP.md).

## [2.0.2] - 2026-11-02

Go-live release: security hardening from the readiness review, production
deployment and cut-over tooling, and better scanning of thin labels.

### Security

- The first-boot Admin password must be 12+ characters and not a published
  example value; `.env.example` no longer ships a usable placeholder.
- Changing a password signs out every other session of that account.
- CSV export prefixes cells starting with `=`, `+`, `-`, `@`, tab or CR with an
  apostrophe, so spreadsheet applications do not evaluate them as formulas.
- `SKLAD_TRUST_PROXY` defaults to `false`; the compose files set it to `true`
  because Caddy is the only way in.

### Changed

- The server refuses to open a database migrated by a newer release instead of
  running on a schema it does not know (rollback = restore the pre-upgrade
  backup).
- `docker-compose.yml` pins the project name and volume names (`sklad`,
  `sklad_sklad_data`, `sklad_caddy_*`), and tags the image
  `sklad:${SKLAD_IMAGE_TAG:-local}` so the previous release stays available.
- `.env.example` sets `SKLAD_HSTS_MAX_AGE=0` for the device-enrolment period.
- `.env.test.example` and `deploy/Caddyfile.test` are now committed, so the
  test stack works from a fresh clone.

### Added

- Scanner quiet-zone assist: when a frame does not decode, ZXing retries on
  crops that end inside the label's white margins. Thin CODE128 labels wrapped
  tightly around dark parts (e.g. lens barrels) now read in the live view and
  with Scan from photo; on browsers with a native `BarcodeDetector` it runs on
  every 4th empty frame. `docs/LABELS.md` has printing tips for such parts.
- Production deployment tooling: `scripts/make-bundle` and `scripts/push-to-nas`
  (Mac), `scripts/nas-deploy` (backup → build `sklad:<tag>` → swap → health
  check) and `scripts/sklad-stack` (`preflight`, `backup` with the Caddy CA,
  `restore-db`, `restore-ca`, `rollback`, `history`).
- `docs/DEPLOY-QNAP.md` rewritten as the live runbook: first install, cut-over
  from `equipment-log`, upgrade, rollback, scheduled and off-NAS backups,
  restore drill.
- `scripts/nas-cutover` and `docs/CUTOVER.md`: one-time switch from
  `equipment-log` — archive and stop it, import its inventory, start Sklad,
  `undo` until verified, then `finish` deletes the old container, image,
  folder, data and mDNS file.

## [2.0.1] - 2026-10-29

Build and CI fixes only; the application is unchanged from 2.0.0.

### Fixed

- **Fresh checkouts compile:** `web/dist/.gitkeep` is committed, so
  `//go:embed all:dist` no longer fails before the SPA has been built.
- **Multi-arch image:** the web build stage runs on the build platform
  (`FROM --platform=$BUILDPLATFORM`), so the arm64 image no longer dies with
  SIGILL in `npm ci` under QEMU.
- **CI:** gitleaks install (checksum file name, version check by full path),
  `xmllint` installed for the deployment-config job, and the rental e2e test
  matches the "Save selected (N)" label. All six CI jobs pass.

## [2.0.0] - 2026-10-29

**Sklad 2.0** replaces LogApp 1.x (the Python/Flask app with JSON-file storage
in this repository's earlier history) with a ground-up rewrite: Go + SQLite
backend, React SPA, HTTPS via Caddy, packaged for a QNAP NAS. See
`docs/contracts/` and `openapi/openapi.yaml` for the architecture contracts.

### Highlights of the tested 2.0 build

- **Rental workflow:** anonymous Editor mode for rentals (no login on the office
  LAN), Admin-only administration, personnel directory, shared rental buffer
  with individual or all-or-nothing bulk updates, Admin-confirmed returns to
  Feasibility (see `docs/RENTAL-WORKFLOW.md`, `docs/roles-and-functions.md`).
- **Operations:** scheduled consistent SQLite backups (`SKLAD_BACKUP_INTERVAL`),
  offline `reset-admin` recovery, legacy `import-json` tool shipped in the image,
  supported Go builder.
- **Staging on the NAS:** separate test stack at `https://sklad-test.local:8444`
  (`docker-compose.test.yml`, `scripts/test-stack`, `scripts/make-test-bundle`,
  `scripts/push-test-to-nas`, `scripts/nas-replace`, `docs/DEPLOY-TEST.md`).
- **iPhone scanning:** fixed the ZXing fallback (camera frames were passed in
  the wrong pixel format, so iOS Safari never decoded), decode only the visible
  video region, 1080p capture, continuous focus, 1×/2×/3× zoom and torch
  controls, aiming line, and a "Scan from photo" mode using the native camera.
- **Phone layout:** swipeable navigation pills, single control row, one-line
  table actions, 16 px fields (no iOS zoom on focus), date fields that fit,
  tidier rental buffer, filters, export and pagination rows.
- **Fixes:** HTTPS by IP address (`default_sni` in the Caddyfiles),
  `CADDYFILE=./deploy/Caddyfile` in `.env.example`, `SKLAD_COOKIE_SECRET`
  documented as reserved/unused.

### Added

- **Project & OSS hygiene:** MIT `LICENSE` (© David Žitník), `NOTICE`,
  `CONTRIBUTING.md`, `SECURITY.md`, this changelog, `.env.example`,
  `.gitignore`, `.dockerignore`, and the root `go.mod` (module `sklad`).
- **Backend:** Go 1.23 + `chi` HTTP server with request-ID/structured logging
  and a consistent error envelope; `/api/v1/health` and `/api/v1/version`.
- **Storage:** SQLite via CGO-free `modernc.org/sqlite`, WAL mode, append-only
  embedded migrations, and `VACUUM INTO` + JSON snapshot backups with retention.
- **Auth & RBAC:** Argon2id password hashing, SQLite-backed sessions with
  HttpOnly/Secure/SameSite cookies, CSRF protection, login rate limiting, roles
  (`admin`/`editor`/`viewer`), first-boot admin seed with forced password change,
  and an audit log for every mutation.
- **Inventory API & UI:** items CRUD with search/filter/pagination, options
  manager (types/statuses with colours and rename cascade), CSV/JSON export, and
  optimistic concurrency via row `version` (HTTP 409 on conflict).
- **Barcode:** CODE128 label generation for Brother P-Touch E300 tape
  (6/9/12/18 mm) with print preview and SVG/PNG download; in-app camera scanning
  (`BarcodeDetector` with a ZXing fallback for iOS Safari), HID keyboard-wedge
  capture, and manual entry.
- **Scan → buffer → bulk actions:** scan many codes into a buffer, resolve and
  deduplicate against inventory, and apply status/date/note changes to all
  buffered items in a single transactional operation.
- **Notifications:** Discord webhook integration (embeds, batching, 429
  backoff) with a scheduled daily overdue report, a manual "notify now" action,
  a delivery log, and duplicate-send protection.
- **Internationalisation:** runtime language switching for **Czech, English, and
  Italian**, with CI-enforced key parity across locales.
- **Deployment:** multi-stage Dockerfile (non-root, healthcheck),
  `docker-compose.yml` for the app + Caddy, Caddy internal CA issuing
  `sklad.local` certificates (HTTP→HTTPS redirect, security headers, `/ca.crt`
  bootstrap), configurable host ports for QNAP, and Avahi mDNS advertising
  `_https._tcp`.
- **Docs:** architecture, schema, barcode, and configuration contracts, plus
  QNAP deployment, TLS/camera trust, and label-printing runbooks.
- **Migration:** idempotent importer (`scripts/import-json`, `--dry-run`) that
  preserves all legacy `PV-###` IDs verbatim, including the `PV-049` gap.

### Changed

- Replaced the legacy JSON-file storage and in-memory editor lock with SQLite
  and optimistic concurrency.
- Replaced the global admin-credentials flow with session-based auth, RBAC, and
  an audit trail.
- Generalised the legacy "new entries" buffer into a single scan/new-entry
  buffer that supports bulk actions.

### Removed

- **Email/SMTP overdue alerts** — superseded by Discord notifications. All SMTP
  code, UI, and configuration are removed; legacy SMTP settings are ignored
  during import.

### Security

- Secrets (`.env`, databases, certificates/keys, and the `data/` volume) are
  excluded from version control and Docker build contexts.
- HTTP is redirected to HTTPS; session cookies are HttpOnly/Secure/SameSite and
  state-changing requests require a CSRF token.
- The legacy committed SMTP credential is **not** carried over and must be
  revoked by the operator; see [SECURITY.md](SECURITY.md).

## Earlier versions

- **LogApp 1.x** — Python/Flask app with JSON-file storage, an admin edit mode
  and file-lock based editing; the earlier commits of this repository.
- **Internal `equipment-log`** — the internal single-binary Go app with JSON
  file storage, a vanilla-JS UI, and SMTP email alerts that this project
  replaces. It remains available under `equipment-log/` for reference and data
  migration only; it is not maintained.
