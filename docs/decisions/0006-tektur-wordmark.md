# 0006 — Tektur wordmark with Archivo and Inter for reading

- Status: Accepted
- Date: 2026-12-09

## Context and constraints

Bryan selected the electric-N symbol and requested a distinctive matching wordmark.
He chose Tektur after comparing images rendered with the actual font files.
Keep the established reading typography and the self-hosted font approach.

## Options

1. Archivo: consistent with display headings but less distinct as a brand signature.
2. Jersey 10: a strongly pixelated treatment closer to the Discord reference.
3. Tektur: angular lettering that complements the selected electric-N silhouette.

## Decision

Use self-hosted Tektur 600 for the wordmark, footer signature, exported SVG
wordmarks, and the Open Graph signature. Preserve Archivo for display headings and
Inter for body text. Keep Jersey 10 as an optional study comparison only.

SVG exports embed Tektur and include its OFL license. The symbol and favicon remain
independent of wordmark typography.

## Consequences

The identity has a distinct type role without changing reading behavior. The
font files must be available to both browser CSS and the server-side share-image
renderer. Validate actual font loading and narrow layouts when changing the mark.

## Revisit when

Measured small-size legibility or a deliberate brand revision justifies a change.
