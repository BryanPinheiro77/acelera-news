# Immutable verification input capture

Migration 005 defines append-only verification input and outcome tables. This
first increment implements Begin in internal/verificationhistory; completed
outcome mapping follows in a separate increment. No command calls the store.

Begin captures the exact permitted article metadata under a row lock: content
version/hash, title/summary, source ID/URL/language/publication date, input snapshot,
contract/policy versions, declared prompt/model identifiers and database timestamp.
Unknown source dates remain NULL. Repeating an attempt ID returns the original
capture; a different article or prompt/model configuration conflicts.

Database triggers reject UPDATE, DELETE and TRUNCATE on history tables. Foreign
keys preserve article/source identity. This is not protection against privileged
schema changes or an agreed history-retention policy.

Transactions propagate a five-second context to internal SQL and roll back using
separate bounded cleanup. No remote work belongs inside a transaction. Synthetic
PostgreSQL tests use random schemas and cover concurrent capture, immutable rows,
original-input identity and retries after content changes. Run make check-api-db
with TEST_DATABASE_URL set; regular Go tests skip database tests without it.

The schema does not publish, update article visibility or enable provider calls.
Evidence excerpt permissions, completed outcome persistence, atomic publication,
correction/withdrawal events and runtime orchestration remain separate work.
