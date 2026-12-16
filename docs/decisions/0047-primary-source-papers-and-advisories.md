# 0047 — Papers and official advisories published from their primary source

- Status: Accepted and implemented. On by default with collection (`deploy/.env.example`).
- Date: 2026-12-15
- Tracking: [#10](https://github.com/BryanPinheiro77/acelera-news/issues/10), [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

The arXiv (ADR 0019) and CISA KEV (ADR 0032) collectors existed offline, but no
worker stage ran them, so the Papers section and the official advisories stayed
empty.

The verification pipeline checks a story against *other* sources and never
counts the story's own domain as evidence. For these records the text **is**
the primary source:
- an arXiv paper's title and abstract are its authors' own description (CC0
  metadata);
- a KEV entry is CISA's own catalog record.

Under that pipeline they would always be withheld.

## Decision

Bryan decided on 2026-12-15:

1. **Direct publication with a label.** arXiv and CISA KEV are admitted as
   primary sources. Their records are published as collected:
   - publication status `published`;
   - withheld reason and audit-event reason `primary_source`;
   - `display_summary` equal to the collected excerpt.

   The reader labels them. A paper shows "Revisão por pares não informada" and
   links to arXiv. A KEV entry shows "Aviso de vulnerabilidade". Nothing claims
   that they were checked against other sources. Only a withheld, never-checked
   version is published (`publication.PublishPrimary`), so a later revision is
   never published blindly.
2. **Papers.**
   - The source is the seven-category announcement feed accepted in ADR 0019:
     cs.AI, cs.LG, cs.CL, cs.CR, cs.DB, cs.DC and cs.SE.
   - It is polled every 6 hours, keeping the one request per three seconds
     pacing.
   - At most **150 papers per UTC day** are published. They are taken newest
     first and round-robin across primary categories, so AI/ML volume cannot
     crowd out security or systems papers.
   - Papers older than 72 hours are not picked up.
3. **Advisories.**
   - The KEV catalog is fetched conditionally every 6 hours.
   - Only entries added in the last **14 days** are published, so activation
     does not flood the feed with the historical catalog of over 1,000
     entries.
4. **Configuration.** `WORKER_COLLECTION_SOURCES` empty means every RSS source
   plus `arxiv` and `cisa-kev`. Listing IDs narrows the list. RSS sources keep
   going through verification, and primary sources never do.

## Consequences

- Papers and the security advisories area fill from the first pass.
- arXiv metadata carries no language. [ADR 0048](0048-paper-language-inference.md)
  adds local inference with abstention to enable the existing title/summary queue;
  ambiguous papers keep `und`. Complete-abstract translation remains separate.
- KEV entries are in English and get translated like any published story.
- The complete abstract is still reachable only through its separate
  permission. The card and the reader show the stored excerpt.
