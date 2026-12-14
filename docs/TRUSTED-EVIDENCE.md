# Trusted evidence registry

[ADR 0036](decisions/0036-broad-tech-verification-policy.md) lets DeepSeek
search the web for evidence, but only documents classified by this registry
can count as support. The registry lives in `apps/api/internal/trustedevidence`
(version `trusted-evidence-v2`). A model never assigns a tier.

## Tiers

| Tier | Meaning | Examples |
|---|---|---|
| `primary` | Official channel of a named subject; supports claims about that subject | go.dev for Go, openai.com for OpenAI, github.com/kubernetes for Kubernetes |
| `security_authority` | Official vulnerability records | CISA, NVD, CVE, CERT.br, GitHub Advisories |
| `research` | Research archives and venues; supports what a study reports | arXiv, ACM DL, IEEE Xplore, OpenReview |
| `trusted_outlet` | Established technology or news outlets; two independent ones support a general fact | InfoQ, Ars Technica, The Register, Reuters, Tecnoblog |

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
