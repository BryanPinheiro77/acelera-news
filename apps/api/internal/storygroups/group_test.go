package storygroups

import (
	"reflect"
	"testing"
	"time"
)

func TestTokensFoldAccentsAndDropStopwordsAndPlurals(t *testing.T) {
	got := Tokens("Vazamento de dados da Nestlé expõe 1 milhão de contas; ataques à USPS")
	want := []string{"vazamento", "dado", "nestle", "expoe", "milhao", "conta", "ataque", "usps"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
}

var base = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func story(id int64, source string, hours int, title, summary string) Story {
	at := base.Add(time.Duration(hours) * time.Hour)
	return Story{ID: id, SourceID: source, At: at, Collected: at, Groupable: true,
		Text: Text{Title: Tokens(title), Summary: Tokens(summary)}}
}

// Real production pairs (2026-12-23) plus unrelated stories for word statistics.
func corpus() []Story {
	return []Story{
		story(1, "bleepingcomputer", 0, "Operadora ferroviária europeia Eurostar divulga vazamento de dados",
			"A Eurostar informou clientes sobre um vazamento de dados em um fornecedor."),
		story(2, "therecord", 3, "Operadora ferroviária Eurostar divulga violação de dados envolvendo fornecedora",
			"A Eurostar disse que dados de clientes foram expostos em um fornecedor."),
		story(3, "techcrunch", 1, "Diretor de ‘Dune’ diz que ‘não há IA no filme’",
			"O cineasta afirmou que nenhuma cena usou inteligência artificial."),
		story(4, "mobiletime", 2, "IA é o nosso killer app, diz diretor da MediaTek",
			"O executivo falou sobre chips para celulares com recursos de inteligência artificial."),
		story(5, "tecnoblog", 4, "TikTok recebe multa recorde na Europa", "A Comissão Europeia multou o TikTok."),
		story(6, "securityweek", 5, "Ivanti interrompe ITSM Cloud após ciberataque", "A Ivanti tirou serviços do ar."),
		story(7, "infoq", 6, "Kubernetes 2.0 traz novo agendador", "A versão muda o agendador de pods."),
	}
}

func TestGroupJoinsTheSameEventAcrossSourcesOnly(t *testing.T) {
	links := Group(corpus())
	if len(links) != 1 || links[0].Duplicate != 2 || links[0].Primary != 1 || links[0].Similarity < Threshold {
		t.Fatalf("%+v", links)
	}
}

func TestGroupSkipsSameSourceOutsideWindowAndOld(t *testing.T) {
	for name, edit := range map[string]func(*Story){
		"same source":    func(s *Story) { s.SourceID = "bleepingcomputer" },
		"outside window": func(s *Story) { s.At = base.Add(Window + time.Hour) },
		"not groupable":  func(s *Story) { s.Groupable = false },
	} {
		stories := corpus()
		edit(&stories[1])
		if links := Group(stories); len(links) != 0 {
			t.Fatalf("%s: %+v", name, links)
		}
	}
}

func TestGroupKeepsExistingGroupsAndOneLevel(t *testing.T) {
	stories := corpus()
	// A third report of the Eurostar breach, collected last.
	third := story(8, "securityweek", 7, "Eurostar divulga vazamento de dados de fornecedor ferroviário",
		"A operadora Eurostar disse que dados de clientes vazaram em um fornecedor.")
	stories = append(stories, third)
	links := Group(stories)
	if len(links) != 2 || links[0].Primary != 1 || links[1].Primary != 1 {
		t.Fatalf("new reports join the primary, never a grouped report: %+v", links)
	}
	// Already grouped: nothing changes, and the primary is never grouped later.
	stories[1].Primary, stories[7].Primary = 1, 1
	stories[0].Collected = base.Add(10 * time.Hour)
	if links := Group(stories); len(links) != 0 {
		t.Fatalf("%+v", links)
	}
}

func TestCosineOfEmptyTextIsZero(t *testing.T) {
	v := Vectors([]Text{{}, {Title: []string{"eurostar"}}})
	if c := Cosine(v[0], v[1]); c != 0 {
		t.Fatal(c)
	}
}
