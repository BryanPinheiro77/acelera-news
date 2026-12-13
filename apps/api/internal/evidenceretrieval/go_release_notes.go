package evidenceretrieval

import (
	"crypto/sha256"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"golang.org/x/net/html"
)

// A trusted review authorizes one complete, project-authored paragraph in this
// exact HTML body. Binding the entire body also invalidates the approval when
// surrounding caveats change, even if the selected paragraph is unchanged.
type goParagraphApproval struct {
	url        string
	bodyDigest [sha256.Size]byte
	headingID  string
	paragraph  int // Zero-based among direct sibling paragraphs before the next heading.
	rights     excerptRights
}

func extractGoReleaseParagraph(doc directDocument, approval goParagraphApproval) (excerptDocument, error) {
	target, err := sources.EvidenceFor("go", doc.observation.FinalURL)
	if err != nil {
		return excerptDocument{}, ErrLocation
	}
	if target.DocumentType != "release_notes" {
		return excerptDocument{}, errLinkOnly
	}
	if len(doc.body) > maxNormalizedBytes {
		return excerptDocument{}, errBodyLimit
	}
	if doc.mediaType != "text/html" || !utf8.ValidString(doc.body) {
		return excerptDocument{}, errResponse
	}
	if approval.url != target.URL || approval.bodyDigest != sha256.Sum256([]byte(doc.body)) {
		return excerptDocument{}, ErrPermission
	}
	if !metadataLabel(approval.headingID, 120) || approval.paragraph < 0 {
		return excerptDocument{}, errSection
	}

	page, err := html.Parse(strings.NewReader(doc.body))
	if err != nil {
		return excerptDocument{}, errResponse
	}
	main := nodeWithID(page, "main-content")
	if !visibleElement(main, "main") {
		return excerptDocument{}, errSection
	}
	var article *html.Node
	for child := range main.ChildNodes() {
		if child.Type != html.ElementNode || child.Data != "article" {
			continue
		}
		if article != nil || !visibleElement(child, "article") {
			return excerptDocument{}, errSection
		}
		article = child
	}
	if article == nil {
		return excerptDocument{}, errSection
	}

	version := strings.TrimPrefix(target.URL, "https://go.dev/doc/go")
	anchor := nodeWithID(article, approval.headingID)
	if anchor == nil || anchor.Parent != article || !heading(anchor) ||
		anchor.Data == "h1" || !visibleElement(anchor, anchor.Data) {
		return excerptDocument{}, errSection
	}
	foundTitle := false
	for child := range article.ChildNodes() {
		if child.Type == html.ElementNode && child.Data == "h1" {
			if foundTitle || plainProse(child) != "Go "+version+" Release Notes" {
				return excerptDocument{}, errSection
			}
			foundTitle = true
		}
		if child == anchor && !foundTitle {
			return excerptDocument{}, errSection
		}
	}

	index := 0
	for node := anchor.NextSibling; node != nil && !heading(node); node = node.NextSibling {
		if node.Type != html.ElementNode || node.Data != "p" {
			continue
		}
		if index == approval.paragraph {
			text := plainProse(node)
			if text == "" {
				return excerptDocument{}, errSection
			}
			if !boundedExcerptField(text, maxExcerptRunes) {
				return excerptDocument{}, errExcerptLimit
			}
			return excerptDocument{project: target.Project, observation: doc.observation, text: text,
				sections: []extractedSection{{
					kind: goChange, id: approval.headingID, version: version, end: len(text),
					projectOwned: true, complete: true, rights: approval.rights,
				}},
			}, nil
		}
		index++
	}
	return excerptDocument{}, errSection
}

func nodeWithID(root *html.Node, id string) *html.Node {
	var match *html.Node
	for node := range root.Descendants() {
		for _, attr := range node.Attr {
			if attr.Namespace == "" && attr.Key == "id" && attr.Val == id {
				if match != nil {
					return nil
				}
				match = node
			}
		}
	}
	return match
}

func heading(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}
	switch node.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	default:
		return false
	}
}

func visibleElement(node *html.Node, tag string) bool {
	if node == nil || node.Type != html.ElementNode || node.Namespace != "" || node.Data != tag {
		return false
	}
	for _, attr := range node.Attr {
		switch attr.Key {
		case "hidden", "aria-hidden", "style":
			return false
		}
	}
	return true
}

// Keep inline identifiers and link labels, without following links. Reject the
// entire paragraph if a non-prose child would otherwise be silently omitted.
func plainProse(node *html.Node) string {
	if !visibleElement(node, node.Data) {
		return ""
	}
	var text strings.Builder
	for child := range node.Descendants() {
		switch child.Type {
		case html.TextNode:
			text.WriteString(child.Data)
		case html.CommentNode:
		case html.ElementNode:
			if !visibleElement(child, child.Data) {
				return ""
			}
			switch child.Data {
			case "a", "em", "strong":
			case "code":
				// Read identifiers only. Whitespace in code may be significant.
				value := child.FirstChild
				if value == nil || value != child.LastChild || value.Type != html.TextNode ||
					strings.ContainsFunc(value.Data, unicode.IsSpace) {
					return ""
				}
			default:
				return ""
			}
		default:
			return ""
		}
	}
	return strings.Join(strings.Fields(text.String()), " ")
}
