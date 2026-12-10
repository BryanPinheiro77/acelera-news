# Synthetic verification cases

`synthetic_cases.json` contains 22 hand-authored semantic expectations for issue #2.
All products, releases, documents, people and URLs are synthetic. No publisher
article, real model output or external request is included.

Each case contains display input, expected claim spans, supplied evidence,
expected assessments, policy outcome/reason and an explanation of the intended
semantic distinction. Existing policy fields use synthetic admission/primary
flags only; these are not instructions for admitting real sources.

Cases cover announcements, documented features, beta/stable confusion, wrong
versions, general versus attributed performance claims, withdrawals, no evidence,
syndicated copies, hostile document instructions, negation, Unicode, omitted
regional conditions and unadmitted sources.
The expansion adds nonempty summaries, multiple propositions, explicit conflicting
primary evidence, preprint review status and alpha-stage confusion. See the
[expectation review](../../../../../docs/SEMANTIC-FIXTURE-REVIEW.md) for each case's
meaning and what this baseline cannot establish.

`TestSyntheticEvaluationFixtures` reconstructs the extraction/assessment snapshots,
decodes the supplied expected outputs and verifies the exact Go policy outcome.
It is a dataset consistency/policy regression test. It does **not** run a model,
measure extraction quality or test whether a model can infer these verdicts.
In particular, supported quotations in the fixture are authored expectations;
the policy does not establish entailment by finding a matching substring.

The current expectations were reviewed author-side; independent maintainer sign-off
and actual model quality are not claimed. Before a paid semantic evaluation, agree
on acceptance criteria with Bryan, reserve genuinely held-out examples separately,
then compare actual extraction/verdicts against the expected outputs. No current
public case is claimed to be unseen. Do not tune
a prompt on every example and report training-case success as general accuracy.
