package tracker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var pages = fstest.MapFS{
	"public/index.html": {}, "public/public.js": {}, "public/chat.html": {}, "public/chat.js": {}, "shared.js": {}, "style.css": {},
	"icon.svg": {}, "fonts/atkinson.woff2": {}, "fonts/LICENSE.txt": {},
}

// Puts a marker in every place the owner can type, then looks for it in the
// published files.
func TestPrivateTextNeverPublished(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	const secret = "SECRET-MARKER"
	do(t, s, Op{Op: "note.add", Text: secret})
	do(t, s, Op{Op: "step.note", ID: "s1.1.1", Text: secret})
	do(t, s, Op{Op: "step.aside", ID: "s1.1.1", On: true, Text: secret})
	do(t, s, Op{Op: "step.add", Stage: 1, Group: 1, Text: secret})
	do(t, s, Op{Op: "decision.add", Text: secret, Why: secret})
	do(t, s, Op{Op: "question.add", Text: secret})
	do(t, s, Op{Op: "question.answer", ID: "q1", Text: secret})
	do(t, s, Op{Op: "stage.result", Stage: 1, Value: "fail", Text: secret})
	ninety := 98765.0
	do(t, s, Op{Op: "ai.add", Text: secret, Stage: 1, Value: "planning", Size: "small"})
	do(t, s, Op{Op: "ai.paid", Text: secret, Paid: &ninety})
	dir, err := s.SavePublic(pages)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if e.IsDir() {
			return nil
		}
		n++
		if b, _ := os.ReadFile(p); strings.Contains(string(b), secret) {
			t.Errorf("private text reached %s", p)
		}
		return nil
	})
	if n != 11 {
		t.Errorf("%d files published, want 11", n)
	}
	// Making one item public publishes that item and only that item.
	d := do(t, s, Op{Op: "public", ID: "result-1-0", On: true})
	files, _ := PublicFiles(d, nil, pages, time.Now())
	if c := strings.Count(string(files["state.json"]), secret); c != 1 {
		t.Errorf("marker appears %d times, want 1", c)
	}
}

func TestPricesHiddenUnlessChosen(t *testing.T) {
	d, _ := parse(example)
	if p := os.Getenv("METAMER_CHECK"); p != "" {
		// Checks a real tracker file as well as the example.
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if d, err = parse(b); err != nil {
			t.Fatal(err)
		}
	}
	d.Settings.PublicPrices = false
	files, _ := PublicFiles(d, nil, pages, time.Now())
	js := string(files["state.json"])
	for _, w := range []string{"$", `"budget"`, `"price"`, `"paid"`} {
		if strings.Contains(js, w) {
			t.Errorf("found %s with prices hidden", w)
		}
	}
	got := public(d, time.Now())
	for _, s := range got.Stages {
		if s.Title == "" || s.Why == "" || s.PassIf == "" || s.IfFails == "" {
			t.Errorf("stage %d lost its text", s.ID)
		}
	}
	d.Settings.PublicPrices = true
	files, _ = PublicFiles(d, nil, pages, time.Now())
	if !strings.Contains(string(files["state.json"]), `"budget"`) {
		t.Error("prices are missing when chosen")
	}
}

func TestWithoutPrices(t *testing.T) {
	for in, want := range map[string]string{
		"Buy the detector ($675)?":                "Buy the detector?",
		"Use f/1.8. It costs $5. Then stop.":      "Use f/1.8. Then stop.",
		"About $6 in all.":                        "",
		"Set the lens to f/4 and wait 0.5 hours.": "Set the lens to f/4 and wait 0.5 hours.",
	} {
		if got := withoutPrices(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}
