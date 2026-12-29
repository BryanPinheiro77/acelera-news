package storygroups

import (
	"context"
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

func TestTokensKeepVersionsAndIdentifiersWhole(t *testing.T) {
	got := Tokens("GPT-6.2 corrige CVE-2026-12345 em 1,5 milhão de apps; Firefox 140")
	want := []string{"gpt", "6.2", "corrige", "cve", "2026-12345", "1,5", "milhao", "apps", "firefox", "140"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	ids := Identifiers("OpenAI lança GPT-6.2 e o4 para 26 milhões e 1,5 mil usuários", "Corrige a CVE-2026-12345 e outras 30 falhas.")
	if want := []string{"6.2", "o4", "cve-2026-12345"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("title numbers but not quantities, and CVEs: %q", ids)
	}
}

func TestGroupKeepsDifferentVersionsNumbersAndCVEsApart(t *testing.T) {
	for name, titles := range map[string][2]string{
		"versions":  {"OpenAI lança GPT-6.2 para programadores", "OpenAI lança GPT-6.3 para programadores"},
		"numbers":   {"Kubernetes 140 traz novo agendador de pods", "Kubernetes 141 traz novo agendador de pods"},
		"CVEs":      {"Ivanti corrige falha crítica CVE-2026-1111 no EPMM", "Ivanti corrige falha crítica CVE-2026-2222 no EPMM"},
		"one digit": {"Meta lança Llama 3 para programadores", "Meta lança Llama 4 para programadores"},
	} {
		stories := append(corpus(), story(101, "fonte-a", 8, titles[0], "Detalhes do anúncio."),
			story(102, "fonte-b", 9, titles[1], "Detalhes do anúncio."))
		for _, l := range group(t, stories) {
			if l.Duplicate == 102 {
				t.Fatalf("%s: %+v", name, l)
			}
		}
	}
	// Reports round quantities differently; they are the same event.
	stories := append(corpus(), story(101, "fonte-a", 8, "Vazamento na Quest expõe dados de 2,45 milhões de pacientes", "Detalhes do vazamento."),
		story(102, "fonte-b", 9, "Quest diz que vazamento afeta mais de 2,4 milhões de pacientes", "Detalhes do vazamento."))
	if links := group(t, stories); len(links) != 2 || links[1].Duplicate != 102 {
		t.Fatalf("quantities: %+v", links)
	}
	// A title that omits the version is still the same event.
	stories = append(corpus(), story(101, "fonte-a", 8, "OpenAI lança GPT-6.2 para programadores", "Detalhes do anúncio."),
		story(102, "fonte-b", 9, "OpenAI lança novo GPT para programadores", "Detalhes do anúncio."))
	if links := group(t, stories); len(links) != 2 || links[1].Duplicate != 102 || links[1].Primary != 101 {
		t.Fatalf("%+v", links)
	}
}

// A report may omit the version, but one group never holds two conflicting
// versions, in one pass or across passes.
func TestGroupNeverMixesConflictingIdentifiers(t *testing.T) {
	generic := story(101, "fonte-a", 8, "OpenAI lança modelo GPT para programadores", "Detalhes do anúncio.")
	v62 := story(102, "fonte-b", 9, "OpenAI lança GPT-6.2 para programadores", "Detalhes do anúncio.")
	v63 := story(103, "fonte-c", 10, "OpenAI lança GPT-6.3 para programadores", "Detalhes do anúncio.")
	links := group(t, append(corpus(), generic, v62, v63))
	if len(links) != 2 || links[1].Duplicate != 102 || links[1].Primary != 101 {
		t.Fatalf("one pass: %+v", links)
	}
	v62.Primary = 101
	if links := group(t, append(corpus(), generic, v62, v63)); len(links) != 1 || links[0].Duplicate != 2 {
		t.Fatalf("a later pass: %+v", links)
	}
}

func TestGroupNeverRepeatsASourceWithinAGroup(t *testing.T) {
	stories := corpus()
	// therecord already reported the Eurostar breach under story 1; its
	// follow-up must not join the same group.
	stories[1].Primary = 1
	follow := story(8, "therecord", 7, "Eurostar divulga vazamento de dados de fornecedor ferroviário",
		"A operadora Eurostar disse que dados de clientes vazaram em um fornecedor.")
	if links := group(t, append(stories, follow)); len(links) != 0 {
		t.Fatalf("%+v", links)
	}
}

func TestGroupStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := Group(ctx, corpus()); err == nil {
		t.Fatal("cancelled pass returned links")
	}
}

func group(t *testing.T, stories []Story) []Link {
	t.Helper()
	links, promotions, err := Group(context.Background(), stories)
	if err != nil || len(promotions) != 0 {
		t.Fatal(promotions, err)
	}
	return links
}

// Official announcements lead their group (issue #222).
func TestOfficialStoryLeadsItsGroup(t *testing.T) {
	outlet := story(101, "thenewstack", 8, "GPT-6.2 Cyber da OpenAI agora corrige software sem o código-fonte", "A OpenAI apresentou o GPT-6.2 Cyber para segurança.")
	official := story(102, "openai", 9, "Apresentando o GPT-6.2 Cyber para segurança cibernética", "A OpenAI apresenta o GPT-6.2 Cyber para segurança.")
	official.Official = true
	late := story(103, "securityweek", 10, "OpenAI lança GPT-6.2 Cyber para corrigir software", "A OpenAI lançou o GPT-6.2 Cyber para segurança.")
	run := func(stories ...Story) ([]Link, []Promotion) {
		links, promotions, err := Group(context.Background(), append(corpus(), stories...))
		if err != nil {
			t.Fatal(err)
		}
		return links, promotions
	}
	// Ungrouped reports join the official story even when collected first.
	links, promotions := run(outlet, official, late)
	if len(promotions) != 0 || len(links) != 3 || links[1] != (Link{Duplicate: 101, Primary: 102, Similarity: links[1].Similarity}) ||
		links[2] != (Link{Duplicate: 103, Primary: 102, Similarity: links[2].Similarity}) {
		t.Fatalf("new: %+v %+v", promotions, links)
	}
	// An outlet's existing group, even one collected after the official
	// story, moves under it.
	early, ledLate := official, late
	early.Collected, early.At = outlet.Collected.Add(-time.Hour), outlet.At.Add(-time.Hour)
	ledLate.Primary = 101
	links, promotions = run(outlet, early, ledLate)
	if len(promotions) != 1 || promotions[0].Official != 102 || promotions[0].Former != 101 || promotions[0].Grouped || len(links) != 1 {
		t.Fatalf("earlier official: %+v %+v", promotions, links)
	}
	// After an interrupted pass promoted the official story but stored no
	// link for a report collected before it, the next pass adds that link.
	promoted, report := outlet, late
	promoted.Primary = 102
	report.Collected, report.At = official.Collected.Add(-30*time.Minute), official.At.Add(-30*time.Minute)
	links, promotions = run(promoted, official, report)
	if len(promotions) != 0 || len(links) != 2 || links[1] != (Link{Duplicate: 103, Primary: 102, Similarity: links[1].Similarity}) {
		t.Fatalf("recovery: %+v %+v", promotions, links)
	}
	// An official story that leads reports already takes over a separate
	// outlet group of the same event.
	second := story(104, "techcrunch", 11, "OpenAI apresenta GPT-6.2 Cyber para segurança", "A OpenAI apresentou o GPT-6.2 Cyber para segurança.")
	second.Primary = 102
	links, promotions = run(outlet, official, ledLate, second)
	if len(promotions) != 1 || promotions[0].Official != 102 || promotions[0].Former != 101 {
		t.Fatalf("merge: %+v %+v", promotions, links)
	}
	// An official story already grouped under the outlet is promoted, and the
	// outlet's other report follows.
	grouped, groupedLate := official, late
	grouped.Primary, groupedLate.Primary = 101, 101
	links, promotions = run(outlet, grouped, groupedLate)
	if len(promotions) != 1 || promotions[0].Official != 102 || promotions[0].Former != 101 || !promotions[0].Grouped || len(links) != 1 {
		t.Fatalf("existing: %+v %+v", promotions, links)
	}
	// A second official story never replaces an official primary.
	other := late
	other.SourceID, other.Official = "google-deepmind", true
	links, promotions = run(official, other)
	if len(promotions) != 0 || len(links) != 2 || links[1] != (Link{Duplicate: 103, Primary: 102, Similarity: links[1].Similarity}) {
		t.Fatalf("official primary: %+v %+v", promotions, links)
	}
}

var base = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func story(id int64, source string, hours int, title, summary string) Story {
	at := base.Add(time.Duration(hours) * time.Hour)
	return Story{ID: id, SourceID: source, At: at, Collected: at, Groupable: true,
		Text: Text{Title: Tokens(title), Summary: Tokens(summary), IDs: Identifiers(title, summary)}}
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
	links := group(t, corpus())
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
		if links := group(t, stories); len(links) != 0 {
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
	links := group(t, stories)
	if len(links) != 2 || links[0].Primary != 1 || links[1].Primary != 1 {
		t.Fatalf("new reports join the primary, never a grouped report: %+v", links)
	}
	// Already grouped: nothing changes, and the primary is never grouped later.
	stories[1].Primary, stories[7].Primary = 1, 1
	stories[0].Collected = base.Add(10 * time.Hour)
	if links := group(t, stories); len(links) != 0 {
		t.Fatalf("%+v", links)
	}
}

func TestCosineOfEmptyTextIsZero(t *testing.T) {
	v := Vectors([]Text{{}, {Title: []string{"eurostar"}}})
	if c := Cosine(v[0], v[1]); c != 0 {
		t.Fatal(c)
	}
}
