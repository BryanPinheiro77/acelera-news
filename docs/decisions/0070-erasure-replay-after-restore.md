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

Bryan chose option 1 on 2027-01-02, with its stated limit: it depends on the
journal being intact and retained. This is best effort, not a guarantee.

- After an erasure commits, the API logs `erasure recorded kind=<account|newsletter>
  key=<hex> id=<row id> generation=<n>`. The key is HMAC-SHA256 under
  `ERASURE_SECRET` (32+ bytes, in `.env`, never in a dump) of the lowercased
  address. The id and generation name the erased row: the account id, or the
  subscription id and its generation after the cancellation. It is recorded
  for a newsletter unsubscribe link, a newsletter erasure, and an account
  deletion (`account`, plus `newsletter` when the reader also unsubscribed).
  An unsubscribe link for a subscription that is already canceled records
  nothing. Without the secret, erasures still happen and the API logs that
  they were not recorded.
- `erasure-replay` reads `journalctl -o cat` output on stdin. It erases again
  only the rows a record names: the account with that id (ids are never
  reused), or the subscription with that id while its generation is older than
  the recorded one. A newer account or consent for the same address, which the
  dump already holds, is kept. Pending registration codes and queued account
  email for a recorded address are deleted too: they are short-lived and the
  reader can ask again. Each deletion must change exactly the row it found, or
  the command fails. A line that carries the record marker but cannot be read
  also fails it. It prints counts only, changes nothing without
  `ERASURE_REPLAY_APPLY=1`, and is idempotent. It does not use
  `NEWSLETTER_SECRET`, so a wrong newsletter secret cannot make it report
  erasures that did not happen.
- `deploy/erasure-replay.sh` runs it after a restore and fails closed: an
  unreadable dump time, a running app, a journal that does not reach back to
  the dump, journald reporting suppressed Docker lines, an unreadable journal
  or a failed dry run or apply all exit non-zero, and the runbook (DEPLOY.md
  section 6) starts the app only after it succeeds. The dump file name is set
  just before `pg_dump` starts, so it is no later than the snapshot.

## Consequences

- The log holds one pseudonymous line per erasure for up to 7 days. The key
  does not show the address, but whoever holds the secret can check whether a
  known address appears, the same exposure as the newsletter's recipient keys.
- Known gaps, all accepted as best effort: a crash between the commit and the
  log line loses that record; journald can drop lines under its rate limit
  (the script refuses when journald reports it) or rotate early at its shared
  1 GB cap (about 115 MB in use); and the coverage check shows the window is
  covered, not that every line survived.
- Rotating `ERASURE_SECRET` makes older records unmatchable: keep the old value
  for 7 days after rotating if a restore might be needed.
- A Hostinger snapshot restores the database and the journal to the same
  moment, so erasures made after the snapshot cannot be redone from it. When
  only the database is damaged, restore a dump and replay instead.

## Revisit when

The API runs on more than one host or the journal is no longer kept for the
dump window; dumps are kept longer than 7 days; or erasure volume makes a scan
of every stored address slow.
