# Evidence excerpts and retention

Initial project policy for [#50](https://github.com/BryanPinheiro77/acelera-news/issues/50).
Source references checked on 2026-12-12. This policy covers the specific
locations in the [evidence registry](EVIDENCE-SOURCES.md). It guides offline
extraction work and does not activate collection or provider submission.

## Source policy

| Registry location | Material for a verification run | Rights and attribution |
| --- | --- | --- |
| Go release history and version notes | An official release entry, paragraph or bullet about a fix, feature, compatibility change or deprecation. Preserve the version and any caveat that changes the claim. | Go site prose is generally CC BY 4.0, with exceptions and a separate code license. Use project-authored prose only. Preserve the page attribution, URL and license. [Go copyright](https://go.dev/copyright). |
| PostgreSQL release index | Version and link for discovery. The index does not establish the details of a release. | Keep the link and version as reference metadata. [Release notes archive](https://www.postgresql.org/docs/release/). |
| PostgreSQL numbered release notes | A paragraph or change bullet from the official overview, migration or changes section. Keep the exact release and compatibility caveat. Use archive prose only when it can be tied to the licensed PostgreSQL documentation. Material with unclear coverage stays link-only. | Copies must include the applicable copyright, permission and disclaimer notices. External transfer stays disabled until the full applicable notice can travel with the copied text. [Documentation notice](https://www.postgresql.org/docs/18/legalnotice.html) and [example canonical release chapter](https://www.postgresql.org/docs/18/release-18.html). |
| Kubernetes release, notes and patch index pages | Version and link for discovery. An official dated row can support a release or schedule claim when its identifying labels distinguish a planned date from an actual release. | Project-authored site material covered by the website license uses CC BY 4.0. Preserve attribution, URL and license. Apply separate rules to linked material. [Website license](https://github.com/kubernetes/website/blob/main/LICENSE) and [patch release schedule](https://kubernetes.io/releases/patch-releases/). |
| Kubernetes feature gates and API deprecation guide | The exact row or paragraph for one feature or API, with its stage, default, affected version and replacement or caveat when applicable. | Apply CC BY 4.0 attribution to covered project-authored text. Preserve the document and applicable version. Exclude externally sourced blocks. [Website license](https://github.com/kubernetes/website/blob/main/LICENSE) and [deprecation guide](https://kubernetes.io/docs/reference/using-api/deprecation-guide/). |
| Kubernetes upstream changelogs on GitHub | Link-only until extraction can bind the upstream entry to a verified commit revision. After that, use one change entry with its release context. A mutable URL and response hash alone do not identify the commit revision. | Apply Apache 2.0 to covered upstream text. Include the license and applicable copyright or NOTICE material on transfer and identify changes as appropriate. Linked issues, external commits and third-party quotes require their own assessment. [Repository license](https://github.com/kubernetes/kubernetes/blob/master/LICENSE) and [example changelog](https://github.com/kubernetes/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.36.md). |

For [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) material, retain
supplied author and copyright information, the source URL and license,
applicable notices, and an indication of changes. Attribution and notices can
travel alongside the excerpt without becoming part of its evidence text.

Every row excludes menus, contact details, contributor rosters, logos, images,
diagrams, code samples and blocks copied from third parties with unclear rights.
A version or technical identifier in otherwise eligible prose is fine.
Release notes can support what the project announced. Claims about real-world
performance or comparisons need evidence for the specific claim.

## Selection and provider transfer

- Work from a directly observed document with approved retrieval rights. Select
  the smallest contiguous paragraph, bullet or row that supports or challenges
  the claim. Keep the relevant version, stage, date and caveats attached.
- Start with 600 Unicode code points per excerpt and 1,800 per source document
  and verification run, with at most three excerpts per document. Include
  copied context in those limits. Skip an excerpt if the supporting context
  does not fit. These are project limits for copying volume and model input.
- Keep fetched bytes and selected text in memory within the verification run
  and its expiry. Go must check source coverage, select the approved section
  and associate the required notices as soon as it constructs the excerpt.
  Submit only approved excerpts and the minimum necessary claim context, after
  checking the configured provider's input processing and retention terms.
  [DeepSeek Open Platform terms](https://cdn.deepseek.com/policies/en-US/deepseek-open-platform-terms-of-service.html).

## Durable record and public output

Keep reference metadata only: canonical requested and observed URLs, project
and document kind, verified version or revision when available, section
identifier, source dates when supplied, observation time, expiry, license and
policy references, required attribution, SHA-256 of the exact excerpt, and a
controlled outcome or reason. The existing history hashes excerpts. Persisting
new provenance fields and choosing a retention window for reference metadata
remain work for the history and publication integration.

Do not persist verbatim evidence, raw page bodies, full prompts or raw provider
responses. This applies to logs and artifacts as well as the database. A hash
helps compare recovered text against the exact assessment input. It cannot
recreate the excerpt or guarantee replay once a mutable source changes.

If the product exposes evidence references, show original links and attribution.
Displaying copied evidence or translations needs a separate policy.

InfoQ and arXiv have separate reader scopes. InfoQ's statement permits a
summary with a link back. Keep the title, attribution, original link and
permitted summary in the reader pipeline. Under [ADR 0035](decisions/0035-provider-submission-follows-display-rights.md),
those displayed fields may be submitted for claim extraction and assessment;
full articles may not, except as transient material for one article-body
`write` call under [ADR 0058](decisions/0058-ai-written-article-bodies.md),
which stores only the model's retelling and the page URLs. [InfoQ copyright
statement](https://www.infoq.com/guidelines/#InfoQ-copyright-statement).

arXiv's API terms cover descriptive metadata including abstracts under CC0.
The accepted reader scope includes the original abstract and descriptive
metadata with attribution and the canonical link. Runtime arXiv admission
remains disabled. PDF and full text rights depend on the individual paper.
See [arXiv API terms](https://info.arxiv.org/help/api/tou.html) and the
[arXiv source scope](ARXIV-SOURCE.md).

## Cases for offline acceptance

| Synthetic example | Expected outcome |
| --- | --- |
| A Go release item needs a version caveat to support a claim | Keep the caveat and attribution with the selected text. Persist the reference and digest. |
| A PostgreSQL archive item cannot be tied to licensed release documentation | Keep the link and deny excerpt reuse. |
| A Kubernetes feature row loses its stage when shortened | Decline the excerpt and look for more specific evidence. |
| A Kubernetes changelog link has no verified commit revision | Keep it link-only. |
| Embedded third-party text has unclear rights or asks the verifier to initiate a request | Exclude it from the excerpt. Treat retained text as data only. |
| Valid text exceeds the per-run cap or its permission is withdrawn | Deny transfer. Keep a controlled reason without the body. |

## Offline Go implementation

`internal/evidenceretrieval` prepares a complete selection from synthetic
normalized documents. The trusted extractor input includes section kind, byte
range, version, scope and an explicit rights record. Go checks the registry,
permitted section kinds, attribution and PostgreSQL notice and chapter
requirements, then validates the exact text range without truncating it. The
policy counts all occurrences of the same canonical document in the selection
and preserves the verification contract's maximum of eight evidence inputs.
A refused input returns a controlled error and no partial selection.

Go copies the selected text into a transient record with its notice. The
separate metadata projection contains the provenance and digest without the
excerpt or the notice body. The provenance snapshot can recheck freshness,
permission and text before use. The selector trusts structured extraction for
ownership, context completeness and the basis for the license record. A URL
or a valid chapter shape alone does not verify the rights of a block.

The first HTML extractor handles a single approved paragraph in version-specific
Go release notes. It checks the version in the page title against the
registry URL and uses a heading ID and paragraph position inside the main
article. It normalizes prose whitespace, keeps simple inline identifiers and
link text, and makes no requests for linked content. Inline code with whitespace
or nested markup and other unsupported paragraph markup cause refusal. The
[Go site's page template](https://github.com/golang/website/blob/master/_content/site.tmpl)
documents the layout this extractor expects.

The release-history extractor accepts a single dated patch paragraph with an
explicit `released` or `planned for` label. It requires the paragraph ID and
the stated version to agree, validates the calendar date and preserves the
date and caveats in the text. The reference carries the release status
separately. The date in the entry describes the release, not the publication
time of the page. Major-release headings and links are outside this
extractor's scope. The [Go release-history template](https://github.com/golang/website/blob/master/_content/doc/devel/release.html)
documents the paragraph format.

The approval comes from trusted code and is bound to the canonical URL and
SHA-256 of the entire HTML body. Changes outside the paragraph, including
surrounding caveats or page chrome, invalidate the approval. The approval
attests to project authorship, attribution and enough context for the proposed
use. The extractor does not decide those questions or infer them from HTML.
The normal excerpt selector still checks use permission, freshness and limits.

Loopback fixtures test both Go formats from retrieval through excerpt preparation
with synthetic prose and attribution. There is no runtime caller, provider
payload or database writer. Other publishers have no HTML extractor in this
increment. The Kubernetes changelog remains link-only, and the PostgreSQL archive
still requires a trusted match to the canonical chapter.
