# 0067 — Group duplicate stories by text similarity (stage 1)

- Status: Accepted and implemented.
- Date: 2026-12-24
- Issue: #212.

## Context and constraints

Several sources often report the same event. Ten days of production news
(209 stories, 2026-12-14 to 2026-12-24) held at least a dozen such pairs,
for example the Eurostar, Nestlé and Yazio breaches each reported by two
security outlets. An external review of the feed noticed duplicates among the first 20
cards. Different reports of one event are not exact duplicates (AGENTS.md):
each keeps its own source, link and wording, and none may be invented or
merged into new text.

Most stories are in English and are compared after translation. Translated
pt-BR titles and summaries were ready for every story of the last 48 hours.

## Options

| Option | Tradeoff |
| --- | --- |
| Title word overlap (Jaccard) | Simple; on the sample, real pairs scored 0.13–0.45 and unrelated ones up to 0.27, too close to separate. |
| TF-IDF cosine on the pt-BR title and summary, in Go | No provider cost; rare words such as company names carry the match. On the sample every pair at or above 0.35 was one event and the first unrelated pair scored 0.32. It misses reports worded very differently (TikTok, USPS). |
| AI event key per story | Catches reworded reports; costs provider calls and needs its own trust boundary. |

## Decision

Bryan chose on 2026-12-24 to group duplicates in two stages: text similarity
in Go now, an AI event key later. For display, he chose one card per event
that also lists the other reports.

- The `story_groups` worker stage runs every 5 minutes and calls no provider
  (`internal/storygroups`).
- It compares the published news of the last 7 days. Each story's text is its
  original title and summary when it is in Portuguese, otherwise its ready
  pt-BR translation, or the original until that is ready.
- Title words count twice as much as summary words; every word is weighted by
  its rarity in that corpus.
- A story collected in the last 48 hours joins the most similar earlier story
  when that story's group has no report from the same source, its date is
  within 48 hours and the similarity reaches 0.35. The earlier story must not
  itself be grouped.
- Identifiers veto a match: the numbers in a title, one digit included
  (versions such as "GPT-6.2" or "Llama 3", model numbers, years), and every
  CVE identifier in the title or summary. Two stories that each name an
  identifier the other lacks stay apart however alike their words read, and a
  story joins a group only if it conflicts with none of its reports, so a
  primary that omits the version never gathers two different versions. Quantities do not count, because
  reports round them differently ("2,45 milhões" and "2,4 milhões"). Words
  keep a dot, comma or hyphen between digits, so "6.2" and "6.3" differ.
- The first collected story stays the primary, unless the group holds an
  official announcement (an `Official` source, ADR 0059): Bryan chose on
  2026-12-25 that the company's own post leads its group (issue #222),
  whatever the collection order: reports may join an official story
  collected after them, and an official story that matches, or already
  belongs to, a group led by an outlet becomes its primary, the former
  primary and its reports moving under it in one transaction. Group sources
  and identifiers are checked across both groups. An official primary is
  never replaced, and a pass interrupted between promotion and links
  converges on the next one. Groups are one level deep, and apart from that promotion links
  are only added (`story_duplicates`). A story never moves to another group,
  and an old story never disappears later.
- Each link records the content version and hash of both stories when they
  were compared, and is stored only if both still match. Readers use
  `story_duplicates_current`, the links whose two stories still have that
  content: when either story changes, both stand alone again. The stale link
  is kept, so the changed story never joins another group.
- Feed lists (feed, topics, search, the legacy list and newsletter
  candidates) hide a grouped story while its primary is published. The
  primary's card and reading page list up to five other reports as "Também
  em", linking to each report's internal page, which links its original.
  Entries carry only the ID and a source name cut to 80 characters, so the
  list adds bounded bytes to each card whatever the reports' URLs are. A
  grouped story stays readable by its own link and lists its primary and the
  other reports.
- When the primary is withheld or withdrawn, the grouped stories return to
  the feed.

## Consequences

- Missing a duplicate is preferred to hiding a different event. Reworded
  reports and same-source repeats stay separate until stage 2.
- The threshold was tuned on one sample and is not a measured accuracy. With
  the identifier veto, the same sample still groups the 8 pairs found at or
  above 0.35 and no unrelated pair.
  Word statistics change as the corpus moves, so the same pair can score
  differently on later passes; existing links never change.
- Grouped stories still receive bodies and translations: they stay readable
  by link. Skipping them would save provider calls; that is a separate
  decision.
- Each feed row adds one bounded subquery for its reports, through the
  primary key and the `story_duplicates_primary` index.
