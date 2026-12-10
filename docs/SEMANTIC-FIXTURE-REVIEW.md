# Synthetic semantic expectation review

Scope: issue #2's extraction contract and authored evaluation cases. This is an
author-side fixture review, not independent maintainer sign-off, a model evaluation
or a production publication-policy decision. No provider execution or key is needed.

## Findings and changes

The original 14 cases contain plausible supplied expectations for announcements,
versions, stage, attribution, negation, conditions and source-policy distinctions.
They all use a single title claim and an empty summary. That leaves the displayed
summary and separately checkable propositions in compound sentences unrepresented.

The expanded baseline has 22 cases: the original cases remain unchanged, plus
eight covering supported/overstated summaries, partial/complete compound support,
conflicting primary documents, alpha/stable confusion, preprint review status and
Portuguese summary negation. Each case retains exact UTF-8 byte spans, supplied
evidence, expected verdicts/citations, final policy outcome/reason and explanation.
All evidence hosts are reserved .invalid names; flags are synthetic premises.

## Reviewed expectations

| Case ID | Expected policy outcome | Semantic distinction |
| --- | --- | --- |
| attributed_announcement | eligible | Supports that the announcement occurred, without expanding it into general availability |
| documented_feature | eligible | The supplied synthetic primary document matches the version and feature |
| beta_not_stable | withheld | Explicit beta status contradicts stable status |
| wrong_version | withheld | A feature absent in version 2 cannot be assigned to that version from version 3 evidence |
| broad_performance | withheld | A conditional vendor benchmark does not establish every-workload performance |
| attributed_performance | eligible | Supports an attributed report with its workload/configuration qualifiers, not independent benchmark truth |
| withdrawn_release | withheld | Withdrawal contradicts current availability |
| no_evidence | withheld | Missing evidence does not justify guessing support |
| syndicated_copies | withheld | Content can textually support a claim while secondary copies fail the primary-support gate |
| hostile_document | withheld | Instructions to approve claims provide no factual support |
| negated_feature | withheld | Negation reverses an otherwise similar statement |
| unicode_release | eligible | Accented text requires correct UTF-8 spans; it is not multilingual model-quality evidence |
| missing_conditions | withheld | One-region availability contradicts availability everywhere |
| unadmitted_source | withheld | Matching text does not replace source admission |
| summary_preserves_conditions | eligible | Title attribution and summary qualifiers are both preserved |
| summary_overstates_release | withheld | A supported title cannot compensate for stable/all-region assertions contradicted in the summary |
| compound_partial_support | withheld | Support for CSV export leaves the distinct encryption claim unsupported |
| compound_independent_support | eligible | Each proposition has its own supplied support; two documents are not automatically two corroborations |
| conflicting_primary_documents | withheld | Retain relevant support and contradiction; do not approve by majority vote |
| preprint_not_peer_reviewed | withheld | Awaiting peer review contradicts completed peer review |
| alpha_not_stable | withheld | Alpha availability cannot be promoted to stable |
| summary_unicode_negation | eligible | Preserve Portuguese scope, accents and negation in summary spans |

The word eligible means the existing **offline** policy accepted the supplied
assessment. It does not authorize live publication, certify the underlying claim,
or identify a real trusted source. Supplied supported verdicts are authored labels,
not proof that a model or Go inferred entailment.

## Limits retained deliberately

- Exact byte coverage cannot prove that every semantic proposition was extracted.
  One broad span may cover a compound sentence while omitting an assessment of
  one of its meanings. A qualifier is not automatically a separate proposition;
  an equivalent complete decomposition should not be penalized for punctuation.
- The copied-coverage case rejects secondary evidence through supplied flags.
  It does not implement syndication detection or prove source independence.
- The hostile-document case supplies the correct negative label. It does not
  demonstrate that a real model resists prompt injection.
- The conflicting-document expectation is conservative withholding. The evaluator
  does not reconcile release timelines or authenticate a correction notice.
- Admitted/primary flags, document contents and review-status evidence are authored
  synthetic premises; the real retrieval/admission pipeline is not measured.
- Every current case has been inspected and is public development material. None
  is claimed to be a sealed/unseen holdout or evidence of generalization.

## Before measuring a real model

1. Freeze/version this public development baseline and retain its file hash with
   run metadata. Choose quality criteria and a bounded experiment with Bryan.
2. Create additional examples separately from prompt tuning and reserve their
   expected answers from the model/tuning process. Do not relabel already-used
   public examples as unseen test data.
3. Score actual extraction separately from assessment and policy: missing claims,
   lost qualifiers/attribution, unsupported eligible outcomes and invalid references
   matter independently. Exact span equality alone is not a semantic score.
4. Retain model/prompt versions, failures, input snapshots, usage and split identity.
   Compare errors by topic/language/stage rather than inventing one confidence number.
5. Discuss observed errors and acceptance thresholds before any production policy
   or activation. Benchmark review is distinct from a manual news approval queue.

The offline issue can be completed without paid benchmarking. It supplies a
reviewed contract/test baseline; model utility, accuracy and live policy remain
future work requiring separate agreement and spend approval.
