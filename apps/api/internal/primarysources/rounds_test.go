package primarysources

import "testing"

func TestBalanceTakesCategoriesInTurn(t *testing.T) {
	var all []candidate
	for i := range 10 {
		all = append(all, candidate{id: int64(100 - i), category: "cs.LG"})
	}
	all = append(all, candidate{id: 5, category: "cs.CR"}, candidate{id: 4, category: "cs.SE"}, candidate{id: 3, category: "cs.CR"})
	got := balance(all, 6)
	var ids []int64
	counts := map[string]int{}
	for _, c := range got {
		ids = append(ids, c.id)
		counts[c.category]++
	}
	if len(got) != 6 || counts["cs.CR"] != 2 || counts["cs.SE"] != 1 || counts["cs.LG"] != 3 {
		t.Fatalf("unbalanced pick: %v %v", ids, counts)
	}
	if got[0].id != 5 || got[1].id != 100 || got[2].id != 4 {
		t.Fatalf("order: %v", ids)
	}
	if len(balance(all, 100)) != len(all) || len(balance(nil, 5)) != 0 {
		t.Fatal("limits")
	}
}
