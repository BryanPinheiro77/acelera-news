# 0005 — MIT license, public repository, and verification CI

- Status: Accepted
- Date: 2026-12-09

## Context and constraints

Bryan explicitly selected MIT, requested community files, and authorized creating
and publishing BryanPinheiro77/acelera-news as a public GitHub repository. He also
requested About/topics, GitHub access on the landing, and CI/CD preparation.

Hosting, deployment, and paid integrations remain undecided and unauthorized.

## Options

1. Keep the repository local: no public collaboration, contrary to the latest request.
2. Publish code with MIT, community guidelines, and verification CI: supports study
   and contribution without requiring hosting.
3. Publish and deploy automatically: adds infrastructure decisions not yet made.

## Decision

Use the MIT license for project code/documentation. Publish under BryanPinheiro77,
with coherent commits, truthful About/topics, contribution/conduct/security guidance,
and private vulnerability reporting.

Run Go formatting/vet/race tests/build and frontend install/lint/types/build on main
pushes and pull requests. Pin GitHub Actions to verified commit SHAs, use read-only
workflow permissions, and do not introduce deployment credentials or CD.

## Consequences

Code is public and reusable under MIT. Third-party fonts/news retain their rights;
licensing does not imply AceleraDev endorsement. CI verifies the foundation but
does not claim ingestion, accessibility compliance, production reliability, or live
database coverage. A deployment pipeline needs another accepted decision.

## Revisit when

A hosting target is selected, external integrations are approved, or new behavior
needs CI services, integration checks, or release automation.
