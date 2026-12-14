# Trusted evidence registry

[ADR 0036](decisions/0036-broad-tech-verification-policy.md) lets DeepSeek
search the web for evidence, but only documents classified by this registry
can count as support. The registry lives in `apps/api/internal/trustedevidence`
(version `trusted-evidence-v1`). A model never assigns a tier.

## Tiers

| Tier | Meaning | Examples |
|---|---|---|
| `primary` | Official channel of a named subject; supports claims about that subject | go.dev for Go, openai.com for OpenAI, github.com/kubernetes for Kubernetes |
| `security_authority` | Official vulnerability records | CISA, NVD, CVE, CERT.br, GitHub Advisories |
| `research` | Research archives and venues; supports what a study reports | arXiv, ACM DL, IEEE Xplore, OpenReview |
| `trusted_outlet` | Established technology or news outlets; two independent ones support a general fact | InfoQ, Ars Technica, The Register, Reuters, Tecnoblog |

## Matching

- An entry matches its host and any subdomain, plus an optional path prefix
  that must end at a full segment (`/golang/`). The most specific entry wins,
  so `github.com/golang/` is Go's primary source while the rest of github.com
  is not admitted.
- Only HTTPS URLs without credentials or explicit ports are classified.
- `Domain` is the registrable domain (eTLD+1) and is what independence counting
  uses: `spectrum.ieee.org` and `ieeexplore.ieee.org` share `ieee.org`.
- Primary entries carry aliases (`Golang` for Go) so a claim's wording can match
  the subject; non-primary entries never speak for a subject.

## Changing the list

Add or remove entries only through reviewed pull requests. Before adding an
outlet, check that it has editorial standards and corrections; before adding a
primary entry, check that the host or path is controlled by the subject. Shared
hosts (GitHub, Hugging Face, Medium) need a path prefix that only the subject
controls. A removal takes effect for new checks; past results are unchanged.
