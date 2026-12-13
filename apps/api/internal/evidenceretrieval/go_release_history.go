package evidenceretrieval

import (
	"regexp"
	"time"
)

// This shape covers dated patch entries whose entire release context is in
// one paragraph. It leaves headings and linked release notes for discovery.
var goHistoryEntry = regexp.MustCompile(`^go(1\.[0-9]+\.[1-9][0-9]*) \((released|planned for) ([1-9][0-9]{3}-[0-9]{2}-[0-9]{2})\) .+`)

type goHistoryApproval struct {
	goHTMLApproval
	entryID string
}

func extractGoHistoryEntry(doc directDocument, approval goHistoryApproval) (excerptDocument, error) {
	article, err := approvedGoArticle(doc, approval.goHTMLApproval, "release_history")
	if err != nil {
		return excerptDocument{}, err
	}
	if !metadataLabel(approval.entryID, 64) {
		return excerptDocument{}, errSection
	}
	entry := nodeWithID(article, approval.entryID)
	if !visibleElement(entry, "p") || entry.Parent != article {
		return excerptDocument{}, errSection
	}
	foundTitle := false
	for child := range article.ChildNodes() {
		if heading(child) && child.Data == "h1" {
			if foundTitle || plainProse(child) != "Release History" {
				return excerptDocument{}, errSection
			}
			foundTitle = true
		}
		if child == entry && !foundTitle {
			return excerptDocument{}, errSection
		}
	}
	text := plainProse(entry)
	if text == "" {
		return excerptDocument{}, errSection
	}
	if !boundedExcerptField(text, maxExcerptRunes) {
		return excerptDocument{}, errExcerptLimit
	}
	match := goHistoryEntry.FindStringSubmatch(text)
	if match == nil || approval.entryID != "go"+match[1] {
		return excerptDocument{}, errSection
	}
	if _, err := time.Parse(time.DateOnly, match[3]); err != nil {
		return excerptDocument{}, errSection
	}
	dateKind := actualRelease
	if match[2] == "planned for" {
		dateKind = plannedRelease
	}
	return excerptDocument{
		project: "go", observation: doc.observation, text: text,
		sections: []extractedSection{{
			kind: goReleaseEntry, id: approval.entryID, version: match[1], dateKind: dateKind,
			end: len(text), projectOwned: true, complete: true, rights: approval.rights,
		}},
	}, nil
}
