# Official-release publication evaluation

This protocol supports [issue #51](https://github.com/BryanPinheiro77/acelera-news/issues/51)
and [ADR 0022](decisions/0022-evidence-publication-pipeline.md). The initial claim
scope is accepted. The production policy identifier, qualification threshold and
recovery procedure below are proposed. The offline pipeline still records
`offline-primary-evidence-v1`. It cannot authorize production publication.

## Candidate policy

Reserve `official-release-evidence-v1` for the first production-eligibility policy
after agreement and implementation. Its required inputs are the immutable
candidate snapshot, the exact displayed title and summary, a complete list of
their factual propositions, an assessment bound to those claims and evidence,
and observed provenance for each cited document.

| Scenario | Required outcome |
| --- | --- |
| Exact project, release, status and scope are supported in the admitted publisher's official release documentation | Eligible only when every proposition follows from current, permitted evidence and the assessment has no unresolved contradiction |
| Project announced a future release | Supports the attributed schedule only. An assertion that the release already shipped stays withheld |
| A vendor reports a benchmark for its own release | Supports a claim about what the vendor reported under those conditions. Claims of general performance or superiority stay withheld |
| A condition, date, affected version, stage, attribution or negation is missing or changed | Withheld |
| Evidence comes from a search result, secondary copy or a different release | Withheld if no applicable admitted primary evidence independently supports the proposition |
| Claims disagree with current official evidence, or official evidence conflicts with no accepted resolution | Withheld |
| Source or rights are withdrawn, provenance is missing or expired, the checked article changes, or the operation fails | Withheld, or no new transition if publication cannot safely be applied |

A primary source can support one proposition and be irrelevant to the next.
Repeated copies do not add support. An exact quote binds the citation to the
input. The semantic assessment must still establish that the material actually
supports the complete claim and its qualifiers. Evidence text cannot grant
permission, invoke tools or override the policy.

Go must recheck the candidate version and hash, source admission and rights,
observation time, expiry, text digest and release applicability against the
stored policy and current rules. The assessment and publication steps must
recognize the same accepted policy version. Admission of additional publishers
or evidence formats is outside this protocol. Runtime freshness windows,
request limits and source revocation coordination still need agreement.

## Quality evaluation

Use the [public synthetic cases](SEMANTIC-FIXTURE-REVIEW.md) for development.
They already cover compound claims, lost conditions, withdrawal, conflicting
sources, attributed performance and untrusted instructions. For qualification,
prepare separate cases that were not used for prompt development. Include
clear eligible controls and paired cases with a minimal change to the version,
date, status, qualifier, attribution or negation. Include corrections, source
rights denial and future-versus-completed release cases. Use authored examples
or content cleared for the evaluation's processing and retention scope.

1. Before seeing outputs, freeze the cases and expert expectations. Record all
   expected propositions, admissible sources, decision, reason and any critical
   qualifier. Resolve reviewer disagreement before scoring a case.
2. Freeze policy, model, prompt, extraction and assessment contracts, evidence
   registry, source permissions and approved spend limits. Bind each run to
   those versions and inputs. Review a changed version separately before use.
3. Run any future authorized experiment with no route to public visibility.
   Compare actual extraction against every expected proposition. Review each
   citation for applicability, support and preserved qualifiers. Score the final
   Go outcome separately from model verdicts.
4. Record the counts of eligible, withheld and unresolved cases. Report missed
   propositions, invalid citations, contradictory decisions, latency and cost
   separately. Keep permitted metadata and digests according to the existing
   evidence retention policy.

The proposed pass condition is zero false publications in the challenge set.
An unresolved case cannot count as a pass. Report coverage separately as
correctly eligible cases divided by all reviewer-labeled eligible cases, with
both counts. This exposes a policy that withholds every item. A minimum
acceptable coverage level, case mix and sample size still need agreement.
Synthetic success and a bounded sample do not estimate a production error rate.
Human review is limited to the qualification sample. It does not add a routine
editorial approval step to the publication pipeline.

## Recovery and activation

The proposed recovery rule for a captured attempt with no committed event is
to preserve the original record and leave visibility unchanged. A candidate
still waiting for eligibility remains withheld. Look up any uncertain
publication commit by its original action ID first. Never replay a possibly
dispatched model call. Reconcile uncertain spend using the existing provider
ledger. Once the prior processing owner is confirmed stopped, a later check
requires a new attempt ID and a fresh capture. Ledger recovery does not
determine article eligibility.

Before a production activation, obtain separate approval for the policy,
qualification results, concrete source permissions, provider/model and spend
envelope, and the activation itself. Source rights and budget approval do not
authorize a run without that explicit decision.
