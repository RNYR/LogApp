# Fresh start: set up the stock on the test stack, then make it live

Use this to rebuild the inventory from scratch without disturbing the live app:

1. a **test copy** of Sklad runs beside the live one with an **empty database**
   (`https://<nas-ip>:8444`);
2. you configure types, statuses, personnel and items there, at your own pace;
3. when it is ready, the test database **replaces** the live one in one step.

This is flow B of [DEPLOY-QNAP.md](DEPLOY-QNAP.md); routine upgrades that keep
the live data are flow A (DEPLOY-QNAP §5).

Until step 3 the live app (`https://<nas-ip>:8443`) keeps working as usual.
Paths below are for the `Feasibility_NAS` share; `<nas-ip>` = the NAS address,
`<user>` = your SSH account.

**Before you start:** the live stack must run **2.0.12 or later** —
`restore-db` checks the test database with `sklad inspect-db`, which older
images lack. Upgrade it first if needed
([DEPLOY-QNAP.md §5](DEPLOY-QNAP.md#5-upgrade-flow-a-new-release-live-database-and-ca-unchanged)).
The live CA is never touched by this flow.

## 1. Build the empty test copy

On the Mac, from the release tag the live stack runs (`git checkout v<version>`):

```sh
./scripts/make-test-bundle
./scripts/push-test-to-nas <user>@<nas-ip>        # no --keep-data: wipe
```

Without `--keep-data` the push **wipes the test database** — that is what
makes it empty. It first saves the old one to
`Feasibility_NAS/Backup/sklad-test/pre-wipe-<time>/sklad.db` (and stops if it
cannot), and it does **not start** the test stack, so the new Admin is seeded
only after you have checked the configuration. The live stack is never
touched. On the NAS:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test
cp .env.test.example .env.test && chmod 600 .env.test   # only if there is no .env.test yet
vi .env.test
```

Set:

| Key | Value |
|---|---|
| `SKLAD_TEST_LAN_IP` | `<nas-ip>` |
| `SKLAD_ADMIN_USERNAME` | `pekat` — **the same username as the live Admin** (see below) |
| `SKLAD_ADMIN_PASSWORD` | temporary, 12+ characters; changed on first login |

The username matters: only the account named in the live `.env`
(`SKLAD_ADMIN_USERNAME`) can sign in to the live app, and after step 3 the
live app uses the accounts from this test database. `restore-db` refuses a
database in which that name is not an active Admin, and `test-stack up`
refuses to seed a new test database under another name.

Build and start (10–30 minutes the first time):

```sh
./scripts/test-stack up
./scripts/test-stack ps          # both containers healthy
```

## 2. Configure the stock

Open `https://<nas-ip>:8444` (accept the certificate warning, or trust the
test CA from `/ca.crt` on devices that need the camera). Sign in as `pekat`
with the `.env.test` password and set your real password — **this becomes
the live Admin password after step 3**.

- **Manage options:** equipment types and statuses (Customer and Feasibility
  exist already).
- **Personnel:** the people who rent equipment.
- **Inventory → + Add new entry:** the items. Leave the ID empty for the next
  free number, or type the ID that is already on an item's label (e.g. `PV-017`)
  so existing labels stay valid.
- **Settings:** leave Discord **off** here, so the test copy never posts. Set
  it up on the live app after step 3.

Scanning works on the test copy as well (Scan page, manual entry, photos).

While you build up the stock, do **not** push the test stack without
`--keep-data`, run `./scripts/test-stack reset`, or run the restore drill
(DEPLOY-QNAP §8): each replaces the test database. Code updates during this
phase: `./scripts/push-test-to-nas <user>@<nas-ip> --keep-data`.

## 3. Replace the live data

Pick a quiet moment: rentals recorded on the **live** app from now until the
switch are lost (the old data stays in the backup).

On the NAS, export the test database:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test
./scripts/test-stack export
```

It shows the item count and active admins (and warns if `pekat` is not one of
them) and prints the file, e.g.
`/share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad-test/20261120T140000Z/sklad.db`.
Load it into the live app:

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad
./scripts/sklad-stack restore-db /share/CACHEDEV1_DATA/Feasibility_NAS/Backup/sklad-test/<time>/sklad.db
```

`restore-db`:

1. inspects the file read-only: it must be a Sklad database, `pekat` must be
   an active Admin in it, and its schema must not be newer than the live
   release supports — otherwise it stops and changes nothing;
2. shows both databases (items, schema, admins) and asks you to type `restore`;
3. **backs up the current live database** to
   `Feasibility_NAS/Backup/sklad/pre-restore-<time>/` (never rotated away);
4. swaps the database, restarts the app and waits until it is healthy — if
   it does not become healthy, it puts the old database back and stops;
5. takes a normal backup of the new live data
   (`Feasibility_NAS/Backup/sklad/<time>/`).

Then on `https://<nas-ip>:8443`:

- [ ] sign in as `pekat` with the Admin password you set on the test copy;
- [ ] items, types, statuses and personnel are what you prepared;
- [ ] **Settings:** enter the Discord webhook again and tick "Enabled" and
      "Post rental changes" (settings travel with the database, and the test
      copy had them off);
- [ ] record and return one rental from a phone.

## 4. Afterwards

Stop the test copy (its data stays until the next push without `--keep-data`):

```sh
cd /share/CACHEDEV1_DATA/Feasibility_NAS/Container/sklad-test
./scripts/test-stack down
```

**Going back:** the live data from before the switch is in
`Feasibility_NAS/Backup/sklad/pre-restore-<time>/sklad.db` (the folder
`restore-db` printed). `./scripts/sklad-stack restore-db <that file>` restores
it. Delete that folder by hand once you no longer need it.

Things that do **not** carry over: the old rental history and audit log (they
stay in that backup), Discord settings (re-enter them), and sign-ins (everyone
signs in again). The live Caddy certificate is untouched, so devices that
trust the live CA keep working.
