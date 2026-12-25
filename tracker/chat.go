package tracker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The chat record is two files in the data folder. chat-record.json holds
// every message exactly as the chat service gave it, and the programs never
// change it. chat-review.json says what may be public. A message reaches the
// website only when the owner has approved it, and any later change to its
// words takes that approval away.

const (
	recordFile = "chat-record.json"
	sumFile    = "chat-record.sha256"
	reviewFile = "chat-review.json"
)

type chatRecord struct {
	Format   int            `json:"format"`
	About    string         `json:"about"`
	Copied   string         `json:"copied"`
	Messages []*chatMessage `json:"messages"`
}

type chatMessage struct {
	ID string `json:"id"`
	// SHA256 is the checksum of the message's words, as UTF-8.
	SHA256 string `json:"sha256"`
	// Raw is everything the chat service returned for this message.
	Raw json.RawMessage `json:"raw"`
	// Earlier holds the words from before an edit, when a copy had them.
	Earlier []chatEarlier `json:"earlier,omitempty"`
}

type chatEarlier struct {
	SHA256 string `json:"sha256"`
	Body   string `json:"body"`
	Until  string `json:"until"`
}

type rawChat struct {
	ID         string `json:"id"`
	At         string `json:"created_at"`
	Edited     string `json:"edited_at"`
	Author     string `json:"author"`
	AuthorName string `json:"author_name"`
	Body       string `json:"body"`
	Files      []struct {
		Name string `json:"filename"`
	} `json:"attached_outputs"`
	Reactions []struct {
		Emoji string   `json:"emoji"`
		Agent bool     `json:"agent_reacted"`
		Names []string `json:"reactor_names"`
	} `json:"reactions"`
}

type chatReview struct {
	Rev   int                  `json:"rev"`
	Marks map[string]*chatMark `json:"marks"`
}

type chatMark struct {
	Show bool `json:"show"`
	// Cuts are exact pieces of the text to hold back from a shown message.
	Cuts []string `json:"cuts,omitempty"`
	// By is who made this choice. Why is for the owner only.
	By  string `json:"by"`
	Why string `json:"why,omitempty"`
	// Check asks the owner to look at this one.
	Check bool `json:"check,omitempty"`
	// Of is the checksum of what was judged. Approved is when the owner agreed.
	Of       string `json:"of"`
	Approved string `json:"approved,omitempty"`
}

// ChatPiece is a run of text. A cut one is held back.
type ChatPiece struct {
	Text string `json:"text,omitempty"`
	Cut  bool   `json:"cut,omitempty"`
}

type ChatReaction struct {
	Emoji string `json:"emoji"`
	By    string `json:"by"`
}

// ChatLine is one message as the review page shows it.
type ChatLine struct {
	ID        string         `json:"id"`
	By        string         `json:"by"`
	At        string         `json:"at"`
	Edited    bool           `json:"edited,omitempty"`
	Notice    bool           `json:"notice,omitempty"`
	Pieces    []ChatPiece    `json:"pieces"`
	Files     []string       `json:"files,omitempty"`
	Reactions []ChatReaction `json:"reactions,omitempty"`
	// State is "show", "hold" or "new", which has not been judged.
	State    string   `json:"state"`
	Cuts     []string `json:"cuts,omitempty"`
	MarkedBy string   `json:"markedBy,omitempty"`
	Why      string   `json:"why,omitempty"`
	Check    bool     `json:"check,omitempty"`
	Approved bool     `json:"approved,omitempty"`
}

type Chat struct {
	Rev    int        `json:"rev"`
	Copied string     `json:"copied"`
	Lines  []ChatLine `json:"lines"`
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// words returns what a person sees in the chat. App notices are stored as
// JSON with internal details, and only their wording is ever shown.
func (r *rawChat) words() (text string, notice bool) {
	if r.Author == "user" {
		return r.Body, false
	}
	var n struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(r.Body), &n) == nil && n.Kind != "" {
		return n.Text, true
	}
	return r.Body, false
}

func (r *rawChat) files() (names []string) {
	for _, f := range r.Files {
		names = append(names, f.Name)
	}
	return names
}

// judged is the checksum a mark belongs to: the words and the file names.
func (r *rawChat) judged() string {
	b, _ := json.Marshal([]any{r.Body, r.files()})
	return sum(string(b))
}

