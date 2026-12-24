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
}

// Link groups Duplicate under Primary.
type Link struct {
	Duplicate, Primary int64
	Similarity         float64
}

// Group returns new links for groupable, ungrouped stories. Each joins the
// most similar story that was collected before it, is within Window, is not
// itself grouped under another and whose group has no story from the same
// source, when the similarity reaches Threshold and its Identifiers conflict
// with no story in that group. A story that already leads a group stays its primary. Existing
// links are never changed. It stops when ctx ends.
func Group(ctx context.Context, stories []Story) ([]Link, error) {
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
	for i, s := range sorted {
		grouped[i] = s.Primary != 0
	}
	var links []Link
	for i, s := range sorted {
		if grouped[i] || !s.Groupable || sources[s.ID] != nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		best, score := -1, 0.0
		for j := range i {
			p := sorted[j]
			if grouped[j] || p.SourceID == s.SourceID || sources[p.ID][s.SourceID] ||
				absDuration(s.At.Sub(p.At)) > Window || conflicts(s.Text.IDs, p.Text.IDs) ||
				slices.ContainsFunc(ids[p.ID], func(member []string) bool { return conflicts(s.Text.IDs, member) }) {
				continue
			}
			if c := Cosine(vectors[i], vectors[j]); c > score {
				best, score = j, c
			}
		}
		if best >= 0 && score >= Threshold {
			grouped[i] = true
			join(sorted[best].ID, s)
			links = append(links, Link{Duplicate: s.ID, Primary: sorted[best].ID, Similarity: score})
		}
	}
	return links, nil
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
