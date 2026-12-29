package storygroups

import (
	"context"
	"slices"
	"sort"
	"time"
)

// Window bounds how far apart two stories' dates may be to group them.
const Window = 48 * time.Hour

// Story is a published news item in the comparison corpus.
type Story struct {
	ID       int64
	SourceID string
	// At is the date the card shows; Collected orders who came first.
	At, Collected time.Time
	Text          Text
	// Primary is the story this one is already grouped under, or 0.
	Primary int64
	// Groupable marks stories recent enough to join a group now; older ones
	// only serve as primaries and as word statistics.
	Groupable bool
	// Official marks a company's own announcement (ADR 0059), which leads
	// any group it belongs to.
	Official bool
}

// Link groups Duplicate under Primary.
type Link struct {
	Duplicate, Primary int64
	Similarity         float64
}

// Promotion makes Official the primary of the group Former leads: Former
// and its other reports move under Official. Grouped is true when Official
// was already one of Former's reports.
type Promotion struct {
	Official, Former int64
	Similarity       float64
	Grouped          bool
}

// Group returns new links for groupable, ungrouped stories. Each joins the
// most similar earlier story that is within Window, is not itself grouped
// under another and whose group shares no source and no conflicting
// Identifiers with it, when the similarity reaches Threshold. An official
// story leads its group whatever the collection order (issue #222): reports
// may join one collected after them, and one that matches, or already
// belongs to, a group led by an outlet is returned as a Promotion that moves
// that group under it. Otherwise a primary stays the primary. It stops when
// ctx ends.
func Group(ctx context.Context, stories []Story) ([]Link, []Promotion, error) {
	sorted := append([]Story{}, stories...)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].Collected.Equal(sorted[j].Collected) {
			return sorted[i].Collected.Before(sorted[j].Collected)
		}
		return sorted[i].ID < sorted[j].ID
	})
	texts := make([]Text, len(sorted))
	// sources and ids hold every grouped report's source and Identifiers,
	// by primary, so a group never repeats a source or mixes identifiers.
	sources := map[int64]map[string]bool{}
	ids := map[int64][][]string{}
	join := func(primary int64, s Story) {
		if sources[primary] == nil {
			sources[primary] = map[string]bool{}
		}
		sources[primary][s.SourceID] = true
		ids[primary] = append(ids[primary], s.Text.IDs)
	}
	for i, s := range sorted {
		texts[i] = s.Text
		if s.Primary != 0 {
			join(s.Primary, s)
		}
	}
	vectors := Vectors(texts)
	grouped := make([]bool, len(sorted))
	index := make(map[int64]int, len(sorted))
	for i, s := range sorted {
		grouped[i] = s.Primary != 0
		index[s.ID] = i
	}
	var links []Link
	var promotions []Promotion
	// members lists a story's group: its own source and identifiers plus
	// those of every report it leads.
	groupSources := func(x Story) map[string]bool {
		out := map[string]bool{x.SourceID: true}
		for source := range sources[x.ID] {
			out[source] = true
		}
		return out
	}
	groupIDs := func(x Story) [][]string { return append([][]string{x.Text.IDs}, ids[x.ID]...) }
	// compatible reports whether two groups may become one: no source twice
	// and no conflicting identifiers between any of their stories.
	compatible := func(a, b Story) bool {
		bs := groupSources(b)
		for source := range groupSources(a) {
			if bs[source] {
				return false
			}
		}
		bi := groupIDs(b)
		for _, x := range groupIDs(a) {
			if slices.ContainsFunc(bi, func(y []string) bool { return conflicts(x, y) }) {
				return false
			}
		}
		return true
	}
	// promote moves the group led by sorted[former] under sorted[official],
	// which keeps any reports it already leads.
	promote := func(official, former int, score float64, alreadyGrouped bool) {
		o, f := sorted[official].ID, sorted[former].ID
		join(o, sorted[former])
		for source := range sources[f] {
			sources[o][source] = true
		}
		ids[o] = append(ids[o], ids[f]...)
		delete(sources, f)
		delete(ids, f)
		grouped[official], grouped[former] = false, true
		for k := range links {
			if links[k].Primary == f {
				links[k].Primary = o
			}
		}
		promotions = append(promotions, Promotion{Official: o, Former: f, Similarity: score, Grouped: alreadyGrouped})
	}
	// Existing groups led by a non-official story take their first official
	// report as primary.
	for i, s := range sorted {
		former, ok := index[s.Primary]
		if !s.Official || !ok || sorted[former].Official || sorted[former].Primary != 0 || sources[s.Primary] == nil {
			continue
		}
		promote(i, former, Cosine(vectors[i], vectors[former]), true)
	}
	// Collection order decides the primary between outlets only: an official
	// story leads whatever the order, so a report may join an official story
	// collected after it, and an official story may take over the group of
	// an outlet collected after it. Rerunning converges after an interrupted
	// pass, since nothing depends on which pass made a link.
	for i, s := range sorted {
		leads := sources[s.ID] != nil
		if grouped[i] || !s.Groupable || (leads && !s.Official) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		best, score := -1, 0.0
		for j, p := range sorted {
			if j == i || grouped[j] || p.SourceID == s.SourceID || absDuration(s.At.Sub(p.At)) > Window {
				continue
			}
			pLeads := sources[p.ID] != nil
			switch {
			case leads:
				// An official primary only takes over outlets' groups.
				if p.Official || !pLeads {
					continue
				}
			case j > i && !(p.Official && !s.Official) && !(s.Official && !p.Official && pLeads):
				continue
			}
			if !compatible(s, p) {
				continue
			}
			if c := Cosine(vectors[i], vectors[j]); c > score {
				best, score = j, c
			}
		}
		if best >= 0 && score >= Threshold {
			if s.Official && !sorted[best].Official {
				promote(i, best, score, false)
				continue
			}
			grouped[i] = true
			join(sorted[best].ID, s)
			links = append(links, Link{Duplicate: s.ID, Primary: sorted[best].ID, Similarity: score})
		}
	}
	return links, promotions, nil
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
