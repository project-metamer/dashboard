package tracker

import (
	"strings"
	"testing"
	"time"
)

func TestAIUse(t *testing.T) {
	s := open(t, t.TempDir())
	price := 43.21
	d := do(t, s, Op{Op: "ai.add", Text: "Shopping list", Stage: 1, Value: "planning", Size: "medium"})
	d = do(t, s, Op{Op: "ai.add", Text: "Whole project", Value: "review", Size: "unsure"})
	d = do(t, s, Op{Op: "ai.paid", Text: "Plan", Paid: &price})
	if u := d.AI.Uses; len(u) != 2 || u[0].Low != nil || *u[1].Low != 1 || *u[1].High != 5 || u[1].By != d.Owner {
		t.Fatalf("uses: %+v", u)
	}
	for _, o := range []Op{
		{Op: "ai.add", Value: "review", Size: "small"},
		{Op: "ai.add", Text: "x", Value: "other", Size: "small"},
		{Op: "ai.add", Text: "x", Value: "review", Size: "huge"},
		{Op: "ai.add", Text: "x", Value: "review", Size: "small", Stage: 99},
		{Op: "ai.paid", Text: "x"},
		{Op: "ai.delete", ID: "missing"},
	} {
		if _, err := s.Do(o); err == nil {
			t.Errorf("%+v should be refused", o)
		}
	}
	state := func(d *Doc) string {
		files, err := PublicFiles(d, nil, pages, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return string(files["state.json"])
	}
	if strings.Contains(state(d), `"ai"`) {
		t.Error("private AI use was published")
	}
	d.Settings.PublicPrices = true
	do(t, s, Op{Op: "settings", Set: &d.Settings})
	// Showing every use does not show what was paid.
	d = do(t, s, Op{Op: "public", ID: "ai-all", On: true})
	if js := state(d); !strings.Contains(js, "Shopping list") || !strings.Contains(js, `"high": 5`) || strings.Contains(js, "43.21") {
		t.Error("wrong AI use published")
	}
	d = do(t, s, Op{Op: "public", ID: d.AI.Paid[0].ID, On: true})
	if !strings.Contains(state(d), "43.21") {
		t.Error("shown payment is missing")
	}
	d.Settings.PublicPrices = false
	if js := state(d); !strings.Contains(js, "Shopping list") || strings.Contains(js, `"high"`) || strings.Contains(js, "43.21") {
		t.Error("dollar amounts published with prices hidden")
	}
	d = do(t, s, Op{Op: "ai.delete", ID: d.AI.Uses[0].ID})
	if len(d.AI.Uses) != 1 {
		t.Fatal("not deleted")
	}
	if d = do(t, s, Op{Op: "undo"}); len(d.AI.Uses) != 2 {
		t.Fatal("undo did not bring it back")
	}
}
