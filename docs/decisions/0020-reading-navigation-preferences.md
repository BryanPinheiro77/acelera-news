# 0020 — Reading navigation and on-demand preferences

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

Bryan refined the initial Preferences trigger into a person icon opening a combined
Account and preferences disclosure. Use a 44px accessible trigger at every width.
The panel lists account access, platform language and the existing custom theme
control, with labeled groups. Escape returns focus to the trigger;
clicking or tabbing outside closes it. Keep the existing server-set locale cookie,
manual theme persistence, device default, reveal and reduced-motion fallback.

Keep sign-in/register inside the account section, visibly unavailable under one
Coming soon label until authentication is implemented. These are disabled actions,
not navigation to invented account routes. Future functional account access belongs
in this same menu at the far right. This supersedes the earlier standalone account
placeholders and the temporary decision to hide them entirely.

The initial preview used separate subject/type selectors. Accepted ADRs 0017/0018
subsequently replaced these with News/Papers areas and OR-combined topics, reused
by real discovery and the isolated fictional preview. Preserve that newer
navigation and canonical query/cursor contract. Keep an explicit fictional empty
state and a reset action in the preview.

Use explicit Reading language action labels while retaining original/demo
translation attribution nearby. No translation execution or source rights change.

## Consequences

The product exposes fewer utility actions at rest and preserves theme/language
functionality. Preferences need an extra activation through the account icon. Reading discovery retains its own responsive disclosure. Future authentication
must enable real account access in the existing menu. The panel scrolls within
the available viewport height so all controls remain reachable on short screens.

No UI dependency, backend rule, hosting mechanism or provider activation is added.

## Revisit when

Measured reader behavior shows preference discovery problems, real taxonomy/query
requirements are agreed, or functional authentication needs account navigation.

## Integration note — 2026-12-12

Renumbered from the local 0016 to 0020 because main already uses 0016 for
persistent translation job planning. This does not reopen the accepted menu choice.
Feed continuity uses locale plus canonical area/topics and the Go-issued boundary
cursor; reader return uses its saved origin, falling back to /feed for direct entry.
No article records are cached. Research reading retains its separately admitted
original abstract and provenance under ADR 0019.