// cutUp splits text into pieces. It reports false if a cut is not in the text.
func cutUp(text string, cuts []string) ([]ChatPiece, bool) {
	held := make([]bool, len(text))
	for _, c := range cuts {
		found := false
		for i := 0; c != "" && i+len(c) <= len(text); i++ {
			if text[i:i+len(c)] == c {
				found = true
				for j := i; j < i+len(c); j++ {
					held[j] = true
				}
			}
		}
		if !found {
			return nil, false
		}
	}
	out := []ChatPiece{}
	for i := 0; i < len(text); {
		j := i
		for j < len(text) && held[j] == held[i] {
			j++
		}
		out = append(out, ChatPiece{Text: text[i:j], Cut: held[i]})
		i = j
	}
	return out, true
}

func (s *Store) readChat() (*chatRecord, *chatReview, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, recordFile))
	if err != nil {
		return nil, nil, err
	}
	rec := &chatRecord{}
	if err := json.Unmarshal(b, rec); err != nil {
		return nil, nil, fmt.Errorf("%s cannot be read: %w", recordFile, err)
	}
	for _, m := range rec.Messages {
		var r rawChat
		if err := json.Unmarshal(m.Raw, &r); err != nil {
			return nil, nil, fmt.Errorf("%s cannot be read: %w", recordFile, err)
		}
		if r.ID != m.ID || sum(r.Body) != m.SHA256 {
			return nil, nil, fmt.Errorf("a message in %s does not match its checksum, so the file was changed after it was saved", recordFile)
		}
	}
	rev := &chatReview{}
	b, err = os.ReadFile(filepath.Join(s.dir, reviewFile))
	if err == nil {
		err = json.Unmarshal(b, rev)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("%s cannot be read: %w", reviewFile, err)
	}
	if rev.Marks == nil {
		rev.Marks = map[string]*chatMark{}
	}
	return rec, rev, nil
}

func chatView(rec *chatRecord, rev *chatReview, owner string) *Chat {
	c := &Chat{Rev: rev.Rev, Copied: rec.Copied, Lines: []ChatLine{}}
	for _, m := range rec.Messages {
		var r rawChat
		json.Unmarshal(m.Raw, &r)
		text, notice := r.words()
		l := ChatLine{ID: m.ID, By: "Claude", At: r.At, Edited: r.Edited != "", Notice: notice, Files: r.files(), State: "new"}
		if r.Author == "user" {
			l.By = owner
		}
		for _, x := range r.Reactions {
			if x.Agent {
				l.Reactions = append(l.Reactions, ChatReaction{x.Emoji, "Claude"})
			}
			if len(x.Names) > 0 {
				l.Reactions = append(l.Reactions, ChatReaction{x.Emoji, owner})
			}
		}
		l.Pieces, _ = cutUp(text, nil)
		// A mark made for other words does not count.
		if k := rev.Marks[m.ID]; k != nil && k.Of == r.judged() {
			if p, ok := cutUp(text, k.Cuts); ok {
				l.Pieces, l.Cuts, l.MarkedBy, l.Why, l.Check, l.Approved = p, k.Cuts, k.By, k.Why, k.Check, k.Approved != ""
				l.State = "hold"
				if k.Show {
					l.State = "show"
				}
			}
		}
		c.Lines = append(c.Lines, l)
	}
	return c
}

// Chat returns the record with its marks, or nil if there is no record.
func (s *Store) Chat() (*Chat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	return s.chat()
}

func (s *Store) chat() (*Chat, error) {
	rec, rev, err := s.readChat()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	d, _, err := s.read()
	if err != nil {
		return nil, err
	}
	return chatView(rec, rev, d.Owner), nil
}

// ChatOp is one change to what may be public.
type ChatOp struct {
	Op   string `json:"op"`
	ID   string `json:"id"`
	Text string `json:"text"`
	Rev  int    `json:"rev"`
}

