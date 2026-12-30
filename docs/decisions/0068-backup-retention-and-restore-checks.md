# 0068 — Backup retention and restore checks

- Status: Accepted and implemented. Restore check first run on production on 2026-12-30.
- Date: 2026-12-30
- Tracking: [#21](https://github.com/BryanPinheiro77/acelera-news/issues/21), [#229](https://github.com/BryanPinheiro77/acelera-news/issues/229)

## Context and constraints

ADR 0038 set up backups: Hostinger snapshots of the whole VPS, plus a daily
`pg_dump` kept for seven days on the VPS. Nobody had restored a dump yet. The
recovery objectives and retention were never written down, and neither was
the procedure for a failed migration. Accounts (ADR 0023) will soon put
password hashes in the database, which already holds newsletter emails.
Before public registration opens, we have to say how long erased data stays in
logs and backups.

What already existed:

- **Database dumps:** one daily, and one more each time the `backup` container
  restarts, which happens on every release. Dumps older than six days are
  deleted. Before this ADR they were readable by any user (mode 644) inside the
  `deploy` directory (mode 750).
- **Logs:** journald, kept up to 7 days within 1 GB (host setting). Caddy
  writes no access logs. The account and newsletter code logs no email
  addresses.
- **Migrations:** every pending migration runs in one transaction, and a
  modified applied migration is rejected. No test covered either rule.

## Options

1. **Keep 7 days on the VPS and document it.** No cost. Erased data stays in
   the dumps for up to 7 days. Losing the VPS or the Hostinger account still
   loses the dumps; the snapshots are the fallback.
2. **Shorten to 3 days.** Erased data leaves the backups sooner, with fewer
   restore points to recover from a mistake noticed late.
3. **Add an off-site copy.** Survives losing the provider. It needs a second
   service, so a cost or a new provider, and a second place holding personal
   data. ADR 0038 declined it for the beta.

## Decision

Bryan chose option 1 on 2026-12-30.

- **Objectives:** lose at most 24 hours of data (RPO); be back within one hour
  (RTO, a target that has not been measured end to end). Restoring the
  2026-12-30 dump (15 MB, from an 83 MB database) took 2 seconds.
- **Retention:** dumps for 7 days and journald for 7 days. Hostinger snapshots
  are kept for whatever the plan allows. The privacy policy states that erased
  data can remain in backups for up to 7 days, and the account deletion flow
  inherits the same limit.
- **Access:** dumps are now written with mode 600, and the `backup` service
  tightens the older ones when it starts. They are read only for a restore or
  a restore check.
- **Restore check:** `deploy/restore-check.sh` restores a dump into a
  throwaway PostgreSQL container. That container shares no network or volume
  with production. The script then runs the live release's `migrate` against
  it, which checks every applied migration's checksum and applies any newer
  ones. It confirms there are no invalid constraints or indexes and prints row
  counts per table, but never row contents. Everything it created is removed
  at the end. Run it monthly, after a PostgreSQL major upgrade, and after any
  release with a large migration.
- **Failed migration:** the schema and the `schema_migrations` registry stay
  as they were, so the previous release keeps running. Fix forward with a new
  migration. Synthetic tests in `internal/platform/database` cover a failing
  migration, a modified applied migration and a rerun.

## Consequences

- A restore has now been proven on real data, not only in theory, and
  repeating the check takes one command.
- **Erasures after the dump come back on restore.** Restoring a dump also
  restores the subscriptions and accounts erased after it was taken, and
  nothing outside the database records those erasures. Until
  [#229](https://github.com/BryanPinheiro77/acelera-news/issues/229) is done,
  the runbook stops the worker, so no newsletter goes out, and asks for a
  manual check before restarting it.
- One provider still holds every copy (ADR 0038).

## Revisit when

- Public registration opens and the number of accounts makes a provider-wide
  loss unacceptable.
- The database grows enough that the restore check takes minutes, or the dump
  size threatens the disk.
- Hostinger changes the snapshot terms.
