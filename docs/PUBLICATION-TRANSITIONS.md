# Atomic article transition audit

Migration 006 adds immutable publication_events and article transition metadata.
Content or visibility updates append an event in the same database transaction.
If inserting the event fails, the article change rolls back. UPDATE/DELETE/TRUNCATE
of audit events is blocked; privileged schema changes are not prevented.

Content changes automatically advance the article version, withhold the candidate,
reset evidence and clear the current check pointer. This also protects out-of-band
writers that forgot to advance a version. Correction events retain prior verification
references. Collection heartbeats that leave content unchanged create no event.

Capture ordering and a withdrawal barrier support the next dormant transition
increment. Existing captures are conservatively barriered during migration rather
than assuming physical history order represents check chronology.

No publisher is enabled or connected to the collector. Raw SQL fixture visibility
changes are audited as state_changed, not falsely labeled as verified publications.
The existing SQL credentials remain privileged; application code must not use raw
visibility writes as a production publication path.

Isolated PostgreSQL article/history tests cover immutable events, source corrections,
automatic version invalidation and rollback when writing the audit event fails.
Go publication transitions and their offline fixtures follow in a separate increment.