func (s *Store) DoChat(o ChatOp) (*Chat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	rec, rev, err := s.readChat()
	if err != nil {
		return nil, err
	}
	d, _, err := s.read()
	if err != nil {
		return nil, err
	}
	now := chatView(rec, rev, d.Owner)
	switch o.Op {
	case "approve":
		// Only what the owner was looking at can be approved.
		if o.Rev != rev.Rev {
			return nil, errors.New("the record changed while you were looking. Check it again, then approve")
		}
		for _, l := range now.Lines {
			if l.State != "new" {
				rev.Marks[l.ID].Approved = s.now().Format(time.RFC3339)
			}
		}
	case "withdraw":
		for _, k := range rev.Marks {
			k.Approved = ""
		}
	default:
		i := slices.IndexFunc(now.Lines, func(l ChatLine) bool { return l.ID == o.ID })
		if i < 0 {
			return nil, errMissing
		}
		var r rawChat
		json.Unmarshal(rec.Messages[i].Raw, &r)
		k := rev.Marks[o.ID]
		if now.Lines[i].State == "new" {
			k = &chatMark{Of: r.judged()}
		}
		switch o.Op {
		case "show":
			k.Show, k.Cuts, k.Check, k.Why = true, nil, false, ""
		case "hold":
			k.Show, k.Check, k.Why = false, false, ""
		case "cut":
			text, _ := r.words()
			if strings.TrimSpace(o.Text) == "" || !strings.Contains(text, o.Text) {
				return nil, errors.New("select some words in that message first")
			}
			k.Show = true
			if !slices.Contains(k.Cuts, o.Text) {
				k.Cuts = append(k.Cuts, o.Text)
			}
		case "uncut":
			k.Cuts = slices.DeleteFunc(k.Cuts, func(c string) bool { return c == o.Text })
		case "checked":
			if now.Lines[i].State == "new" {
				return nil, errors.New("choose to show it or hold it back first")
			}
			k.Check = false
		default:
			return nil, fmt.Errorf("unknown change %q", o.Op)
		}
		if o.Op != "checked" {
			k.By = d.Owner
		}
		rev.Marks[o.ID] = k
	}
	if err := s.writeReview(rev); err != nil {
		return nil, err
	}
	return chatView(rec, rev, d.Owner), nil
}

func (s *Store) writeReview(rev *chatReview) error {
	rev.Rev++
	b, err := json.MarshalIndent(rev, "", " ")
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(s.dir, reviewFile), b)
}

// ---------- what the website gets ----------

type publicChat struct {
	Owner    string        `json:"owner"`
	Messages []publicEntry `json:"messages"`
}

// publicEntry is a message, or a count of messages in a row that the owner
// has not looked over yet. A held message says only who wrote it and the day.
type publicEntry struct {
	By        string         `json:"by,omitempty"`
	Date      string         `json:"date,omitempty"`
	Held      bool           `json:"held,omitempty"`
	Notice    bool           `json:"notice,omitempty"`
	Edited    bool           `json:"edited,omitempty"`
	Pieces    []ChatPiece    `json:"pieces,omitempty"`
	Files     []string       `json:"files,omitempty"`
	Reactions []ChatReaction `json:"reactions,omitempty"`
	Waiting   int            `json:"waiting,omitempty"`
}

// public returns nil until the owner has approved something.
func (c *Chat) public(owner string) *publicChat {
	if c == nil || !slices.ContainsFunc(c.Lines, func(l ChatLine) bool { return l.Approved }) {
		return nil
	}
	out := &publicChat{Owner: owner}
	for _, l := range c.Lines {
		if !l.Approved {
			if n := len(out.Messages); n > 0 && out.Messages[n-1].Waiting > 0 {
				out.Messages[n-1].Waiting++
			} else {
				out.Messages = append(out.Messages, publicEntry{Waiting: 1})
			}
			continue
		}
		e := publicEntry{By: l.By, Date: dateOf(l.At)}
		left := false
		for _, p := range l.Pieces {
			if p.Cut {
				p.Text = ""
			} else if strings.TrimSpace(p.Text) != "" {
				left = true
			}
			e.Pieces = append(e.Pieces, p)
		}
		if l.State != "show" || len(l.Cuts) > 0 && !left {
			e.Held, e.Pieces = true, nil
		} else {
			e.Notice, e.Edited, e.Files, e.Reactions = l.Notice, l.Edited, l.Files, l.Reactions
		}
		out.Messages = append(out.Messages, e)
	}
	return out
}

// ---------- adding messages ----------

const recordAbout = "Every message in the project chat, as the chat service returned it. " +
	"raw is the full message. sha256 is the checksum of its body as UTF-8 text. " +
	"Times are to the second. For an edited message the service gives only the newest words, so older ones are kept only if they were copied before the edit."

