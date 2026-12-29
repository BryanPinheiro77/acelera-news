# Trusted evidence registry

[ADR 0036](decisions/0036-broad-tech-verification-policy.md) lets DeepSeek
search the web for evidence, but only documents classified by this registry
can count as support. The registry lives in `apps/api/internal/trustedevidence`
(version `trusted-evidence-v6`, [ADR 0039](decisions/0039-registry-expansion-and-incident-evidence.md); v4 adds official sources found missing in qualification and refuses forge issues, pull requests, discussions and wikis as owner speech; v5 adds company newsrooms, [ADR 0054](decisions/0054-technology-scope-and-company-newsrooms.md); v6 adds BBC News, the Eurostar press room and the Cloudflare changelog, [ADR 0055](decisions/0055-one-outlet-confirmation.md)). A model never assigns a tier.

## Tiers

| Tier | Meaning | Examples |
|---|---|---|
| `primary` (351 entries, 204 subjects) | Official channel of a named subject; supports claims about that subject | go.dev for Go, openai.com for OpenAI, IBGE news for IBGE, a company's careers site for its openings |
| `security_authority` (29) | Official vulnerability records | CISA, NVD, CVE, CERT.br, CERT-FR, NCSC, GitHub Advisories, OSV |
| `research` (26) | Research archives and venues; supports what a study reports | arXiv, ACM DL, IEEE Xplore, OpenReview PDFs, Nature |
| `trusted_outlet` (50) | Established technology or news outlets; one other than the story's own publisher supports a subject fact, a general fact or a security incident ([ADR 0055](decisions/0055-one-outlet-confirmation.md)) | InfoQ, Ars Technica, Reuters, BleepingComputer, The Record, Tecnoblog, Folha |

Not admitted by rule: guest or community blogs without a separating path,
forums, issues and pull requests, Q&A, package and model pages, Medium profiles,
crowd-sourced trackers such as layoffs.fyi, outlets whose paid posts share
article paths, and filing archives that host every company (SEC EDGAR) until
the filer can be resolved from the URL.

## Matching

- An entry admits one **exact host**; only a leading `www.` is ignored.
  Subdomains never inherit an entry, so forums, trackers and package indexes
  on a subject's domain (`answers.microsoft.com`, `community.openai.com`,
  `pkg.go.dev`) are not its official voice.
- `Paths` limits an entry to path prefixes; `Exclude` removes sections such as
  sponsored posts or paid wire press releases. The longest matching path wins,
  so `devblogs.microsoft.com/typescript/` speaks for TypeScript and the rest of
  that host for Microsoft.
- **Primary entries are limited to paths only the subject publishes**: blogs,
  newsrooms, release notes and documentation. Shared hosts (GitHub) are
  admitted only on owner-controlled paths such as a repository's releases,
  never issues, pull requests or discussions. One primary document can be
  enough to publish a claim, so a page anyone can write must never qualify.
- Only HTTPS URLs without credentials, ports or trailing-dot hosts are classified.
- A host that is itself a public suffix (`gov.br`) is listed without `www.` and
  matched as `www.gov.br`; its paths scope each agency.
- `Domain` is the registrable domain (eTLD+1) and is what independence counting
  uses: `spectrum.ieee.org` and `ieeexplore.ieee.org` share `ieee.org`.
- Primary entries carry unambiguous aliases (`Golang` for Go); non-primary
  entries never speak for a subject.

## Changing the list

Add or remove entries only through reviewed pull requests. Before adding an
outlet, check that it has editorial standards and corrections; before adding a
primary entry, check that the host or path is controlled by the subject. Shared
hosts (GitHub, Hugging Face, Medium) need a path prefix that only the subject
controls. A removal takes effect for new checks; past results are unchanged.

## Retrieval flow

`evidenceretrieval.WebRetriever` (wired to checking through
`publication.WebEvidence`) gathers evidence for one article:

1. Up to three provider searches, five results each, using the displayed text
   (no extra model call): the title restricted to a claim subject's official
   site when the registry has one, the title, and the first summary sentence.
2. Results outside the registry are dropped before any request. URLs must be
   canonical HTTPS without query strings or percent-encoding.
3. Go attempts up to six pages itself (failed or unusable pages count) through the direct boundary: public DNS
   destinations only, no redirects, 10 seconds and 2 MB per page, text media types.
4. Text a reader would see is extracted: scripts, styles, the title, navigation,
   headers, footers, forms and elements hidden by `hidden`, `aria-hidden` or an
   inline `display:none`/`visibility:hidden` style are dropped. A page counts
   only if an **anchor** occurs as a whole word: a claim subject, a CVE
   identifier, or a search snippet of at least 20 code points (truncated to
   300). Version numbers add passages only to a page that already matched an
   anchor. Up to three passages of 596 code points are kept, at most 1,800 per
   document.
5. Each excerpt is bound to a provenance snapshot (`web` project, tier as
   document type, the current registry version), revalidated against the current
   registry before assessment and again before publication. Observations are
   backdated five seconds so a database clock slightly behind the application
   does not invalidate fresh evidence; this only shortens validity.

A search failure fails the attempt as a retrieval failure; finding no admitted
evidence returns `ErrNoEvidence`, which the checking flow records the same way.
