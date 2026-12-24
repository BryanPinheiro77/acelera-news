package storygroups

import (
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
// most similar story that was collected before it, comes from another
// source, is within Window and is not itself grouped under another, when
// the similarity reaches Threshold. A story that already leads a group stays
// its primary. Existing links are never changed.
func Group(stories []Story) []Link {
	sorted := append([]Story{}, stories...)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].Collected.Equal(sorted[j].Collected) {
			return sorted[i].Collected.Before(sorted[j].Collected)
		}
		return sorted[i].ID < sorted[j].ID
	})
	texts := make([]Text, len(sorted))
	leads := map[int64]bool{}
	for i, s := range sorted {
		texts[i] = s.Text
		if s.Primary != 0 {
			leads[s.Primary] = true
		}
	}
	vectors := Vectors(texts)
	grouped := make([]bool, len(sorted))
	for i, s := range sorted {
		grouped[i] = s.Primary != 0
	}
	var links []Link
	for i, s := range sorted {
		if grouped[i] || !s.Groupable || leads[s.ID] {
			continue
		}
		best, score := -1, 0.0
		for j := range i {
			p := sorted[j]
			if grouped[j] || p.SourceID == s.SourceID || absDuration(s.At.Sub(p.At)) > Window {
				continue
			}
			if c := Cosine(vectors[i], vectors[j]); c > score {
				best, score = j, c
			}
		}
		if best >= 0 && score >= Threshold {
			grouped[i] = true
			leads[sorted[best].ID] = true
			links = append(links, Link{Duplicate: s.ID, Primary: sorted[best].ID, Similarity: score})
		}
	}
	return links
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
