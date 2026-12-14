# Sklad on a QNAP NAS — install, cut-over, upgrade, rollback

The operator runbook for the **live** stack (`https://sklad.local`). The test
stack that runs beside it (`https://sklad-test.local:8444`) has its own guide,
[DEPLOY-TEST.md](DEPLOY-TEST.md). Every release goes to the test stack first.

Images are built **on the NAS** from a source bundle, so the workstation needs
only `git`, `ssh`, `tar` and `rsync` — no Docker. Four scripts do the work:

| Script | Runs on | Does |
|---|---|---|
| `scripts/make-bundle` | Mac | writes `./sklad-release` (sources + deployment files + `RELEASE` tag) |
| `scripts/push-to-nas` | Mac | uploads the bundle and runs `nas-deploy` on the NAS |
| `scripts/nas-deploy` | NAS | backup → build `sklad:<tag>` → swap folders → start → wait for healthy |
| `scripts/sklad-stack` | NAS | everyday operation: `preflight`, `up`, `ps`, `logs`, `tls`, `check`, `backup`, `restore-db`, `restore-ca`, `rollback`, … |

Layout on the NAS:

| Path / name | What |
|---|---|
| `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad` | live release folder (`.env` lives here, mode 600) |
| `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad.previous` | the release before the last deployment (for `rollback`) |
| `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/.sklad-deploy-history` | one line per deploy/rollback: tag, commit, backup folder |
| `/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/` | backups made by `sklad-stack backup` (database + CA + `.env` + Caddyfile); the newest 30 are kept |
| `/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/pre-restore-<time>/` | the live database `restore-db` replaced; never rotated, delete by hand |
| image `sklad:<tag>` | one image per release; the previous one stays for rollback |
| volumes `sklad_sklad_data`, `sklad_caddy_data`, `sklad_caddy_config` | database + in-volume backups, Caddy CA. Never deleted by the scripts |
| containers `sklad-app`, `sklad-caddy` | the running stack |

Never run plain `docker compose up --build` in the live folder: it would build
over the current image tag and lose the rollback point. Use the scripts.

The two routine operator flows:

