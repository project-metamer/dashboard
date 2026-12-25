package tracker

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func page(t *testing.T, msgs ...map[string]any) []json.RawMessage {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"messages": msgs})
	// The way a tool saves the service's answer.
	saved, _ := json.Marshal([]map[string]string{{"type": "text", "text": "Some {words} first.\n" + string(b) + "\nand after"}})
	out, err := ChatPage(saved)
	if err != nil || len(out) != len(msgs) {
		t.Fatalf("%d messages, %v", len(out), err)
	}
	return out
}

func msg(id, author, body string) map[string]any {
	return map[string]any{"id": id, "created_at": "2026-01-02T03:04:0" + id[1:] + "Z", "author": author, "body": body}
}

func chatStore(t *testing.T) *Store {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	b := msg("m3", "agent", `{"kind":"notice","text":"Started.","session":"SECRET-INTERNAL"}`)
	b["attached_outputs"] = []map[string]string{{"filename": "plan.pdf", "ref": "/SECRET-PATH/plan.pdf"}}
	if _, _, err := s.AddChat(page(t, msg("m1", "user", "Hello SECRET-CUT, bye"), msg("m2", "agent", "SECRET-HELD"), b, msg("m4", "user", "SECRET-NEW"))); err != nil {
		t.Fatal(err)
	}
	return s
}

func chatDo(t *testing.T, s *Store, o ChatOp) *Chat {
	t.Helper()
	c, err := s.DoChat(o)
	if err != nil {
		t.Fatalf("%+v: %v", o, err)
	}
	return c
}

// everything joins all published files, so a leak anywhere is found.
func everything(t *testing.T, s *Store) string {
	t.Helper()
	d, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Chat()
	if err != nil {
		t.Fatal(err)
	}
	files, err := PublicFiles(d, c, pages, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, b := range files {
		all.Write(b)
	}
	return all.String()
}

func TestChatNeedsApproval(t *testing.T) {
	s := chatStore(t)
	chatDo(t, s, ChatOp{Op: "show", ID: "m1"})
	chatDo(t, s, ChatOp{Op: "cut", ID: "m1", Text: "SECRET-CUT"})
	chatDo(t, s, ChatOp{Op: "hold", ID: "m2"})
	c := chatDo(t, s, ChatOp{Op: "show", ID: "m3"})
	if got := everything(t, s); strings.Contains(got, "chat\": true") || strings.Contains(got, "Hello") || strings.Contains(got, "SECRET") {
		t.Fatal("chat text was published without approval")
	}
	if _, err := s.DoChat(ChatOp{Op: "approve", Rev: c.Rev - 1}); err == nil {
		t.Error("approved a version the owner had not seen")
	}
	chatDo(t, s, ChatOp{Op: "approve", Rev: c.Rev})
	got := everything(t, s)
	for _, w := range []string{"Hello ", ", bye", "Started.", "plan.pdf", `"cut": true`, `"held": true`, `"waiting": 1`, `"chat": true`} {
		if !strings.Contains(got, w) {
			t.Errorf("%q is missing", w)
		}
	}
	// Held words, new messages, internals and exact times stay out.
	for _, w := range []string{"SECRET", "03:04", "sha256", `"m1"`} {
		if strings.Contains(got, w) {
			t.Errorf("%q was published", w)
		}
	}

	// Words edited after approval need a new look.
	if _, n, err := s.AddChat(page(t, msg("m1", "user", "Hello SECRET-EDIT"))); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := everything(t, s); strings.Contains(got, "SECRET") || strings.Contains(got, "Hello") {
		t.Error("an edited message kept its approval")
	}
	b, _ := os.ReadFile(filepath.Join(s.dir, recordFile))
	if !strings.Contains(string(b), "SECRET-CUT") {
		t.Error("the words from before the edit were lost")
	}
	chatDo(t, s, ChatOp{Op: "withdraw"})
	if got := everything(t, s); strings.Contains(got, "Started.") {
		t.Error("still published after approval was taken back")
	}
}

func TestChatWithdrawnFileIsRemoved(t *testing.T) {
	s := chatStore(t)
	c := chatDo(t, s, ChatOp{Op: "show", ID: "m3"})
	chatDo(t, s, ChatOp{Op: "approve", Rev: c.Rev})
	dir, err := s.SavePublic(pages)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "chat.json")); err != nil {
		t.Fatal(err)
	}
	chatDo(t, s, ChatOp{Op: "withdraw"})
	if _, err := s.SavePublic(pages); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "chat.json")); !os.IsNotExist(err) {
		t.Error("the old chat file is still there")
	}
}

func TestChatRecordIsExact(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	odd := "a\x00b\r\n\t <script>alert(1)</script> & \u2028 🎄 \"q\" \\ λ₀  "
	if _, _, err := s.AddChat(page(t, msg("m1", "user", odd))); err != nil {
		t.Fatal(err)
	}
	c, err := s.Chat()
	if err != nil || c.Lines[0].Pieces[0].Text != odd {
		t.Fatalf("%+v %v", c.Lines[0].Pieces, err)
	}
	// A change to the file is noticed, and stops publishing.
	p := filepath.Join(s.dir, recordFile)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), "alert(1)", "alert(2)", 1)), 0o644)
	if _, err := s.Chat(); err == nil {
		t.Error("a changed record was accepted")
	}
	if _, err := s.SavePublic(pages); err == nil {
		t.Error("a changed record was published")
	}
}

func TestDraftKeepsOwnersChoices(t *testing.T) {
	s := chatStore(t)
	chatDo(t, s, ChatOp{Op: "hold", ID: "m2"})
	var d ChatDraft
	json.Unmarshal([]byte(`{"showUpTo":"m3","marks":{"m1":{"show":true,"cuts":["SECRET-CUT"],"why":"x","check":true},"m2":{"show":true}}}`), &d)
	if err := s.DraftChat(d); err != nil {
		t.Fatal(err)
	}
	c, _ := s.Chat()
	var states []string
	for _, l := range c.Lines {
		states = append(states, l.State)
		if l.Approved {
			t.Error("a draft approved something")
		}
	}
	if got := strings.Join(states, " "); got != "show hold show new" {
		t.Error(got)
	}
	json.Unmarshal([]byte(`{"marks":{"m1":{"show":true,"cuts":["not there"]}}}`), &d)
	if err := s.DraftChat(d); err == nil {
		t.Error("accepted a cut that is not in the message")
	}
}

func TestCutUp(t *testing.T) {
	p, ok := cutUp("aXbcXd", []string{"X", "bc"})
	if b, _ := json.Marshal(p); !ok || string(b) != `[{"text":"a"},{"text":"XbcX","cut":true},{"text":"d"}]` {
		t.Errorf("%s %v", b, ok)
	}
}

func TestNoChatRecord(t *testing.T) {
	s := open(t, t.TempDir())
	w := httptest.NewRecorder()
	Handler(s, pages).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/chat", nil))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "null" {
		t.Error(w.Code, w.Body)
	}
}