// ChatPage finds the messages in a page of the chat: either the service's own
// answer or a tool's saved copy of it.
func ChatPage(b []byte) ([]json.RawMessage, error) {
	var saved []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(b, &saved) == nil && len(saved) == 1 {
		b = []byte(saved[0].Text)
	}
	for i := 0; i < len(b); i++ {
		if b[i] != '{' {
			continue
		}
		var page struct {
			Messages []json.RawMessage `json:"messages"`
		}
		if json.NewDecoder(strings.NewReader(string(b[i:]))).Decode(&page) == nil && page.Messages != nil {
			return page.Messages, nil
		}
	}
	return nil, errors.New("no messages found")
}

// AddChat adds new messages and updates ones already there. Nothing is ever
// removed, and words that were edited since the last copy are kept.
func (s *Store) AddChat(raw []json.RawMessage) (added, edited int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return 0, 0, err
	}
	defer unlock()
	rec, _, err := s.readChat()
	if errors.Is(err, fs.ErrNotExist) {
		rec = &chatRecord{}
	} else if err != nil {
		return 0, 0, err
	}
	at := s.now().UTC().Format(time.RFC3339)
	rec.Format, rec.About, rec.Copied = 1, recordAbout, at
	have := map[string]*chatMessage{}
	when := map[string]string{}
	body := map[string]string{}
	note := func(m *chatMessage, r rawChat) { have[m.ID], when[m.ID], body[m.ID] = m, r.At, r.Body }
	for _, m := range rec.Messages {
		var r rawChat
		json.Unmarshal(m.Raw, &r)
		note(m, r)
	}
	for _, x := range raw {
		var r rawChat
		if err := json.Unmarshal(x, &r); err != nil {
			return 0, 0, err
		}
		if r.ID == "" || r.At == "" {
			return 0, 0, errors.New("a message has no id or time")
		}
		m := have[r.ID]
		if m == nil {
			m = &chatMessage{ID: r.ID}
			rec.Messages = append(rec.Messages, m)
			added++
		} else if old := body[r.ID]; old != r.Body {
			m.Earlier = append(m.Earlier, chatEarlier{SHA256: sum(old), Body: old, Until: at})
			edited++
		}
		m.Raw, m.SHA256 = x, sum(r.Body)
		note(m, r)
	}
	slices.SortStableFunc(rec.Messages, func(a, b *chatMessage) int { return strings.Compare(when[a.ID], when[b.ID]) })
	b, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		return 0, 0, err
	}
	if err := replaceFile(filepath.Join(s.dir, recordFile), b); err != nil {
		return 0, 0, err
	}
	return added, edited, replaceFile(filepath.Join(s.dir, sumFile), []byte(sum(string(b))+"  "+recordFile+"\n"))
}

// ChatDraft is Claude's first pass over new messages. It never approves
// anything and never replaces a choice the owner made.
type ChatDraft struct {
	Marks map[string]struct {
		Show  bool     `json:"show"`
		Cuts  []string `json:"cuts"`
		Why   string   `json:"why"`
		Check bool     `json:"check"`
	} `json:"marks"`
	// ShowUpTo marks every other message, up to and including this one, as
	// fit to show. Whoever wrote the draft must have read them.
	ShowUpTo string `json:"showUpTo"`
}

func (s *Store) DraftChat(d ChatDraft) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	rec, rev, err := s.readChat()
	if err != nil {
		return err
	}
	seen := 0
	reading := d.ShowUpTo != ""
	for _, m := range rec.Messages {
		var r rawChat
		json.Unmarshal(m.Raw, &r)
		x, named := d.Marks[m.ID]
		if named {
			seen++
			text, _ := r.words()
			if _, ok := cutUp(text, x.Cuts); !ok {
				return fmt.Errorf("a cut is not in message %s", m.ID)
			}
		}
		old := rev.Marks[m.ID]
		current := old != nil && old.Of == r.judged()
		theirs := current && (old.By != "Claude" || old.Approved != "")
		switch {
		case theirs:
		case named:
			rev.Marks[m.ID] = &chatMark{Show: x.Show, Cuts: x.Cuts, Why: x.Why, Check: x.Check, By: "Claude", Of: r.judged()}
		case reading && !current:
			rev.Marks[m.ID] = &chatMark{Show: true, By: "Claude", Of: r.judged()}
		}
		if m.ID == d.ShowUpTo {
			reading = false
		}
	}
	if seen != len(d.Marks) || reading {
		return errors.New("the draft names a message that is not in the record")
	}
	return s.writeReview(rev)
}
