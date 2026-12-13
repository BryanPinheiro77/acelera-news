# Account-menu follow-up

Bryan requested a person icon in place of the Preferences label/gear, opening
account access, platform language and theme in one place. This supersedes the
trigger/account-access arrangement in the [previous header report](header-simplification-2026-12-11.md).
[ADR 0020](../decisions/0020-reading-navigation-preferences.md) records the accepted navigation.

## Visible result

The same 44 × 44px library person icon opens the disclosure at every width. Its
accessible name is localized (“Conta e preferências” in Portuguese). The sections
are Account, Platform language and Theme. Sign in and Create account are disabled
under “Coming soon”; no authentication route or implementation is implied.
The existing language server action, preference cookie and custom System/Light/Dark
controls are retained. Escape and successful language changes restore trigger
focus; outside pointer/focus dismisses. Submission errors retain the panel and
focus an available language action.

![Mobile account menu, dark theme](account-menu-2026-12-11/mobile-dark.png)

![Desktop account menu, light theme](account-menu-2026-12-11/desktop-light.png)

## Browser evidence

The actual local Next application was opened with Orca's browser on port 3010.
The preview publications in these screenshots are explicitly fictional fixtures;
these checks do not validate publication truth, translation execution or accounts.
Raw [measurements](account-menu-2026-12-11/measurements.json) accompany the screenshots.

| Surface | Viewport | Trigger | Horizontal overflow | Panel bottom |
|---|---|---|---|---|
| Preview feed, dark | 320 × 568 | 44 × 44 | 0px | 552px |
| Preview feed, dark | 390 × 900 | 44 × 44 | 0px | 566.39px |
| Preview feed, light | 1440 × 900 | 44 × 44 | 0px | 575.89px |
| Landing, light | 320 × 568 | 44 × 44 | 0px | 552px |

On short screens the panel scrolls internally and its theme controls can receive
focus without scrolling the page. All three locales saved successfully and closed
the panel with focus on the trigger. An invalid locale retained Portuguese,
announced the error and focused a language button. Dark theme survived reload.
The runtime clipping detector reported no findings for the open mobile panel.
These are geometry and functional checks, not observed usability research.

The 320px check also exposed a landing grid min-content overflow. Its single
column now permits shrinking, and the narrow heading can wrap long words.

## Review corrections

The frontend specialist found that a saved feed window exceeding the existing
fifty-page cap could offer only a permanently failing Retry. The recovery state
now also offers “View latest”, which explicitly discards the saved range/anchor
and makes a fresh first-page request. It never reveals stale cached rows or raises
the cap. A focused helper regression covers the bounded failure and fresh read.
A [synthetic browser round-trip](account-menu-2026-12-11/feed-recovery.json) also
opened a reader, returned through the real link, exhausted exactly fifty pages,
then recovered through the actual button with one `/api/articles` request and
only the new record displayed. A follow-up keyboard check activates the recovery
button with Enter and confirms focus moves to the Publications heading after
loading; the removed button no longer leaves focus on the document body.
The fixture honored abort signals and did not
write to the database or invoke a provider.

The earlier Preferences/gear report is explicitly historical and points to this
report; its old screenshots have not been relabeled as current evidence.

## Design assessment

The business variable is access to reader preferences without crowding the news
header. Landing remains an introduction; feed and article pages remain reading
surfaces; the fictional preview remains an isolated demonstration. No new route
classification or business behavior is introduced. The person icon is a deliberate
user-requested tradeoff: less header text, with a localized accessible name and
an explicit Account heading once opened. Disabled account entries remain a small
cost until accounts exist; they are grouped in the panel instead of occupying the
header. No new dependency, decorative animation or wrapper abstraction was added.

Visant copy and motion checks reported no findings. The screen was also inspected
visually; passing scanners alone does not establish usability. Author assessment:
8/10 for this bounded header/menu surface. Remaining questions are discoverability
in real reader use and replacement of disabled account entries when auth ships.
The whole product is not being scored from this menu.
