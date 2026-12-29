package arxiv

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
)

var fixtureNow = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

// All titles, people and abstracts in these fixtures are fictional.
const fixtureEntry = `<entry><id>oai:arXiv.org:2612.00001v1</id>
<title>Synthetic database research</title><published>2026-12-11T00:00:00Z</published>
<updated>2026-12-12T00:00:00Z</updated>
<summary>arXiv:2612.00001v1 Announce Type: new
Abstract: A fictional abstract for isolated tests.</summary>
<dc:creator>Example, A., Example, B.</dc:creator>
<author><name>Example A</name></author><author><name>Example B</name></author>
<category term="cs.DB"/><category term="cs.CR"/>
<arxiv:primary_category term="cs.DB"/><arxiv:announce_type>new</arxiv:announce_type>
<dc:rights>https://creativecommons.org/licenses/by/4.0/</dc:rights>
<arxiv:DOI>10.0000/synthetic</arxiv:DOI><arxiv:journal_reference>Synthetic fixture only</arxiv:journal_reference>
<link rel="alternate" href="https://arxiv.org/abs/2612.00001"/>
<link rel="related" href="https://arxiv.org/pdf/2612.00001"/></entry>`

func fixtureFeed(entries string) []byte {
	return []byte(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:arxiv="http://arxiv.org/schemas/atom" xmlns:dc="http://purl.org/dc/elements/1.1/"><updated>2026-12-12T00:00:00Z</updated>` + entries + `</feed>`)
}

func TestAnnouncementMetadataAndIdentity(t *testing.T) {
	batch, err := Parse(fixtureFeed(fixtureEntry), fixtureNow)
	if err != nil || len(batch.Items) != 1 || batch.Rejected != 0 {
		t.Fatalf("parse: %+v %v", batch, err)
	}
	item := batch.Items[0]
	m := item.Research
	if item.ExternalID != "2612.00001" || item.URL != "https://arxiv.org/abs/2612.00001" || item.Language != "und" || item.Published != nil || item.Updated != nil {
		t.Fatal("identity, language or announcement semantics lost")
	}
	if m.Version != 1 || m.Abstract != "A fictional abstract for isolated tests." || len(m.Authors) != 2 || m.Creator != "Example, A., Example, B." || m.PrimaryCategory != "cs.DB" || len(m.Categories) != 2 || m.DOI != "10.0000/synthetic" || m.LicenseURL == "" || m.JournalReference == "" || m.AnnouncedAt.Day() != 11 || m.EntryGeneratedAt.Day() != 12 {
		t.Fatalf("lost metadata: %+v", m)
	}
	replacement := strings.ReplaceAll(fixtureEntry, "v1", "v3")
	replacement = strings.ReplaceAll(replacement, ">new<", ">replace-cross<")
	replacement = strings.ReplaceAll(replacement, "Type: new", "Type: replace-cross")
	batch, err = Parse(fixtureFeed(fixtureEntry+replacement+fixtureEntry), fixtureNow)
	if err != nil || len(batch.Items) != 1 || batch.Duplicates != 2 || batch.Items[0].Research.Version != 3 {
		t.Fatalf("cross-list/replacement duplicated paper: %+v %v", batch, err)
	}
}

func TestLanguageComesFromTextWithoutChangingTheAbstract(t *testing.T) {
	for _, tc := range []struct{ language, text string }{
		{"en", "We propose a method for the detection of anomalies in the logs of distributed systems. The approach is evaluated on three datasets and it outperforms the baselines that are used in practice."},
		{"pt", "Este trabalho propõe um método para a detecção de anomalias em registros de sistemas distribuídos. A abordagem é avaliada em três conjuntos de dados e supera os métodos que são usados na prática, com resultados mais estáveis."},
		{"es", "Este trabajo propone un método para la detección de anomalías en los registros de sistemas distribuidos. El enfoque se evalúa con tres conjuntos de datos y supera a los métodos que se usan en la práctica, con resultados más estables."},
		{"und", "LLM agents, RAG, GPU kernels: benchmarks."},
	} {
		t.Run(tc.language, func(t *testing.T) {
			entry := strings.Replace(fixtureEntry, "A fictional abstract for isolated tests.", tc.text, 1)
			batch, err := Parse(fixtureFeed(entry), fixtureNow)
			if err != nil || len(batch.Items) != 1 {
				t.Fatalf("parse: %+v %v", batch, err)
			}
			item := batch.Items[0]
			if item.Language != tc.language || item.Summary != tc.text || item.Research.Abstract != tc.text {
				t.Fatalf("language or source text: %+v", item)
			}
		})
	}
}

func TestAbstractIsSeparateAndUnknownFieldsStayUnknown(t *testing.T) {
	abstract := strings.Repeat("é", 1400)
	entry := strings.Replace(fixtureEntry, "A fictional abstract for isolated tests.", abstract, 1)
	entry = strings.Replace(entry, `<author><name>Example A</name></author><author><name>Example B</name></author>`, "", 1)
	entry = strings.Replace(entry, `<arxiv:primary_category term="cs.DB"/>`, "", 1)
	batch, err := Parse(fixtureFeed(entry), fixtureNow)
	if err != nil || len(batch.Items) != 1 {
		t.Fatalf("%+v %v", batch, err)
	}
	item := batch.Items[0]
	if item.Research.Abstract != abstract || len([]rune(item.Summary)) != 1000 || len(item.Research.Authors) != 0 || item.Research.PrimaryCategory != "" || item.Author != "Example, A., Example, B." {
		t.Fatal("abstract truncated or missing structure invented")
	}
}

func TestRejectMalformedOrUnselectedEntries(t *testing.T) {
	for name, entry := range map[string]string{
		"identity":              strings.ReplaceAll(fixtureEntry, "2612.00001v1", "2612.00001"),
		"preamble identity":     strings.Replace(fixtureEntry, "arXiv:2612.00001v1", "arXiv:2612.99999v1", 1),
		"announcement mismatch": strings.Replace(fixtureEntry, "Type: new", "Type: cross", 1),
		"foreign link":          strings.ReplaceAll(fixtureEntry, "https://arxiv.org/abs/", "https://example.test/abs/"),
		"future date":           strings.ReplaceAll(fixtureEntry, "2026-12-11", "2099-12-11"),
		"unselected":            strings.ReplaceAll(strings.ReplaceAll(fixtureEntry, "cs.DB", "math.AG"), "cs.CR", "math.AG"),
		"oversized abstract":    strings.Replace(fixtureEntry, "A fictional abstract for isolated tests.", strings.Repeat("x", articles.MaxAbstractCharacters+1), 1),
	} {
		t.Run(name, func(t *testing.T) {
			batch, err := Parse(fixtureFeed(entry), fixtureNow)
			if err != nil || len(batch.Items) != 0 || batch.Rejected != 1 {
				t.Fatalf("accepted: %+v %v", batch, err)
			}
		})
	}
	for _, body := range [][]byte{[]byte(`<feed/>`), []byte(`<broken`), []byte(strings.Repeat("x", MaxFeedBytes+1)), fixtureFeed(strings.Repeat(fixtureEntry, MaxEntries+1))} {
		if _, err := Parse(body, fixtureNow); err == nil {
			t.Fatal("invalid feed accepted")
		}
	}
}

// A full announcement (arXiv's 2,000-entry ceiling with real-sized
// abstracts) is larger than 2 MiB and must still be accepted (#134).
func TestParseAcceptsAFullAnnouncement(t *testing.T) {
	var entries strings.Builder
	abstract := "Abstract: " + strings.Repeat("A fictional abstract for isolated tests. ", 45)
	for n := range MaxEntries {
		id := fmt.Sprintf("2612.%05d", n+1)
		entry := strings.ReplaceAll(fixtureEntry, "2612.00001", id)
		entries.WriteString(strings.Replace(entry, "Abstract: A fictional abstract for isolated tests.", abstract, 1))
	}
	body := fixtureFeed(entries.String())
	if len(body) <= 4<<20 {
		t.Fatalf("fixture is only %d bytes", len(body))
	}
	batch, err := Parse(body, fixtureNow)
	if err != nil || len(batch.Items) != MaxEntries || batch.Rejected != 0 {
		t.Fatalf("%d items, %d rejected, %v", len(batch.Items), batch.Rejected, err)
	}
}

func TestPaperIdentifiers(t *testing.T) {
	for _, id := range []string{"0704.0001", "1412.9999", "1501.00001", "2612.00001", "cs/9901001", "math.AG/0601001"} {
		if !articles.ValidPaperID(id) {
			t.Fatalf("valid ID rejected: %s", id)
		}
	}
	for _, id := range []string{"0703.0001", "1412.00001", "1501.0001", "2612.00000", "2613.00001", "../2612.00001", "2612.00001v1"} {
		if articles.ValidPaperID(id) {
			t.Fatalf("invalid ID accepted: %s", id)
		}
	}
}

func TestConflictingDuplicatePaperIsRejectedRegardlessOfOrder(t *testing.T) {
	conflict := strings.Replace(fixtureEntry, "A fictional abstract for isolated tests.", "A conflicting synthetic abstract.", 1)
	longOriginal := strings.Replace(fixtureEntry, "A fictional abstract for isolated tests.", strings.Repeat("x", 1000)+"original ending", 1)
	longConflict := strings.Replace(longOriginal, "original ending", "conflicting ending", 1)
	for _, entries := range []string{fixtureEntry + conflict, conflict + fixtureEntry, fixtureEntry + conflict + fixtureEntry, longOriginal + longConflict, longConflict + longOriginal} {
		batch, err := Parse(fixtureFeed(entries), fixtureNow)
		if err != nil || len(batch.Items) != 0 || batch.Rejected != 1 {
			t.Fatalf("ambiguous duplicate accepted: %+v %v", batch, err)
		}
		if len(batch.Items)+batch.Rejected+batch.Duplicates != strings.Count(entries, "<entry>") {
			t.Fatal("ambiguous entries lost from batch totals")
		}
	}
	newer := strings.ReplaceAll(fixtureEntry, "v1", "v2")
	for _, entries := range []string{fixtureEntry + conflict + newer, newer + conflict + fixtureEntry} {
		batch, err := Parse(fixtureFeed(entries), fixtureNow)
		if err != nil || len(batch.Items) != 1 || batch.Items[0].Research.Version != 2 || batch.Rejected != 0 {
			t.Fatalf("valid newer version lost: %+v %v", batch, err)
		}
		if len(batch.Items)+batch.Rejected+batch.Duplicates != 3 {
			t.Fatal("superseded entries lost from batch totals")
		}
	}
	newerConflict := strings.Replace(newer, "A fictional abstract for isolated tests.", "Conflicting higher-version abstract.", 1)
	for _, entries := range []string{newer + newerConflict + fixtureEntry, fixtureEntry + newerConflict + newer} {
		batch, err := Parse(fixtureFeed(entries), fixtureNow)
		if err != nil || len(batch.Items) != 0 || batch.Rejected != 1 || batch.Duplicates != 2 {
			t.Fatalf("higher conflict accounting: %+v %v", batch, err)
		}
	}
}
