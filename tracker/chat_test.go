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

func page(t *testing.T, msgs ...map[string]any) *ChatPage {
	t.Helper()
	return pageOf(t, map[string]any{"messages": msgs}, len(msgs))
}

func pageOf(t *testing.T, answer map[string]any, n int) *ChatPage {
	t.Helper()
	b, _ := json.Marshal(answer)
	// The way a tool saves the service's answer.
	saved, _ := json.Marshal([]map[string]string{{"type": "text", "text": "Some {words} first.\n" + string(b) + "\nand after"}})
	out, err := ReadChatPage(saved)
	if err != nil || len(out.Messages) != n {
		t.Fatalf("%+v, %v", out, err)
	}
	return out
}

func msg(id, author, body string) map[string]any {
	return map[string]any{"id": id, "created_at": "2026-01-02T03:04:0" + id[1:] + "Z", "author": author, "body": body}
}

// chatOnSite lets the website have a chat page during one test.
func chatOnSite(t *testing.T, from string) {
	old := chatFrom
	chatFrom = from
	t.Cleanup(func() { chatFrom = old })
}

func chatStore(t *testing.T) *Store {
	chatOnSite(t, "2000-01-01")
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
	c, err := s.siteChat()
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
	chatOnSite(t, "2000-01-01")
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
	p, ok := cutUp("aXbcXd", nil, []string{"X", "bc"})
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

func TestThreads(t *testing.T) {
	s := chatStore(t)
	choice := func(id, body string) map[string]any { return msg(id, "agent", body) }
	inner := msg("m6", "user", "Inside, SECRET-TWO")
	inner["attached_outputs"] = []map[string]string{{"filename": "SECRET-NAME.md"}, {"filename": "open.md"}}
	sub := pageOf(t, map[string]any{"thread_id": "m2", "messages": []map[string]any{
		msg("m2", "agent", "SECRET-HELD"), inner,
		choice("m7", `{"kind":"activity","tool":"ask_decision","text":"Asked","decision":{"question":"Which one?","options":[{"label":"Red","consequence":"warm"},{"label":"Blue","consequence":"cold"}]}}`),
		choice("m8", `{"kind":"activity","tool":"decide","text":"Chose","decision_id":"m7","chosen_by":"SECRET-ID","option_index":1}`),
		choice("m9", `{"kind":"activity","tool":"send_message","text":"From helper","content":"Please check","session_id":"SECRET-ID"}`),
	}}, 5)
	titles := pageOf(t, map[string]any{"sessions": []map[string]string{{"thread_id": "m2", "title": "SECRET-TITLE"}}}, 0)
	if n, _, err := s.AddChat(titles, sub); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	c, _ := s.Chat()
	var ids []string
	for _, l := range c.Lines {
		ids = append(ids, l.ID)
	}
	if got := strings.Join(ids, " "); got != "m1 m2 m6 m7 m8 m9 m3 m4" {
		t.Error("order:", got)
	}
	if l := c.Lines[4]; l.Pieces[0].Text != "Chose: Blue" || l.By == "Claude" {
		t.Errorf("%+v", l)
	}
	for _, id := range []string{"m6", "m7", "m8", "m9"} {
		c = chatDo(t, s, ChatOp{Op: "show", ID: id})
	}
	chatDo(t, s, ChatOp{Op: "cut", ID: "m6", Text: "SECRET-TWO"})
	c = chatDo(t, s, ChatOp{Op: "cut", ID: "m6", Text: "SECRET-NAME.md"})
	// The first message is still waiting, so its thread stays but its title does not.
	chatDo(t, s, ChatOp{Op: "approve", Rev: c.Rev})
	got := everything(t, s)
	for _, w := range []string{"Inside, ", "open.md", "Which one?", "Blue: cold", "Chose: Blue", "Please check"} {
		if !strings.Contains(got, w) {
			t.Errorf("%q is missing", w)
		}
	}
	if strings.Contains(got, "SECRET") {
		t.Error("something held back was published")
	}
	// A title is public only as it was approved.
	chatDo(t, s, ChatOp{Op: "cut", ID: "m2", Text: "SECRET-HELD"})
	c = chatDo(t, s, ChatOp{Op: "hold", ID: "m2"})
	chatDo(t, s, ChatOp{Op: "approve", Rev: c.Rev})
	if strings.Contains(everything(t, s), "SECRET") {
		t.Error("the title of a held message was published")
	}
	rename := func(name string) {
		if _, _, err := s.AddChat(pageOf(t, map[string]any{"sessions": []map[string]string{{"thread_id": "m2", "title": name}}}, 0)); err != nil {
			t.Fatal(err)
		}
	}
	rename("Good title")
	c = chatDo(t, s, ChatOp{Op: "show", ID: "m2"})
	chatDo(t, s, ChatOp{Op: "approve", Rev: c.Rev})
	if !strings.Contains(everything(t, s), "Good title") {
		t.Error("the approved title is missing")
	}
	rename("Later title")
	if strings.Contains(everything(t, s), "Later title") {
		t.Error("a title was published without approval")
	}
	if _, _, err := s.AddChat(pageOf(t, map[string]any{"thread_id": "gone", "messages": []map[string]any{msg("m5", "user", "x")}}, 1)); err == nil {
		t.Error("accepted a thread whose first message is missing")
	}
}

func TestChatIsOffTheSite(t *testing.T) {
	if chatFrom != "" {
		t.Skip("the chat is on the site")
	}
	s := chatStore(t)
	c := chatDo(t, s, ChatOp{Op: "show", ID: "m3"})
	chatDo(t, s, ChatOp{Op: "approve", Rev: c.Rev})
	dir, err := s.SavePublic(pages)
	if err != nil {
		t.Fatal(err)
	}
	// Everything is approved and already in the folder. Now the chat goes off.
	chatFrom = ""
	if _, err := s.SavePublic(pages); err != nil {
		t.Fatal(err)
	}
	for _, name := range chatPages {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", name)
		}
	}
	if got := everything(t, s); strings.Contains(got, "Started.") || strings.Contains(got, `"chat"`) || strings.Contains(got, "chat.json") {
		t.Error("the site still has the chat")
	}
	for _, name := range chatPages {
		w := httptest.NewRecorder()
		Handler(s, pages).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/preview/"+name, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("the preview has %s", name)
		}
	}
	if _, err := s.DoChat(ChatOp{Op: "approve", Rev: c.Rev + 1}); err == nil {
		t.Error("the chat could be approved")
	}
	// The private page still works, and keeps its marks.
	if c, err := s.Chat(); err != nil || c.OnSite || c.Lines[2].State != "show" {
		t.Errorf("%+v %v", c, err)
	}
	// Coming back needs a new approval.
	chatFrom = "2999-01-01"
	if got := everything(t, s); strings.Contains(got, "Started.") {
		t.Error("an old approval counted")
	}
}
