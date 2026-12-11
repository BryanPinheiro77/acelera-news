# 0015 — Reading navigation and on-demand preferences

- Status: Accepted
- Date: 2026-12-11

## Context and constraints

Bryan's focused review found that the compact header still exposed global
language, three theme choices, inactive accounts and eight preview destinations.
The preview header reached 210px at 390px and 302px at 320px. He asked to continue
with the recommended organizational direction after reviewing the audit/study.
Keep the selected identity, one rounded product header, open reading, custom
System/Light/Dark controls and accepted language-preference lifecycle.

## Options

1. Regroup all exposed controls: a small layout change with direct theme access,
   but the same frequent and occasional actions still compete for space.
2. Group occasional settings under Preferences and keep reading filters distinct:
   one extra step for settings, fewer visible targets before news.

## Decision

Use one global Preferences disclosure containing the existing custom theme control
and platform-language form. Label both groups. Escape returns focus to the trigger;
clicking or tabbing outside closes it. Keep the existing server-set locale cookie,
manual theme persistence, device default, reveal and reduced-motion fallback.

Defer inactive sign-in/register placeholders until account access is functional.
Future account access remains at the far right after Preferences. This supersedes
the previous signed-out-placeholder preparation, not the planned account scope.

In the development-only preview, separate one subject from content type. Their
intersection demonstrates IA papers without treating Papers as a topic. Filters
remain local fixture presentation; production taxonomy, query URLs and multi-topic
semantics remain #11. Keep an explicit fictional empty state and a reset action.

Use explicit Reading language action labels while retaining original/demo
translation attribution nearby. No translation execution or source rights change.

## Consequences

The product exposes fewer utility actions at rest and preserves theme/language
functionality. Preferences need an extra activation. The narrowest layouts stack
filter fields rather than truncating long selected topics. Future authentication
must reintroduce real account access in its accepted position.

No UI dependency, backend rule, hosting mechanism or provider activation is added.

## Revisit when

Measured reader behavior shows preference discovery problems, real taxonomy/query
requirements are agreed, or functional authentication needs account navigation.
