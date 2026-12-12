# 0018 — Discovery routes and filter-bound continuation

- Status: Accepted; implemented locally, full PR review/publication pending
- Date: 2026-12-12

## Context

Complete issue #11 as a coherent flow in PR #47. The pure Go contract separates
types/topics; the merged navbar pilot demonstrates interaction only. Existing
unfiltered clients use numeric `before` pagination. Filters must not reuse a
continuation from another selection, and refresh must not skip unread content.

## Options and decision

Bryan accepted `/feed` for News, `/papers` for Papers and `/topics/{id}` for
dedicated topic pages with both areas available, rather than one query-only feed.
IDs remain canonical and independent of locale. Multiple topic selections use
query parameters on the area's feed; a single topic has a dedicated destination.

Bryan accepted retaining descending IDs and binding continuations to filters,
rather than resetting only in the browser. Go validates bounded canonical area/
topic inputs, owns area-to-type mapping, and rejects cursor/filter mismatches.
Filter changes start a new page/window and abort stale client requests. The
legacy unfiltered `before` contract remains available; mixing it with discovery
parameters is rejected. New clients use `next_cursor` and each item's
`cursor_after`, so refresh can trim a window without constructing opaque tokens.

The cursor contains a version, ID boundary and SHA-256 canonical selection
binding, encoded as bounded canonical base64url JSON. It is intentionally unsigned:
all content is public, the boundary is not authority, and publication/evidence
constraints are rechecked by every database query. It grants no snapshot stability
across later corrections, withdrawals or classification changes.

## Storage and scope

Classification is separate, version/hash-bound discovery metadata with a fixed,
bounded topic array (six initial IDs). One row per article prevents duplicate
results and per-article topic queries; SQL validates vocabulary and the advisory
Security invariant. Go validates/deduplicates writes while locking the current
article. Public queries ignore stale classification, treating it as unknown.
Arrays are appropriate for this small fixed taxonomy; a mutable taxonomy or
per-topic attributes would justify a normalized assignment catalog later.

No inference is performed on real source text. Unknown classification cannot
become News/Papers by default. No publication, source admission, model execution,
provider spending or collection schedule is activated. Claims about permissions,
truth, translation or peer review do not follow from classification.

## Consequences

URLs are shareable and usable without accounts. New response fields are additive;
transport validation must distinguish legacy from discovery mode. The new cursor
increases bounded response size; no performance gain is claimed without measurement.
Classification invalidation and selected-window refresh require integration tests.
Revisit indexing using observed query plans as content grows, not hypothetical scale.
