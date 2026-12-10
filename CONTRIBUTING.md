# Contributing to Acelera News

Thank you for helping build a technology news hub with traceable sources.
This is a learning project; small, well-explained contributions are welcome.

## Before changing code

1. Read README.md, PRODUCT.md, AGENTS.md, and docs/HANDOFF.md.
2. Check docs/decisions for accepted choices and proposals. Discuss changes to the
   stack, collection strategy, identity, authentication, AI provider, or product
   behavior before implementing them.
3. Follow CODE_OF_CONDUCT.md. Use SECURITY.md for sensitive reports.

The public repository is [BryanPinheiro77/acelera-news](https://github.com/BryanPinheiro77/acelera-news).
Use its issues for ordinary bugs/proposals and pull requests for review. Security
details belong in the private channel described in SECURITY.md.

## Find a contribution

Start with the [project roadmap](ROADMAP.md) at the repository root. Each linked issue describes scope,
dependencies, acceptance criteria and decisions that still need discussion.
[Issue #1](https://github.com/BryanPinheiro77/acelera-news/issues/1) is a documentation
research task marked good first issue and needs no provider key or paid service.
Comment on an issue before substantial work so contributors can avoid duplication.

Filter issues by area (backend, frontend, sources, verification, i18n, auth,
notifications, operations or community). `status:needs-design` means the stated
choices need discussion before implementation, not that the feature is rejected.
`status:in-progress` signals existing work; coordinate before taking an overlapping
task. Backend and frontend contributors can work against agreed contracts and
isolated synthetic fixtures instead of waiting for paid services. For large design
issues, agree on smaller implementation follow-ups once the decision is recorded.
A roadmap entry does not imply that a feature is already implemented or authorize
paid calls, deployment or repository-rule changes.

Use the bug/proposal forms under .github/ISSUE_TEMPLATE for ordinary reports.
The pull request template asks for behavior, meaningful verification and scope.
Forms have been syntax/structure checked locally; GitHub rendering can be verified
after the approved push. Keep sensitive security reports out of public forms.

## Working conventions

The CI workflow includes a disposable PostgreSQL service for the article, budget,
history and publication behavior suites. Fork workflows use synthetic data and no
provider/deployment credentials. See [CI and proposed main protection](docs/CI-AND-BRANCH-PROTECTION.md)
for check names, ownership guidance and settings still awaiting agreement.

- Start new work on an issue-scoped branch and submit a pull request to main.
  CI must pass before merge; passing checks do not replace review. Use `Closes #N`
  only when the PR satisfies that issue's acceptance criteria. After merge, confirm
  the issue is closed and delete the merged remote branch. Partial work should
  reference the issue without closing it. Repository enforcement settings remain
  a separate planned task; these are the working contribution rules now.

- Write code, identifiers, comments, documentation, and commit messages in English.
  Interface text is Brazilian Portuguese. Discussion may be in Portuguese.
- Keep Go business rules in the modular backend. Next.js owns presentation.
- Keep landing and feed distinct: introduction at /, product reading at /feed.
- Preserve original source URLs, languages, dates, and provenance. Missing data must
  remain unknown. Topics and content types are separate dimensions.
- Check feed/API permissions before enabling a source. Do not commit third-party
  article text or assume full-text translation rights.
- Clearly identify machine translation and AI enrichment. Treat external content as
  untrusted data; it must never authorize tools.
- Use DESIGN.md for visual tokens and shared components. Verify light/dark themes,
  keyboard access, reduced motion, and mobile layout after interface changes.
- Keep secrets in ignored local environment files. Never include real credentials,
  personal data, or private reports in examples, commits, logs, or screenshots.
- Keep Radar Freelas and all of its data, credentials, and Git history untouched.
- Do not publish, deploy, spend API credit, or enable paid services without explicit
  authorization for that action.

## Development and verification

Follow README.md for local setup. Run `make check` for Go checks and frontend checks.
Stop the web development server before a production build: both use .next.

Test meaningful behavior and failure cases proportional to the change. State what
was verified and what was not. A successful build is not a browser or accessibility
audit. Do not invent news, traffic figures, benchmarks, or test results.

For a future pull request, describe the problem, resulting behavior, relevant
tradeoffs, verification, and remaining limitations. Group commits by coherent,
buildable changes including related documentation and tests.

## License and attribution

The project code and documentation use the MIT license in LICENSE. Contribute only
material you have permission to license under those terms. Third-party software and
fonts retain their own licenses; articles and AceleraDev assets are not relicensed
by this repository. Acelera News has no official affiliation with the mentorship.
