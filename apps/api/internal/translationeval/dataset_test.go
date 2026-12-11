package translationeval

import "testing"

func TestDatasetCoverageAndFrozenPlan(t *testing.T) {
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Prepare([]byte("Synthetic frozen prompt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Cases) != 24 || len(plan.Inputs) != 24 || !plan.Synthetic || plan.ProviderCallsEnabled {
		t.Fatal("evaluation corpus or safety flags changed")
	}
	changed, err := Prepare([]byte("Changed synthetic prompt"))
	if err != nil || plan.DatasetSHA256 != changed.DatasetSHA256 || plan.SchemaSHA256 != changed.SchemaSHA256 || plan.PromptSHA256 == changed.PromptSHA256 {
		t.Fatal("prompt/data identity not separated", err)
	}
	for i, c := range d.Cases {
		input := plan.Inputs[i]
		if input.CaseID != c.ID || input.Payload.Title != c.Original.Title || input.Payload.Summary != c.Original.Summary {
			t.Fatal("plan did not preserve source text")
		}
	}
	if _, err := Prepare(nil); err == nil {
		t.Fatal("unfrozen prompt accepted")
	}
}
