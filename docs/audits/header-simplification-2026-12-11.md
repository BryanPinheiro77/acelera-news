# Reading-header simplification

> Historical implementation and measurements from before the account-menu follow-up.
> The Preferences label/gear and deferred account entries below were superseded by
> [the person-icon account menu](account-menu-2026-12-11.md). Screenshots here retain
> their original scope; they do not depict the current header.

The [density audit](header-density-2026-12-10.md) is now implemented locally after
Bryan asked to continue with the recommended arrangement. [ADR 0016](../decisions/0016-reading-navigation-preferences.md)
records the decision. This follow-up keeps the selected identity, one rounded
header, custom System/Light/Dark behavior and existing preference lifecycle.

## Result

- Global Preferences contains the existing platform-language form and custom theme
  control, now with visible option labels. Inactive account buttons are deferred;
  future functional account access remains at the far right after Preferences.
- The preview uses two independent labeled selectors for subject and content type.
  IA + Papers demonstrates a valid intersection. A combination without fixtures
  shows an explicit fictional empty state and a reset action.
- Filters preserve temporary article-language choices when a record is hidden.
  Platform-language changes still clear those choices. Language controls name
  their action and keep original/demo attribution nearby.
- Preferences closes on Escape, outside pointer action or focus leaving the group.
  Escape and successful language submission restore trigger focus. Invalid language
  submission retains the current locale and focuses an available language action.
- Below 360px, the preference trigger uses a library gear with the same accessible
  name. Filter fields stack to expose long selected values. Targets are not shrunk
  to force a single row; the product logo also has a 44px target height.

## Measurements

Visible targets include the logo, preference trigger and two native selects;
controls inside the closed disclosure are excluded with `checkVisibility()`.
These are interface measurements, not observed reader-efficiency metrics.

| Viewport / route | Before header | Final header | Before active + inactive targets | Final active + inactive targets |
|---|---|---|---|---|
| 390px preview feed | 210.19px | 145px | 13 + 2 | 4 + 0 |
| 320px preview feed | 302.19px | 220px | 13 + 2 | 4 + 0 |
| 1440px preview feed | 76px | 89px | 13 + 2 | 4 + 0 |
| 390px live feed / reader | 110.19px | 76px | 5 + 2 | 2 + 0 |

At 320px the first layout fit the fields in 145px but clipped the native selected
subject text. The correction stacks both fields, preserving readability rather
than reporting the smaller but misleading height. The confirmed long subject
field was 254px wide and exposed “Desenvolvimento”. Desktop gains explicit labels
and a modest height increase while exposing fewer competing actions.

The preview's first headline moved from y525.40 to y460.21 at 390px, and from
y617.40 to y535.21 at 320px. These positions include the fictional-preview notice
and must not be presented as real published-feed measurements.

## Verification

- Frontend lint, typecheck, 15 behavior tests and production build passed locally.
  The additional test covers composing subject/type filters, empty intersections,
  clearing one dimension and preserving source records.
- The source detector gate ran all four checks with zero findings. Direct copy lint
  also passed. No detector code, baseline or ignore was changed.
- Browser inspection covered 320/390/768/1440px, light/dark appearances, closed
  preferences, and expanded preferences at a 568px viewport height. Confirmed menu
  bounds stayed within the viewport; no document overflow was found.
- PT/EN/ES preference actions restored focus to the trigger and reset publication
  overrides. Escape restored focus; pointer and focus outside dismissed the menu.
- IA + Papers returned one fixture; Segurança + Papers returned none; clearing the
  filters restored all six and focused the subject selector. Hidden publication
  language choices survived filtering.
- Theme selection persisted through reload. A simulated reduced-motion media
  response changed the theme with zero root-animation calls, reusing the existing
  reveal guard. This is not a native device accessibility matrix.
- A controlled invalid form value exercised the existing server validation: error
  feedback stayed visible, the locale remained pt-BR and focus reached an enabled
  language action. A subsequent valid submission recovered.
- Runtime clipping scan on the mobile shell with Preferences open returned no
  candidates. An initial outside-click test targeted a heading under the intended
  popover and was rejected by the browser harness; clicking uncovered content
  verified dismissal instead. No product failure is inferred from that harness case.

No backend, database, provider, source admission or publication behavior changed.
Production topic semantics/query URLs remain issue #11. Account implementation
remains #17. Optional controls still do not imply translation availability.
Native screen readers, cross-browser/device coverage, enlarged-text behavior and
production performance remain unverified. Existing feed-return behavior was not
reimplemented or exhaustively retested in this navigation increment.

## Evidence

- [Final 390px preview](header-simplification-2026-12-11/feed-mobile-390.png)
- [Final 320px preview](header-simplification-2026-12-11/feed-mobile-320.png)
- [Expanded preferences at 320px](header-simplification-2026-12-11/preferences-mobile-320.png)
- [Browser measurements and interaction results](header-simplification-2026-12-11/measurements.json)

The new changes remain local; the earlier push approval does not authorize another
push or update of PR #36.
