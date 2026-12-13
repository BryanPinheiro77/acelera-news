# Initial evidence-source registry

Bryan accepted Go, PostgreSQL and Kubernetes as the first evidence sources on
2026-12-10. The implemented registry version is official-release-documents-v1 in
`apps/api/internal/sources/evidence.go`. This is separate from the InfoQ news-feed
registry: admitting evidence does not enable another news collector.

## Accepted document locations

| Project | Exact host | Allowed paths |
|---|---|---|
| Go | go.dev | /doc/devel/release and version notes /doc/go1.N |
| PostgreSQL | www.postgresql.org | /docs/release/ and numeric version pages such as /docs/release/18.0/ and /docs/release/9.6.24/ |
| Kubernetes | kubernetes.io | /releases/, /releases/notes/, /releases/patch-releases/, /docs/reference/using-api/feature-gates/ and /docs/reference/using-api/deprecation-guide/ |
| Kubernetes changelogs | github.com | /kubernetes/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.N.md |

Location formats were checked against official [Go release notes](https://go.dev/doc/go1.26),
[PostgreSQL release archive](https://www.postgresql.org/docs/release/), and
[Kubernetes release-note links](https://kubernetes.io/releases/notes/). Kubernetes
is useful because InfoQ covers infrastructure and its official material separates
release/feature stages. The project does not depend on or deploy Kubernetes.

Subdomains, arbitrary GitHub repositories/branches/issues, blogs, query strings,
credentials, explicit ports, encoded or traversal paths are rejected. Fragments
are removed after admission. New document locations require a deliberate registry
change and tests; a search result cannot expand the rules.

## Behavior and limitations

- `FindEvidence` returns project, normalized URL, document type and registry version.
  `EvidenceFor` also requires the expected project to match. Version and semantic
  applicability are not inferred from the host/path alone.
- The dormant DeepSeek adapter checks this registry before Fetch, using the raw
  address before normalization. The constructor remains disabled, with no exported
  activation mechanism. Tests activate only a local TLS server with synthetic text.
- Search results can still include other domains as discovery candidates. Fetch
  rejects them. The registry does not claim exhaustive coverage of all InfoQ news.
- No result sets `verification.Evidence.Admitted` or `Primary` automatically.
  Release indexes guide discovery rather than proving every version-specific claim.
  A vendor/project document can establish an attributed announcement without
  independently proving a performance or comparative claim.
- Mutable documentation and the master changelog require content snapshots when
  retrieved. A matching location proves neither that a page exists nor that it
  supports the article. The current tests exercise URL policy, not semantic truth.
- The [excerpt and retention policy](EVIDENCE-EXCERPT-POLICY.md) defines which
  sections may be used, the notice requirements and which references may be
  kept. The Go selection contract enforces the policy on synthetic normalized
  documents. Production extraction, provider review and history integration
  are still required before live execution.
- DeepSeek Fetch does not expose a final URL in its documented response.
  [ADR 0021](decisions/0021-evidence-retrieval-provenance.md) establishes direct Go
  retrieval as the direction for evidence. The offline contract checks source
  admission, origin, freshness, excerpt identity and an explicit rights decision
  against synthetic observations. The private direct transport checks the
  connection destination and rejects redirects in local TLS fixture tests.
  Active source permissions, extraction and runtime integration remain pending.

Go vet, race-enabled tests and build cover the registry and adapter. Tests reject
lookalike domains, unrelated repositories, path/port/query bypasses and project
mismatches, and confirm unadmitted paths never reach the simulated provider.
No paid API requests, database changes, frontend changes or publication writes
were introduced. Existing news remains withheld pending the evidence pipeline.
