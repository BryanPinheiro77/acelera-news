# 0003 — Open feed with optional accounts

- Status: Proposed
- Date: 2026-12-09

## Context and constraints

Bryan asked about open reading and optional accounts for notifications.
Authentication, delivery channel, and initial account scope are undecided.

## Options

1. Open feed plus optional accounts: low reading friction and cross-device
   preferences, with identity/personal-data responsibilities.
2. Open feed plus verified email subscriptions: direct digest flow with fewer
   account features.
3. Account-required reading: centralized preferences, more initial friction.

## Decision

Recommend open reading first, optional accounts for saved topics/bookmarks and
delivery preferences later. This remains a proposal; no account or delivery
integration exists.

Compare daily email with browser push before choosing a channel/provider.
Neither browser push nor verified email inherently requires a full account.
Account creation and notification consent are separate. Readers can stop delivery
without losing reading access. Delivery needs duplicate-send protection,
failure handling, confirmation, and cancellation flows.

Discuss authentication and personal-data retention before implementation.
No paid messaging service is enabled.

## Consequences

Readers can evaluate content before registering. Identity and delivery follow
content reliability, with additional data and operating responsibilities.

## Revisit when

Bryan accepts/changes the proposal, chooses a notification channel, or reader
feedback makes an account feature necessary earlier.
