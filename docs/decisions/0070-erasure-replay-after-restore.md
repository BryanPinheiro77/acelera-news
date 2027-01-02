# 0070 — Redo erasures after a restored dump

- Status: Accepted and implemented; records start once `ERASURE_SECRET` is set in production
- Date: 2027-01-02
- Tracking: [#229](https://github.com/BryanPinheiro77/acelera-news/issues/229), [#21](https://github.com/BryanPinheiro77/acelera-news/issues/21)

## Context and constraints

Daily dumps are kept for 7 days (ADR 0068). Restoring one brings back every
newsletter subscription canceled and every account deleted after it was
taken. Nothing outside the database recorded those erasures, so a restore
could not redo them. Whatever records them must survive a restore, must not
hold the erased address, and should not outlive the dumps.

## Options

1. **Keyed pseudonym in the API log.** The host journal already keeps 7 days
   (ADR 0068), the dump window, and is outside the database. Nothing new is
   mounted into the API.
2. **An append-only file next to the dumps.** Independent of journald, but the
   API would need write access to the backup volume, and the file needs its own
   pruning.

## Decision

Bryan chose option 1 on 2027-01-02.

- After an erasure commits, the API logs `erasure recorded kind=<account|newsletter>
  key=<hex>`. The key is HMAC-SHA256 under `ERASURE_SECRET` (32+ bytes, in
  `.env`, never in a dump) of the lowercased address. It is recorded for a
  newsletter unsubscribe link, a newsletter erasure, and an account deletion
  (`account`, plus `newsletter` when the reader also chose to unsubscribe).
  An unsubscribe link for a subscription that is already canceled records
  nothing. Without the secret, erasures still happen and the API logs that
  they were not recorded.
- `erasure-replay` reads `journalctl -o cat` output on stdin, computes the key
  of every address in the restored database, and erases again the matches:
  the account with its credential, sessions and reset codes, any pending
  registration and queued account email for the address, and pending or active
  newsletter subscriptions. It prints counts only, changes nothing without
  `ERASURE_REPLAY_APPLY=1`, and is idempotent.
- The restore runbook (DEPLOY.md section 6) keeps the web, API and worker
  stopped and the newsletter off until the replay has run.

## Consequences

- The log holds one pseudonymous line per erasure for up to 7 days. Without
  the secret it does not reveal the address; with the secret, a known address
  can be tested against it, the same exposure as the newsletter's existing
  recipient keys.
- The journal's 1 GB cap is shared with the whole machine. If it fills, records
  older than 7 days can go first, and a restore of an older dump would miss
  them. Current use is about 115 MB.
- A record is written after the commit. A crash between the two loses that one
  record. An erasure committed just before a dump but logged just after it is
  replayed needlessly, which is harmless unless the person subscribed again in
  between; that window is seconds.
- Rotating `ERASURE_SECRET` makes older records unmatchable: keep the old value
  for 7 days after rotating if a restore might be needed.
- A Hostinger snapshot restores the database and the journal to the same
  moment, so erasures made after the snapshot cannot be redone from it. When
  only the database is damaged, restore a dump and replay instead.

## Revisit when

The API runs on more than one host or the journal is no longer kept for the
dump window; dumps are kept longer than 7 days; or erasure volume makes a scan
of every stored address slow.
