# Test stack on the NAS — `https://sklad-test.local:8444`

A second, fully separate Sklad on the same QNAP for looking over a build before
it replaces the live `https://sklad.local`. It starts with an **empty
database** (only the first-boot admin) and shares nothing with the live stack:

| | Live | Test |
|---|---|---|
| Address | `https://sklad.local` (port 443, or 8443) | `https://sklad-test.local:8444` |
| Compose file / project | `docker-compose.yml` / `sklad` | `docker-compose.test.yml` / `sklad-test` |
| Containers | `sklad-app`, `sklad-caddy` | `sklad-test-app`, `sklad-test-caddy` |
| Image | `sklad:${SKLAD_IMAGE_TAG:-local}` | `sklad:test` |
| Volumes | `sklad_sklad_data`, `sklad_caddy_*` | `sklad_test_data`, `sklad_test_caddy_*` |
| Config | `.env` | `.env.test` |
| Root CA | Sklad Local Authority | Sklad **TEST** Local Authority |
| Cookies | `sklad_session`, `sklad_csrf` | `sklad_test_session`, `sklad_test_csrf` |

Always use `./scripts/test-stack` (or the push script), never plain
`docker compose`, for the test stack: the wrapper pins the project name, compose file and `.env.test`, and
refuses ports the live stack uses. A plain `docker compose up` in the folder
starts/rebuilds the **live** stack.

## 1. Install or replace it from your Mac

```sh
cd /Users/v4rdr/MUNINN/work/sklad_revised
./scripts/make-test-bundle                                   # writes ./sklad-test
./scripts/push-test-to-nas David_Zitnik@<nas-ip> --keep-data # code update, test data kept
./scripts/push-test-to-nas David_Zitnik@<nas-ip>             # WIPE: empty test database
```

`push-test-to-nas` uploads the bundle, then on the NAS (`scripts/nas-replace`):

1. **without `--keep-data` only:** saves the current test database to
   `/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad-test/pre-wipe-<time>/sklad.db`
   (a snapshot by the running test app, else a copy of the stopped volume). If
   that fails it stops and deletes nothing; `--force-wipe` deletes without a
   copy;
2. removes the test stack that is currently running: containers
   `sklad-test-app`/`sklad-test-caddy`, image `sklad:test`, network
   `sklad_test` and — without `--keep-data` — the volumes `sklad_test_*` (test
   database and test CA). A volume that cannot be removed stops the script
   before any file is replaced;
3. replaces `/share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test` with
   the new files, keeping your `.env.test`;
4. **with `--keep-data`:** builds and starts the new version
   (`./scripts/test-stack up`; `--no-start` skips that). **After a wipe it does
   not start** and prints the next steps: the next start creates an empty
   database and seeds its Admin from `.env.test`, so check that first (§2).

Nothing outside the `sklad-test` / `sklad_test` names is touched; the live
stack keeps running. `--target DIR` uses another folder (its name must be
exactly `sklad-test`).

## 2. Configure, then start (first install and after every wipe)

```sh
export PATH=/share/CACHEDEV1_DATA/.qpkg/container-station/bin:/share/CACHEDEV1_DATA/.qpkg/container-station/usr/local/lib/docker/cli-plugins:$PATH
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test
cp .env.test.example .env.test && chmod 600 .env.test   # first install only
vi .env.test
./scripts/test-stack up       # builds sklad:test (10–30 min the first time)
./scripts/test-stack ps       # both containers healthy
```

In `.env.test`:

| Key | Value |
|---|---|
| `SKLAD_TEST_LAN_IP` | `<nas-ip>` |
| `SKLAD_ADMIN_USERNAME` | `pekat` — the **live** Admin's name (the example's default) |
| `SKLAD_ADMIN_PASSWORD` | a test password, 12+ characters (changed on first login) |

The Admin name matters because a test database may later become the live one
([FRESH-START.md](FRESH-START.md)): `sklad-stack restore-db` refuses a
database without the live Admin. So `test-stack up` on an empty test volume
refuses an `SKLAD_ADMIN_USERNAME` that differs from the live `.env`'s
(`SKLAD_TEST_ALLOW_OTHER_ADMIN=1 ./scripts/test-stack up` for a test database
that will never be promoted). An existing test database keeps the accounts it
has; changing `.env.test` later does not rename them.

## 3. Open it

`https://<nas-ip>:8444` (accept the certificate warning until the test CA is
trusted). The landing page is Inventory in anonymous Editor mode; sign in as
`pekat` (the `SKLAD_ADMIN_USERNAME` of `.env.test`) with the `.env.test`
password for administration and change it when asked. A fresh database seeds
only the Customer and Feasibility statuses: add the equipment types and other
statuses in Manage options before testing rentals (see
[DEPLOY-QNAP.md](DEPLOY-QNAP.md) §3).

## 4. Make `sklad-test.local` resolve (optional)

The live name is the NAS's own mDNS host name; a second name needs its own
address record. Pick one:

- **Avahi on the NAS:** add `<nas-ip>  sklad-test.local` to `/etc/avahi/hosts`,
  copy `deploy/avahi/sklad-test.service` to `/etc/avahi/services/`, restart
  Avahi.
- **Router DNS:** add a host entry `sklad-test.local → <nas-ip>`.
- **No name at all:** use `https://<nas-ip>:8444`.

## 5. Trust the test CA (per device)

The test stack has its own root CA, so each device that should use the camera
on the test site must trust it once — same steps as in
[TLS-CAMERA.md](TLS-CAMERA.md), but download from
`https://sklad-test.local:8444/ca.crt` (file `sklad-test-root-ca.crt`, shown as
"Sklad TEST Local Root CA"). Remove it from the devices when the test stack is
retired.

## 6. Day-to-day

```sh
./scripts/test-stack up        # after pulling new code: rebuild + restart
./scripts/test-stack restart
./scripts/test-stack down      # stop; data and CA kept for next time
./scripts/test-stack reset     # stop and DELETE test data + test CA (asks first)
```

`reset` gives you a clean empty database again (without a copy; a push
without `--keep-data` saves one first). It only removes the `sklad_test_*`
volumes; the live data is never touched. Check `.env.test` (§2) before the
next `up`.

To build up the stock on the test copy and then make that database the live
one, follow [FRESH-START.md](FRESH-START.md) (`./scripts/test-stack export`
here, `./scripts/sklad-stack restore-db` on the live stack).

## 7. Retiring the test stack

```sh
./scripts/test-stack reset
docker image rm sklad:test
```

Then remove the `/etc/avahi/hosts` line, `/etc/avahi/services/sklad-test.service`
(or the router entry) and the test root CA from your devices.
