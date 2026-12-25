package tracker

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func do(t *testing.T, s *Store, o Op) *Doc {
	t.Helper()
	d, err := s.Do(o)
	if err != nil {
		t.Fatalf("%+v: %v", o, err)
	}
	return d
}

func TestExample(t *testing.T) {
	d, err := parse(example)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, s := range d.Stages {
		results := 0
		for _, g := range s.Groups {
			for _, st := range g.Steps {
				if ids[st.ID] || st.ID == "" {
					t.Errorf("repeated or empty step ID %q", st.ID)
				}
				ids[st.ID] = true
				if st.Kind == "result" {
					results++
				}
				if st.Part != "" && st.Part != "all" && d.part(st.Part) == nil {
					t.Errorf("%s names missing part %s", st.ID, st.Part)
				}
			}
		}
		if results != 1 {
			t.Errorf("stage %d has %d result steps", s.ID, results)
		}
		if s.RepeatFrom < 1 || s.RepeatFrom > len(s.Groups) {
			t.Errorf("stage %d repeats from a missing group", s.ID)
		}
	}
}

func TestPartsFollowSteps(t *testing.T) {
	s := open(t, t.TempDir())
	d := do(t, s, Op{Op: "step.done", ID: "s1.1.1", On: true})
	if p := d.part("p1.1"); p.Status != "ordered" {
		t.Fatalf("after ordering: %s", p.Status)
	}
	d = do(t, s, Op{Op: "step.done", ID: "s1.2.1", On: true})
	if p := d.part("p1.1"); p.Status != "arrived" {
		t.Fatalf("after arrival: %s", p.Status)
	}
	if p := d.part("p1.2"); p.Status != "to order" {
		t.Fatalf("a part never ordered became %s", p.Status)
	}
}

func TestUndoWalksBack(t *testing.T) {
	s := open(t, t.TempDir())
	do(t, s, Op{Op: "note.add", Text: "one"})
	do(t, s, Op{Op: "note.add", Text: "two"})
	if d := do(t, s, Op{Op: "undo"}); len(d.Notes) != 1 || d.Notes[0].Text != "one" {
		t.Fatalf("first undo: %+v", d.Notes)
	}
	if d := do(t, s, Op{Op: "undo"}); len(d.Notes) != 0 {
		t.Fatalf("second undo: %+v", d.Notes)
	}
	if _, err := s.Do(Op{Op: "undo"}); err == nil {
		t.Fatal("undo with nothing left should be refused")
	}
}

func TestUndoRefusedAfterOutsideChange(t *testing.T) {
	dir := t.TempDir()
	a, b := open(t, dir), open(t, dir)
	do(t, a, Op{Op: "note.add", Text: "from the window"})
	do(t, b, Op{Op: "note.add", Text: "from the website"})
	if _, err := a.Do(Op{Op: "undo"}); err == nil {
		t.Fatal("undo would have erased the other program's change")
	}
	d, _ := a.Get()
	if len(d.Notes) != 2 {
		t.Fatalf("lost a note: %+v", d.Notes)
	}
}

func TestTwoProgramsAtOnce(t *testing.T) {
	dir := t.TempDir()
	a, b := open(t, dir), open(t, dir)
	var wg sync.WaitGroup
	for _, s := range []*Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				if _, err := s.Do(Op{Op: "note.add", Text: "x"}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if d, _ := a.Get(); len(d.Notes) != 50 {
		t.Fatalf("%d notes, want 50", len(d.Notes))
	}
}

func TestFailThenRepeat(t *testing.T) {
	s := open(t, t.TempDir())
	do(t, s, Op{Op: "step.done", ID: "s1.1.1", On: true})
	do(t, s, Op{Op: "step.done", ID: "s1.3.1", On: true})
	do(t, s, Op{Op: "stage.result", Stage: 1, Value: "fail", Text: "blurry"})
	d := do(t, s, Op{Op: "stage.repeat", Stage: 1, Group: 3})
	if _, _, st := d.step("s1.1.1"); st.Done == "" {
		t.Fatal("ordering should stay done")
	}
	if _, _, st := d.step("s1.3.1"); st.Done != "" {
		t.Fatal("building steps should be cleared")
	}
	if len(d.stage(1).Results) != 1 {
		t.Fatal("the failed result should be kept")
	}
}

func TestBrokenFileIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	p := filepath.Join(dir, "tracker.json")
	os.WriteFile(p, []byte("{oops"), 0o644)
	if _, err := s.Do(Op{Op: "note.add", Text: "x"}); err == nil {
		t.Fatal("want an error")
	}
	if b, _ := os.ReadFile(p); string(b) != "{oops" {
		t.Fatal("the broken file was overwritten")
	}
}

func TestOnlyThisComputer(t *testing.T) {
	h := LocalOnly(Handler(open(t, t.TempDir()), fstest.MapFS{}))
	for _, c := range []struct {
		host, origin, kind string
		want               int
	}{
		{Address, "http://" + Address, "application/json", 200},
		{Address, "", "application/json", 200},
		{Address, "https://evil.example", "application/json", 403},
		{"evil.example:5890", "", "application/json", 403},
		{Address, "http://" + Address, "text/plain", 415},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/op", bytes.NewBufferString(`{"op":"note.add","text":"x"}`))
		r.Host = c.host
		r.Header.Set("Content-Type", c.kind)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%+v: got %d", c, w.Code)
		}
	}
}

func TestNoteBecomesPrivateStep(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	const text = "SECRET-MARKER"
	id := do(t, s, Op{Op: "note.add", Text: text}).Notes[0].ID
	if _, err := s.Do(Op{Op: "note.step", ID: id, Stage: 9, Group: 1}); err == nil {
		t.Fatal("a missing stage should be refused")
	}
	if d, _ := s.Get(); len(d.Notes) != 1 {
		t.Fatal("the note was lost when the move was refused")
	}
	d := do(t, s, Op{Op: "note.step", ID: id, Stage: 1, Group: 3})
	steps := d.stage(1).Groups[2].Steps
	got := steps[len(steps)-2]
	if got.Text != text || !got.Own || steps[len(steps)-1].Kind != "result" {
		t.Fatalf("the step is wrong or in the wrong place: %+v", got)
	}
	if len(d.Notes) != 0 {
		t.Fatal("the note is still there")
	}
	files, err := PublicFiles(d, nil, pages, s.now())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(files["state.json"], []byte(text)) {
		t.Fatal("the step would be published")
	}
	d = do(t, s, Op{Op: "undo"})
	if len(d.Notes) != 1 || len(d.stage(1).Groups[2].Steps) != len(steps)-1 {
		t.Fatal("undo did not put the note back")
	}
}
