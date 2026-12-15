# 0042 — Partial publication of verified sentences

- Status: Accepted and implemented. Publication remains disabled in production until the activation decision for #82.
- Date: 2026-12-15
- Tracking: [#82](https://github.com/BryanPinheiro77/acelera-news/issues/82)

## Context and constraints

The paid qualification runs (`docs/qualification/`) produced zero false
publications. They also withheld many good stories because one summary
sentence named a figure or detail that the official source did not repeat.
Withholding the whole story hides facts that were confirmed. Bryan decided on
2026-12-15 to publish only what was confirmed.

## Decision

1. **What can be published.** When the policy outcome is `withheld` /
   `insufficient_evidence`, Go (`verification.VerifiedSummary`) keeps:
   - the title, only if every title claim is supported; otherwise nothing is
     published;
   - each summary sentence that is fully covered by supported claims and
     touched by no unsupported claim. A sentence is never split inside a
     claim, so "U.S." or "e.g." cannot cut a claim in half.

   The model never chooses the text. Contradicted evidence still withholds the
   whole story. A title with no surviving sentence is published alone.
2. **Storage.** `verification_results.verified_summary` stores this text,
   which is immutable like the rest of the history. The publication step
   copies it, or the whole summary on full eligibility, into
   `articles.display_summary`. The publication event reason is
   `partial_summary`. Evidence status stays `passed`, because the displayed
   text passed.
3. **One displayed text per version.** The database rules are:
   - a published article must have `display_summary`;
   - `display_summary` cannot change within a content version;
   - a content change clears it.

   If a later check would display different text for the same version, the
   article is withheld or withdrawn with reason `display_changed`. Showing the
   new text instead could serve a stored translation of the old text.
4. **Readers.** The feed, the reader, related coverage and the translation
   input read only `display_summary`. Both API responses carry
   `partial_summary: true`, and the site says "Resumo reduzido às frases
   confirmadas em fontes confiáveis."
5. **Cloudflare guest posts.** Occasional customer guest posts on
   `blog.cloudflare.com` count as Cloudflare primary evidence. A claim still
   has to match the post's subject and scope. A guest author's statement about
   their own company stays attributed to that company.

## Consequences

- More confirmed news reaches readers, and no unverified sentence is shown.
- A short or title-only story is possible. The reader shows the partial note
  and the link to the original.
- Older verification results carry no `verified_summary` and can only publish
  in full.
