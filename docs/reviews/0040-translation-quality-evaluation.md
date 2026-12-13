# PR #40 — Translation quality evaluation review

Date: 2026-12-11. Published head reviewed: f024da20c4498cbf44c3e926ddda89647cfcd443.
This is author-side review, not an independent agent or maintainer assessment.
The full implementation, tests, 24 source/reference cases and documentation were
reviewed. Subsequent push/CI/merge status belongs to the PR, not this snapshot.

## Finding: noncanonical JSON fields can overwrite a failed assessment

Severity: must fix for evaluation correctness; confined to local artifact tooling.
The Go JSON decoder accepts case-insensitive struct-field matches. The duplicate
key walker only tracked exact spellings, so a review containing both
`"meaning":"changed"` and `"Meaning":"faithful"` could replace the failed assessment.
The CLI reproduced exit 0 and criteria_met. Unicode-folded field spellings could
also alias declared metadata fields. This undermined the artifact parser's intended
unambiguous input contract. It did not activate a provider or publish an article;
quality_approval was still false.

The correction rejects noncanonical field spellings before struct decoding:
metadata names must use lower-case ASCII letters, digits and underscores. Existing
unknown-field and exact-duplicate checks remain. This deliberately avoids a new
JSON dependency, experimental decoder mode or reflection-based schema walker.
Article/model text is a field value and retains its Unicode content.

A regression test failed on the published head, then passed with the correction.
It covers case aliases in meaning assessments and Unicode/case aliases in provenance.
The same adversarial CLI input now returns a controlled error without a success
report. Go formatting, vet, race-enabled tests and build passed locally afterward.
Hosted CI on the original published head passed all three jobs; that success does
not validate the later local correction. The correction needs its own approved
push and hosted run before merge.

## Design and correctness assessment

- The fixed 24-case matrix contains four examples per direction and explicit
  expectations. Coverage includes negation, attribution, qualification, numbers,
  versions/code, empty summaries, regional variants and untrusted instructions.
  References are authored alternatives, not a mandatory exact-string answer.
- The complete denominator is preserved. Invalid/blank generated text is stored as
  a string and counted as contract failure; missing cases cannot pass. Duplicate/
  unknown IDs and stale review hashes fail closed instead of inflating counts.
- Semantic/language uncertainty blocks acceptance, and 23/24 versus 22/24 naturalness
  matches the accepted 95% threshold. Style cannot compensate for a meaning error.
- Exact protected-span checks can miss negation and other semantic changes. The
  deliberate negation regression demonstrates this limitation. Broader regex
  "truth checks" would add false confidence and localization false positives;
  the agreed one-off bilingual assessment owns semantic judgment.
- Hashes bind supplied artifacts to matching bytes, not authentic provider origin
  or independent reviewers. Self-declared provenance and always-false runtime
  approval are documented. This CLI is not a security/activation authority.
- The public sample is development data, not a hidden holdout. A fresh challenge
  set and repeatability check remain prerequisites before automatic activation.

## Performance and resource measurements

Measurements used a compiled CLI on the local macOS arm64 machine, not go run.
Each timing row contains 30 separate process invocations, includes startup and local
file handling, and discards stdout. p95 uses the nearest-rank observation. Peak RSS
comes from one separate /usr/bin/time -l invocation per scenario. No API or database
was contacted. These are small local samples with background-machine noise, not
service p99/SLO measurements or a causal optimization claim.

| Scenario | Before p50/p95 (ms) | After p50/p95 (ms) | Before/after peak RSS (MiB) |
| --- | --- | --- | --- |
| Prepare 24-case plan | 3.84 / 10.05 | 4.16 / 11.24 | 10.11 / 10.31 |
| Score complete synthetic response/review files | 4.57 / 4.95 | 4.66 / 4.93 | 11.08 / 11.11 |
| Reject near-limit response artifact | Not measured | 16.33 / 17.66 | Not measured / 21.09 |

The near-limit artifact is 1,921,417 bytes, below the 2 MiB file bound, with 24
invalid 80,000-character bodies. The command returns nonzero rather than accepting
these outputs. Two-pass artifact parsing and repeated corpus validation allocate
work, but the measured one-shot tool does not justify caching, parallel workers or
a new parser for speed. None of these functions is imported by the runtime API;
there is no new reader latency, database query or frontend bundle path from this PR.
If this becomes a long-running service or the corpus grows, profile allocations
and reassess those assumptions rather than projecting these timings onto production.

Provider token consumption, live latency and translation quality were not measured.
The CLI performs zero provider calls. It creates no budget reservation or invoice
estimate; the eventual paid pilot still needs bounded authorization and current
model/tokenizer/pricing review. No model, prompt, concurrency or schedule was tuned.

## Limits of this review

No independent agent review, paid model evaluation, source-rights expansion,
authenticated bilingual sign-off, deployment test or production load test occurred.
The concrete parser finding is reproducible and corrected locally. Broader model
quality and unattended runtime quality policy remain separate work.