- **A — upgrade the live stack, keeping the live database and CA:**
  [§5](#5-upgrade-flow-a-new-release-live-database-and-ca-unchanged)
  (`make-bundle` → `push-to-nas` → `sklad-stack tls`).
- **B — wipe the test stack to an empty database, build the stock there as
  `pekat`, then make it the live database:** [FRESH-START.md](FRESH-START.md)
  (`push-test-to-nas` without `--keep-data` → edit `.env.test` → `test-stack
  up` → … → `test-stack export` → `sklad-stack restore-db`). Do A first when
  the live stack runs an image older than 2.0.12.

## 1. Prepare

Confirm the NAS architecture (`uname -m` → `x86_64` = linux/amd64), memory, free
disk (a build needs ~2 GB temporarily) and which ports are taken. On QNAP,
Compose is the standalone `docker-compose` (not the `docker compose` plugin)
and is not on the SSH `PATH`; in every NAS shell:

```sh
export PATH=/share/CACHEDEV1_DATA/.qpkg/container-station/bin:/share/CACHEDEV1_DATA/.qpkg/container-station/usr/local/lib/docker/cli-plugins:$PATH
```

(The scripts set this themselves.)

**Only shared folders survive a reboot.** On QNAP, `/share` itself is a small
RAM disk that is rebuilt at every boot; the shared folders under it are links
into `/share/CACHEDEV1_DATA/<share>`. Anything created directly in `/share` —
for example `/share/Container/sklad` or `/share/Backup` — is wiped by the next
reboot. Keep the release folder and the backups inside a shared folder (here
`Feasibility_NAS`); `nas-deploy` and `sklad-stack backup` refuse RAM-disk paths.
`df -P <path>` shows `tmpfs` for a RAM-disk path.

Choose a stable LAN IP and host name. Keep
access on the office LAN/VPN: anyone who can reach the app can make the
permitted rental updates without login.

## 2. First install

From the Mac, on a clean, committed checkout of the release (tag it first, e.g.
`v2.0.12`; `make-bundle` refuses uncommitted changes):

```sh
./scripts/make-bundle                         # writes ./sklad-release, tag from git describe
./scripts/push-to-nas David_Zitnik@<nas-ip>   # uploads to /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
```

With no `.env` on the NAS yet, the push only copies the files and prints the next
steps. On the NAS:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
cp .env.example .env && chmod 600 .env
vi .env
```

Set at least:

- `SKLAD_ADMIN_USERNAME` — the Admin account name; on the live NAS this is
  **`pekat`**. Always set it, also when you rebuild a lost `.env`: without it the
  server falls back to `admin`, seeds a second Admin with that name, and only
  `SKLAD_ADMIN_USERNAME` may sign in — so `pekat` is locked out (and
  `sklad-stack restore-db` refuses a database without that account).
- `SKLAD_ADMIN_PASSWORD` — temporary, **12+ characters**; the server refuses to
  seed the Admin with anything shorter or with an example value. You change it
  on first login. Changing `.env` later never resets an existing account.
- `SKLAD_LAN_IP` — the NAS address (certificate SAN and `default_sni`).
  **Required**: browsers send no SNI for `https://<nas-ip>`, and without it
  compose falls back to `127.0.0.1` and that handshake fails ("tlsv1 alert
  internal error") — VPN users, who use the IP, are locked out. `nas-deploy`
  refuses to upgrade while it is empty.
- `SKLAD_HOST` / `SKLAD_HOST_ALT` — the names devices will use (default
  `sklad.local` / `sklad`).
- `SKLAD_IMAGE_TAG` — the tag the push printed (e.g. `2.0.12`).
- `SKLAD_HSTS_MAX_AGE=0` until every device trusts the CA (also the default
  when the key is missing).
- Ports: `80`/`443` by default. If QTS itself owns 443, use for example
  `SKLAD_HTTP_PORT=8180`, `SKLAD_HTTPS_PORT=8443`, `SKLAD_PUBLIC_PORT=:8443`, and
  set `<port>8443</port>` in `deploy/avahi/sklad.service`.
- `SKLAD_TZ=Europe/Prague`, `SKLAD_BACKUP_INTERVAL=24h` (defaults).

`SKLAD_COOKIE_SECRET` is reserved and unused (sessions are server-side).

Build the image once (10–30 min; the legacy app keeps running meanwhile) and
check the setup:

```sh
./scripts/sklad-stack build                     # tags sklad:$SKLAD_IMAGE_TAG from .env
./scripts/sklad-stack preflight
```

`preflight` checks the password length, LAN IP, that `sklad:<tag>` exists, and
who owns the HTTP/HTTPS ports. While `equipment-log` still runs it reports port
80 as taken — expected until the cut-over (§4). Do **not** start the live stack
before the cut-over unless it uses ports the legacy app does not hold.

The volume names are pinned in `docker-compose.yml` (project `sklad`), so the
folder can be renamed or moved without losing data or the CA. For a bind-mounted
data directory instead of the named volume, give the app user write permission
(UID/GID 10001 by default; `SKLAD_UID`/`SKLAD_GID` at build time).

## 3. Initial data

Startup migrates the database, seeds the Admin if missing, and starts scheduled
backups and overdue notifications. The landing page is Inventory in anonymous
Editor mode; Admin signs in with the bootstrap credentials and must change the
password (which also signs out any other Admin session).

Fresh databases seed only the Customer and Feasibility statuses. Before handover:

1. Configure equipment types and the other rental statuses in Manage options, or
   import them with the inventory. Keep the exact Feasibility name.
2. Add office personnel; Customer remains a permanent choice.
3. Reconcile existing rentals that have no personnel reference. Their next
   non-Feasibility update requires one. Do not mark items returned just to
   satisfy validation.
4. Verify asset IDs, item counts and representative status/date/note values.

**Legacy import.** `import-json` reads `inventory.json` and `options.json` and is
idempotent: rows that already exist (same asset tag / option value) are
skipped, never updated. So rehearse on the **test stack**, and import into the
live database exactly once, during the cut-over (§4), from a final copy of the
legacy data. Rehearsal on the NAS:

```sh
legacy=$(docker inspect equipment-log -f '{{range .Mounts}}{{.Source}}{{end}}')
mkdir -p /share/CACHEDEV1_DATA/Feasibility_NAS/Container/legacy-copy && cp -a "$legacy"/. /share/CACHEDEV1_DATA/Feasibility_NAS/Container/legacy-copy/
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test
./scripts/test-stack compose stop test-app
./scripts/test-stack compose run --rm --no-deps --entrypoint import-json \
  -v /share/CACHEDEV1_DATA/Feasibility_NAS/Container/legacy-copy:/legacy:ro test-app --source /legacy --dry-run
./scripts/test-stack compose run --rm --no-deps --entrypoint import-json \
  -v /share/CACHEDEV1_DATA/Feasibility_NAS/Container/legacy-copy:/legacy:ro test-app --source /legacy
./scripts/test-stack compose start test-app
```

Check the counts it prints (81 items expected, IDs `PV-###`, `PV-049` missing in
the source), then the items, types and statuses in the UI. `--pre-snapshot`
(on by default) backs up the target database after opening it; it does not
replace a backup taken before the import.

## 4. Cut-over from `equipment-log`

Follow **[CUTOVER.md](CUTOVER.md)**: the step-by-step go-live checklist. It is
driven by `scripts/nas-cutover`, which runs from the live folder:

| Command | Does |
|---|---|
| `nas-cutover status` | shows the legacy container, folder, data (item count), mDNS file; changes nothing |
| `nas-cutover go` | stops `equipment-log` (kept), archives it to `/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad`, exports `inventory.json`/`options.json`, import dry run → confirm → import, `preflight`, starts Sklad, first backup |
| `nas-cutover undo` | before `finish`: stops Sklad (data kept) and starts `equipment-log` again |
| `nas-cutover finish` | deletes the legacy container, image, folder (with its data), installed `logapp.service` (replaced by `sklad.service`) and the exported copies; keeps the archive |

Today `equipment-log` publishes ports **80** and **8787** (`http://sklad.local`,
`http://sklad.local:8787`). Afterwards Sklad answers `https://sklad.local`, port
80 redirects to HTTPS, and **port 8787 stops answering** — tell users the new
address. `import-json` never updates existing rows, so the live import happens
once, inside `go`; rehearse on the test stack (§3) beforehand.

## 5. Upgrade (flow A: new release, live database and CA unchanged)

The normal release path. The live database (`sklad_sklad_data`) and the Caddy
CA (`sklad_caddy_data`) stay as they are; only the image and the release
folder change.

1. Tag the release in git, let CI go green and try it on the test stack
   ([DEPLOY-TEST.md](DEPLOY-TEST.md): `./scripts/make-test-bundle && ./scripts/push-test-to-nas David_Zitnik@<nas-ip> --keep-data`).
2. On the Mac, from that tag:

   ```sh
   git checkout v<tag>                           # clean checkout; make-bundle refuses local changes
   ./scripts/make-bundle
   ./scripts/push-to-nas David_Zitnik@<nas-ip>
   ```

3. On the NAS, afterwards:

   ```sh
   cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
   ./scripts/sklad-stack ps        # both healthy
   ./scripts/sklad-stack tls       # HTTPS by IP and by name: all OK
   ./scripts/sklad-stack history   # the deploy line with its backup folder
   ```

   Then open `https://<nas-ip>:8443` and `https://sklad.local:8443`, sign in as
   `pekat` and check one item.

`nas-deploy` does, on the NAS:

0. **checks, before anything changes** (a failure stops with nothing changed):
   - `.env` has a non-empty `SKLAD_LAN_IP`;
   - `sklad-app` keeps `/data` in volume `sklad_sklad_data` (else it stops:
     the release would start on another database);
   - `sklad-caddy` keeps its CA in volume `sklad_caddy_data`. If not (e.g. a
     container recreated by hand on another volume) it stops and explains: a
     different CA volume means every device has to trust a new CA. Only when
     that is understood, push again with `--accept-ca-change`;
   - a `sklad-app` / `sklad-caddy` that does not belong to compose project
     `sklad` (recreated by hand) but uses the right volume is removed just
     before the start, so compose can recreate it;
   - pulls the Caddy image named in `docker-compose.yml` (a pull failure stops
     here rather than after the folder switch);
1. backs up the running database and CA to
   `/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/`, with the
   **installed** `.env` and Caddyfile — if that fails, nothing changes;
2. builds `sklad:<tag>` while the old release keeps serving — a failed build
   changes nothing;
3. moves `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad` to
   `sklad.previous`, puts the new release in place with the live `.env` and
   `deploy/certs/*`, sets `SKLAD_IMAGE_TAG=<tag>` in `.env` and appends a line
   to `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/.sklad-deploy-history`;
4. recreates the containers and waits up to 3 minutes for both to be healthy;
   then runs `sklad-stack prune`: removes `sklad:*` images except the current
   one, the one `rollback` would start (`sklad.previous/.env`), `sklad:test`,
   images used by a container and the 3 newest others (`SKLAD_KEEP_IMAGES`),
   then dangling images built from the Sklad Dockerfile (label `sklad=1`; other
   apps' images are left alone) and build cache older than 7 days. Nothing is
   pruned when the new release is not healthy;
5. probes HTTPS from the NAS itself (`sklad-stack tls`: by IP without SNI, and
   by `SKLAD_HOST` / `SKLAD_HOST_ALT`) and prints a loud warning with the
   `docker inspect` / `docker logs` commands when one fails. It does not roll
   back for that; see [Verifying HTTPS by IP](#verifying-https-by-ip).

Downtime is the container restart (seconds). The first start of a new release
may run database migrations; after that an older image refuses the database
(see §6). The same tag is never built twice (`--rebuild` overrides, at the cost
of that rollback point). `./scripts/sklad-stack images` lists what is kept;
`./scripts/sklad-stack prune` can also be run by hand. `push-to-nas` passes
`--no-start`, `--rebuild` and `--accept-ca-change` on to `nas-deploy`.

## 6. Rollback

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
./scripts/sklad-stack rollback
```

swaps `sklad.previous` back in (with its `.env`), starts the previous image and
waits for health. The rolled-back folder is kept as `sklad.rolledback-<time>`.

If the new release migrated the database, the old image refuses to start with
*"database has migrations this release does not know … written by a newer Sklad
version"*. Then restore the backup `nas-deploy` took just before the upgrade
(the `backup=` field in `./scripts/sklad-stack history`):

```sh
./scripts/sklad-stack restore-db /share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/sklad.db
```

Rentals recorded between the upgrade and the restore are lost; note them before
restoring. `restore-db` checks the file first (see §8), backs up the current
database to `Backup/sklad/pre-restore-<time>/`, stops the app, keeps the
current files in the volume under `/data/pre-restore-<time>/`, writes the
backup and starts the app again; if it does not come up healthy, the previous
files are put back automatically. The check runs `sklad inspect-db` from the
newest loaded image that has it (2.0.12+), so it also works after a rollback
to an older image.

**Manual rollback** (no `sklad.previous`, e.g. a second rollback in a row): set
`SKLAD_IMAGE_TAG` in `.env` to a tag listed by `./scripts/sklad-stack images`
and run `./scripts/sklad-stack up`; restore the matching backup if the schema
differs.

## 7. HTTPS, cameras and labels

Follow [TLS-CAMERA.md](TLS-CAMERA.md) to install and trust Caddy's root CA on
the devices. Download it from `/ca.crt` on the HTTPS origin and verify the
fingerprint with a trusted administrator before installing it. Clicking through
a certificate warning does not enable the camera. Once every device trusts the
CA, raise `SKLAD_HSTS_MAX_AGE` (e.g. `31536000`) and run
`./scripts/sklad-stack up`.

Caddy's health check requests `/api/v1/health` through its own HTTPS listener
(skipping trust verification); check trusted access from a client with
`curl --cacert sklad-root-ca.crt https://HOST:PORT/api/v1/health`. The CA lives
in the `sklad_caddy_data` volume: losing it means every device has to trust a
new CA, so it is part of every `sklad-stack backup`.

### Verifying HTTPS by IP

Browsers send no SNI for `https://<nas-ip>`, so Caddy answers those with
`default_sni {$SKLAD_LAN_IP}`. If `SKLAD_LAN_IP` is empty (compose then uses
`127.0.0.1`) or `sklad-caddy` was created without the `.env` values (e.g. by
hand), the name works but the IP fails with `tlsv1 alert internal error` —
which locks out VPN users. Check from the NAS:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
./scripts/sklad-stack tls
```

It requests `/api/v1/health` at `https://<SKLAD_LAN_IP>:<SKLAD_HTTPS_PORT>`
(no SNI) and at `https://sklad.local` / `https://sklad` pinned to that IP,
using `curl`, else `openssl s_client` (handshake only), else busybox `wget`
in the Caddy image. `nas-deploy` runs it after every upgrade and
`sklad-stack check` every 5 minutes. By hand, from the NAS or a Mac:

```sh
curl -sk https://10.77.10.2:8443/api/v1/health                                        # by IP, no SNI
curl -sk --resolve sklad.local:8443:10.77.10.2 https://sklad.local:8443/api/v1/health # by name
openssl s_client -connect 10.77.10.2:8443 </dev/null 2>&1 | grep -E 'subject=|alert|Verify'
openssl s_client -connect 10.77.10.2:8443 </dev/null 2>/dev/null | openssl x509 -noout -ext subjectAltName
```

The certificate must list `IP Address:10.77.10.2` (and `sklad.local`,
`sklad`). If the IP fails:

1. `grep '^SKLAD_LAN_IP=' .env` — set it to the NAS address if empty.
2. What the running container really got, and which CA volume it uses:

   ```sh
   docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' sklad-caddy | grep SKLAD_
   docker inspect -f '{{range .Mounts}}{{println .Destination .Type .Name .Source}}{{end}}' sklad-caddy
   docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' sklad-caddy
   docker logs --tail 50 sklad-caddy
   ```

   Expect `SKLAD_LAN_IP=<nas-ip>`, `/data volume sklad_caddy_data`, project
   `sklad`, and no certificate errors in the log.
3. Recreate Caddy from `.env` with `./scripts/sklad-stack up` (it keeps the
   CA). A container from another compose project has to go first:
   `docker rm -f sklad-caddy && ./scripts/sklad-stack up` — only if `/data` is
   `sklad_caddy_data`; otherwise devices would have to trust a new CA (see §5
   step 0). Then `./scripts/sklad-stack tls` again.

PT-E300 labels are made on the printer keyboard, not uploaded. Follow
[LABELS.md](LABELS.md): CODE128 with the exact asset ID, scan before attaching.
Test phone cameras, a USB/HID scanner if used, and long/short IDs.

## 8. Backups and restore

**Automatic, inside the data volume.** The server writes a consistent SQLite
copy (`VACUUM INTO`) at startup and every `SKLAD_BACKUP_INTERVAL`, keeps the
newest 50 in `/data/backups` (mode 0600) and retries failures after a minute.
Watch the logs for `database backup completed` / `database backup failed`.
These copies sit on the same disk as the database: they cover mistakes, not NAS
failure.

**Daily copy out of the volume, including the CA and the configuration.**
`sklad-stack backup` writes
`/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/{sklad.db, caddy-pki.tar.gz, .env, Caddyfile, INFO}`
(mode 600, newest 30 kept; `SKLAD_BACKUP_KEEP` changes that). `.env` holds the
seed password and the alert webhook: treat the folder as secret.

**Schedule it (and the health check)** once, as an administrator (`sudo`, or
signed in as `admin`), in QNAP's persistent crontab `/etc/config/crontab`:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
sudo ./scripts/sklad-stack schedule      # sudo ./scripts/sklad-stack unschedule removes it
```

This adds two lines tagged `# sklad-stack schedule` (re-running replaces them;
re-run it after upgrading from 2.0.11, whose check line lacks the backup
folder), runs `crontab /etc/config/crontab` and restarts crond:

- 02:30 daily: `sklad-stack backup` → log in `Backup/sklad/backup.log`;
- every 5 minutes: `sklad-stack check --quiet <backup folder>` →
  `Backup/sklad/check.log`.

`check` exits non-zero when `sklad-app` or `sklad-caddy` is not running or not
healthy, when HTTPS by IP or by name fails (`sklad-stack tls`), when the data
disk has less than 1 GB free (`SKLAD_MIN_FREE_MB`), or when the newest
time-named backup folder is older than 36 hours
(`SKLAD_BACKUP_MAX_AGE_HOURS`; also when there is none). With
`SKLAD_ALERT_WEBHOOK_URL=<Discord webhook>` in `.env` it posts one message when
a problem is seen by **two checks in a row** (so a deploy or container
recreate does not alert) and one when it is over (state in
`Container/.sklad-check-failing` and `Container/.sklad-alert-state`); without
it, it only logs. Docker calls are cut off after 30 s where `timeout` exists,
and a lock (`Container/.sklad-check.lock`, stale after 10 minutes) makes a run
skip while another one is still busy. `check.log` and `backup.log` are
rotated at 1 MB (one `.1` kept). `SKLAD_MIN_FREE_MB` and
`SKLAD_BACKUP_MAX_AGE_HOURS` are read from the environment, not from `.env`.
Run `./scripts/sklad-stack check` by hand to see the current status. A
deliberate `sklad-stack down` lasting over 5 minutes also triggers the alert.
Confirm after the next reboot that the lines are still in
`/etc/config/crontab` and that `backup.log` grows.

**Off the NAS.** Point a Hybrid Backup Sync 3 job (or rsync to another machine)
at `/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad`, daily, after 02:30, with alerts on failure; check
`backup.log` and the newest folder date weekly. The backups contain every table
— accounts, personnel, audit log — the CA private key and `.env`: store them
as sensitive data.

On demand (before risky changes): `./scripts/sklad-stack backup`.

**Restore** a database or CA on the live stack:

```sh
./scripts/sklad-stack restore-db /share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/sklad.db
./scripts/sklad-stack restore-ca /share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/caddy-pki.tar.gz
```

Both ask for confirmation, keep the replaced files and wait for health.

`restore-db` first runs `sklad inspect-db` on a private copy of the file
(read-only, no migration; from the current image, or the newest loaded image
that has it — 2.0.12+) and refuses when:

- the file is not a readable Sklad database;
- `SKLAD_ADMIN_USERNAME` (`pekat`) is not among its **active Admin** accounts
  (an exact name match; `SKLAD_SKIP_ADMIN_CHECK=1` overrides when you are
  sure);
- its schema version is newer than the running release supports (deploy that
  release first).

The confirmation shows the item count, schema version and admins of both
databases. It then backs up the live database (with CA, `.env`, Caddyfile) to
`Backup/sklad/pre-restore-<time>/` — that folder is never rotated — and keeps
the old files in the volume under `/data/pre-restore-<time>/`. If copying the
file or the following health check fails, it puts the old files back, starts
the app again and stops with an error: the live data is never left missing.
After a successful restore it takes a normal backup right away.
`SKLAD_SKIP_DB_CHECK=1` skips the inspection altogether (no image with
`inspect-db` loaded).

A lost **`.env` or Caddyfile** (e.g. a new release folder after a disk
problem): copy them back from the newest backup before `sklad-stack up`, and
check that `SKLAD_ADMIN_USERNAME` is still `pekat`:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
cp /share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/.env .env && chmod 600 .env
grep '^SKLAD_ADMIN_USERNAME=' .env
```

Every release folder ships `deploy/Caddyfile`; the backed-up `Caddyfile` (the
file `CADDYFILE` pointed to, see `INFO`) only matters if it was edited on the
NAS — then copy it back over that path.

Use a backup from the same or an older release than the running image (a newer
schema is refused — run that release instead). Restored session rows come back
too; for a security recovery, follow §9 to revoke them.

**Restore drill** (before go-live, then yearly) on the test stack, so the live
service is untouched. It **overwrites the test database**: never run it while
you are building up the stock on the test stack ([FRESH-START.md](FRESH-START.md));
`./scripts/test-stack export` first if the test data matters.

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test
./scripts/test-stack compose stop test-app
docker run --rm -i --entrypoint sh -v sklad_test_data:/data sklad:test \
  -c 'rm -f /data/sklad.db-wal /data/sklad.db-shm && cat > /data/sklad.db' \
  < /share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad/<time>/sklad.db
./scripts/test-stack compose start test-app
```

Then check health, Admin login, counts, personnel references, options, one
rental update and persistence after a restart. Disable Discord alerts on the
test stack first. Record the backup date, release and result. `test-stack
reset` returns the test stack to an empty database afterwards.

## 9. Recover a forgotten Admin password without losing inventory

A local operator command, not a public reset endpoint. It targets only
`SKLAD_ADMIN_USERNAME` with role Admin; it will not create a missing account or
elevate an Editor. The password goes in through stdin, never as an argument.

QNAP's SSH shell is busybox `ash` (no `read -s`, no `stty`, no `PIPESTATUS`),
so the password is **visible while you type it**: make sure nobody watches and
clear the screen afterwards. Run it in three steps — a pasted block that
contains `read` swallows its next line as the password:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
./scripts/sklad-stack compose stop app
```

Then type this line on its own, press Enter, and type the temporary password
(12–1024 bytes) followed by Enter:

```sh
read -r recovery_password
```

Then paste:

```sh
if printf '%s\n' "$recovery_password" | ./scripts/sklad-stack compose run --rm --no-deps -T app reset-admin --password-stdin; then
  unset recovery_password; clear; ./scripts/sklad-stack up
else
  unset recovery_password; echo 'Recovery failed; inspect the error before restarting.'
fi
```

(The `if` tests the last command of the pipe, `reset-admin`, which works in
any POSIX shell. Where `bash` is available, `read -r -s -p 'Password: '
recovery_password` hides the input instead.)

It requires an existing database, takes a backup first (failure aborts),
updates and reactivates the Admin, revokes its sessions and writes an audit
event without the password. Sign in with the temporary password and change it.
Keep the pre-recovery snapshot private. Never delete the database to reset a
password.

## 10. Optional Discord configuration

Admin → Settings: webhook, automatic alerts, local check hour and days ahead. A
test message or manual overdue run works while automatic alerts are disabled.
Verify delivery, timezone and duplicate suppression. Feasibility items must
never be included, even with a past return date. Test the loan → physical
return confirmation → overdue check sequence.

**Rental changes** ("Post rental changes", needs "Enabled"): every save that
starts or changes a rental posts one message to the same webhook — a status
other than Feasibility, or edited dates, note or renter on a rented item. It
shows the asset ID, name, old → new status, renter, dates, note and who saved
it (an Admin username, or "Editor" for the anonymous rental mode). A bulk save
is one message. Returns (→ Feasibility) and edits of the item record itself are
not posted. Delivery happens in the background, so Discord being slow or down
never blocks a rental; failures appear in the delivery log (trigger
`rental`).

## 11. Acceptance checklist (test stack, then live)

- [ ] Image built on the NAS for its architecture; both containers healthy.
- [ ] `./scripts/sklad-stack tls` OK: HTTPS by IP (VPN users) and by name.
- [ ] Legacy import rehearsed: counts, IDs, types/statuses; personnel added.
- [ ] Admin bootstrap, forced password change and offline recovery (§9) tested.
- [ ] Anonymous rental updates work; identity/options/personnel changes are rejected.
- [ ] Individual/bulk Customer notes and required renters enforced.
- [ ] Only Admin returns items to Feasibility; returned devices are excluded from overdue reports.
- [ ] Concurrent edits produce a conflict, not lost updates.
- [ ] Phone cameras/scanner and PT-E300 labels work over trusted HTTPS.
- [ ] `sklad-stack backup` scheduled, off-NAS copy running, restore drill (§8) done.
- [ ] Upgrade and `rollback` rehearsed once on the live folder before users depend on it.
- [ ] NAS reboot keeps data, CA, name resolution and restarts both containers.
- [ ] Discord test/report checked with approved recipients (if used).
- [ ] Only LAN/VPN clients reach the ports.

Local automated checks do not replace these on-device tests.
