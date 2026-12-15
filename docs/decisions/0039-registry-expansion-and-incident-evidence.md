# 0039 — Trusted evidence registry expansion and incident evidence

- Status: Accepted and implemented as `trusted-evidence-v3`.
- Date: 2026-12-15
- Tracking: [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

Pre-labeling 20 real InfoQ items for qualification showed that most correct
stories cite official sources the registry did not list (GitLab docs, AWS
open-source blog, DuckLabs, Herb Sutter's blog, Microsoft Tech Community). Those
stories would be withheld: safe, but coverage would collapse. Bryan also wants
the feed to cover security incidents at companies, layoffs, hiring and the tech
labor market from the start.

## Decision

- **Broad registry, reviewed per path.** The registry grows from 87 to 432
  entries: 328 primary entries for 190 subjects (big tech, cloud, AI labs,
  developer tools, databases, open-source projects and foundations, company
  engineering blogs, statistics agencies, regulators, labor-market research and
  employer careers pages), 29 security authorities, 26 research venues and 49
  outlets (25 entries on `.br` hosts). Each entry was checked on 2026-12-14 to be
  published only by its subject, or by an editorial outlet for outlet entries.
- **Excluded by rule:** blogs that accept guest or community posts when no path
  separates them, forums, issues, pull requests, Q&A, package and model pages,
  user namespaces, Medium profile paths, crowd-sourced trackers (layoffs.fyi),
  and outlets whose paid posts share article paths (Canaltech, The Register,
  MIT Technology Review, IEEE Spectrum, The New Stack, SecurityWeek, Exame,
  Foundry sites, Dark Reading, DevClass, SD Times). The Cloudflare blog is out
  because it carries guest authors, and the Kubernetes blog was narrowed to docs
  and release pages because it accepts community posts.
- **Shared hosts** (GitHub, Hugging Face, LinkedIn, job boards) are admitted only
  on owner-controlled paths ending at a full segment.
- **Filer-resolved sources are deferred.** SEC EDGAR and similar archives host
  every company's filings under one path, so a path cannot name the subject.
  They stay out until the checker resolves the filer from the URL. Brazilian CVM
  and B3 documents use query strings, which the fetcher refuses; company
  investor-relations sites must be added one by one.
- **Security incidents** (claim kind `security`) are satisfied by the subject's
  primary source, a security authority, or two independent trusted outlets
  (distinct domains and texts), always only when the claim text uses a security
  term. Incidents are often reported before the company confirms them.
- **Subjects match as whole words** in the displayed text, so "Arm" never
  matches "alarm" and "Go" never matches "Google".

## Consequences

- Correct stories about most technology companies can now be verified against
  their own channels; coverage is measured in the #82 experiment.
- A larger registry is a larger review surface. Entries drift when sites move;
  several redirects were already found (DeepMind, GitHub blog, xAI). Review the
  registry when coverage drops or fetches fail.
- Statistics, trade associations and research vendors support attributed
  claims ("IBGE reports X"), not neutral confirmation of broader facts.
- Two outlets can publish an unconfirmed incident; the reader shows the cited
  sources, and corrections follow the existing withdrawal flow.

## Revisit when

- Qualification shows a false publication traced to a registry entry.
- Filer resolution for EDGAR is implemented.
- An outlet starts mixing paid content into article paths.
