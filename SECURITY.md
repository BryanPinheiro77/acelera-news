# Security Policy

## Current support

Acelera News is a local, pre-release study project. There is no deployed service,
stable release, defined response-time guarantee, or paid bug-bounty program.
Security fixes currently target the current development branch only.

## Reporting a vulnerability

Do not include vulnerability details, credentials, personal data, or reproduction
material in public issues or discussions.

Use [GitHub private vulnerability reporting](https://github.com/BryanPinheiro77/acelera-news/security/advisories/new),
which is enabled for this repository. If you cannot access that channel, request
a private contact method from BryanPinheiro77 without disclosing technical details.
Wait for that method before transmitting the report.

A private report should include the affected commit/component, expected versus
observed behavior, impact, and the minimum steps needed to understand the issue
using local test data. Do not access other people's data, disrupt services, or test
systems outside the scope you control.

The maintainer will assess the report, coordinate a fix and verification, and
discuss disclosure timing with the reporter. No resolution deadline is promised.

## Development expectations

- Never commit credentials or copy another project's environment/database.
- Keep database and AI credentials server-side; local services bind to loopback.
- Treat feeds/articles as untrusted input, including inside AI prompts.
- Distinguish unavailable dependencies from empty results.
- Before enabling collection, bound input size, network destinations, timeouts,
  retries, and concurrency for approved sources.
- Before enabling AI, agree on allowed input, tool restrictions, usage limits,
  provider/model, and spending authorization.

These expectations include planned integrations; they are not a claim that
collection, translation, identity, or notification security has been implemented.
