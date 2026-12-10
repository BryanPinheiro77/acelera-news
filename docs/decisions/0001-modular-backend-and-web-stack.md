# 0001 — Go modular backend, PostgreSQL, and Next.js

- Status: Accepted
- Date: 2026-12-09

## Context and constraints

Bryan prioritizes architecture/backend learning and selected Go, PostgreSQL, and
Next.js with TypeScript after discussing alternatives. Conversation and interface
are Portuguese; code, comments, and documentation are English. Articles retain
their original language with optional translation (not yet implemented).

Start locally. Scale and hosting are unknown. Radar Freelas stays untouched.
Publication, deployment, and paid calls are not authorized.

## Options

1. TypeScript/Fastify, PostgreSQL, Next.js: shared language, less Go learning.
2. Go, PostgreSQL, Next.js: explicit backend boundaries, two language ecosystems.
3. Go templates/HTMX: fewer pieces, a different frontend learning path.

A modular monolith keeps backend responsibilities explicit without the network
boundaries and operational overhead of microservices.

## Decision

Use Go and PostgreSQL for a modular monolithic backend, and Next.js App Router with
React/TypeScript for presentation, in one repository. Backend modules communicate
in process. The web application runs separately and will use the Go HTTP API.

Implement local configuration, operational probes, and an honest Portuguese empty
state first. Introduce actual domain behavior in small subsequent increments.

## Consequences

Backend learning and SQL remain visible. Presentation evolves separately. Two
toolchains/processes and coordinated API contracts need management. This does not
select hosting, a design system, an ORM, or an authentication provider.

## Revisit when

Measured constraints make the approach unsuitable, or a backend module needs
independent deployment/scaling for a demonstrated reason.
