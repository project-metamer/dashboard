package tracker

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The public site is built from the types below and nothing else. A field
// that is not listed here cannot reach a published file: parked thoughts,
// history, step notes, reasons for setting a step aside, steps the owner
// added, and exact times all stay out. The chat record has its own list, in
// chat.go. It is off the site unless chatFrom there is set, and then it
// still needs the owner's approval.

type publicDoc struct {
	Project   string           `json:"project"`
	Maker     *Maker           `json:"maker,omitempty"`
	Owner     string           `json:"owner"`
	About     string           `json:"about"`
	Updated   string           `json:"updated"`
	Prices    bool             `json:"prices"`
	PartsNote string           `json:"partsNote,omitempty"`
	Stages    []publicStage    `json:"stages"`
	Decisions []publicDecision `json:"decisions"`
	Questions []publicQuestion `json:"questions"`
	AI        *publicAI        `json:"ai,omitempty"`
	// Chat says the chat record has something to show.
	Chat bool `json:"chat,omitempty"`
}

type publicStage struct {
	ID      int            `json:"id"`
	Title   string         `json:"title"`
	Why     string         `json:"why"`
	PassIf  string         `json:"passIf"`
	IfFails string         `json:"ifFails"`
	Budget  *float64       `json:"budget,omitempty"`
	Groups  []publicGroup  `json:"groups"`
	Parts   []publicPart   `json:"parts"`
	Results []publicResult `json:"results"`
}

type publicGroup struct {
	Title string       `json:"title"`
	Steps []publicStep `json:"steps"`
}

type publicStep struct {
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Warn   string `json:"warn,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Who    string `json:"who,omitempty"`
	Done   bool   `json:"done,omitempty"`
}

type publicPart struct {
	Name  string   `json:"name"`
	Where string   `json:"where,omitempty"`
	Note  string   `json:"note,omitempty"`
	Price *float64 `json:"price,omitempty"`
	Paid  *float64 `json:"paid,omitempty"`
}

type publicResult struct {
	Date    string `json:"date"`
	Outcome string `json:"outcome"`
	Text    string `json:"text,omitempty"`
}

type publicDecision struct {
	Text  string `json:"text"`
	Why   string `json:"why,omitempty"`
	Topic string `json:"topic,omitempty"`
	By    string `json:"by"`
	Date  string `json:"date,omitempty"`
}

type publicQuestion struct {
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
}

var (
	priceAside = regexp.MustCompile(`\s*\([^()]*\$[^()]*\)`)
	sentence   = regexp.MustCompile(`[.!?]\s+`)
)

// withoutPrices drops bracketed prices, then every sentence that names one.
func withoutPrices(s string) string {
	s = priceAside.ReplaceAllString(s, "")
	if !strings.Contains(s, "$") {
		return s
	}
	var keep []string
	for len(s) > 0 {
		end := len(s)
		if m := sentence.FindStringIndex(s); m != nil {
			end = m[1]
		}
		if part := strings.TrimSpace(s[:end]); !strings.Contains(part, "$") {
			keep = append(keep, part)
		}
		s = s[end:]
	}
	return strings.Join(keep, " ")
}

func dateOf(at string) string {
	if len(at) < 10 {
		return ""
	}
	return at[:10]
}

func public(d *Doc, now time.Time) publicDoc {
	prices := d.Settings.PublicPrices
	text := withoutPrices
	if prices {
		text = func(s string) string { return s }
	}
	out := publicDoc{
		Project: d.Project, Maker: d.Maker, Owner: d.Owner, About: text(d.About), Updated: now.Format("2006-01-02"), Prices: prices,
		Stages: []publicStage{}, Decisions: []publicDecision{}, Questions: []publicQuestion{},
	}
	if prices {
		out.PartsNote = d.PartsNote
	}
	for _, s := range d.Stages {
		ps := publicStage{ID: s.ID, Title: text(s.Title), Why: text(s.Why), PassIf: text(s.PassIf), IfFails: text(s.IfFails),
			Groups: []publicGroup{}, Parts: []publicPart{}, Results: []publicResult{}}
		if prices {
			ps.Budget = &s.Budget
		}
		for _, g := range s.Groups {
			pg := publicGroup{Title: text(g.Title), Steps: []publicStep{}}
			for _, st := range g.Steps {
				if t := text(st.Text); t != "" && !st.Own {
					pg.Steps = append(pg.Steps, publicStep{Text: t, Detail: text(st.Detail), Warn: text(st.Warn), Kind: st.Kind, Who: st.Who, Done: st.Done != ""})
				}
			}
			ps.Groups = append(ps.Groups, pg)
		}
		for _, p := range s.Parts {
			pp := publicPart{Name: text(p.Name), Where: p.Where, Note: text(p.Note)}
			if prices {
				pp.Price, pp.Paid = p.Price, p.Paid
			}
			ps.Parts = append(ps.Parts, pp)
		}
		for _, r := range s.Results {
			pr := publicResult{Date: dateOf(r.At), Outcome: r.Outcome}
			if r.Public {
				pr.Text = text(r.Text)
			}
			ps.Results = append(ps.Results, pr)
		}
		out.Stages = append(out.Stages, ps)
	}
	for _, x := range d.Decisions {
		if t := text(x.Text); x.Public && t != "" {
			out.Decisions = append(out.Decisions, publicDecision{Text: t, Why: text(x.Why), Topic: x.Topic, By: x.By, Date: x.Date})
		}
	}
	for _, q := range d.Questions {
		if t := text(q.Text); q.Public && t != "" {
			out.Questions = append(out.Questions, publicQuestion{Text: t, Detail: text(q.Detail)})
		}
	}
	out.AI = d.AI.public(prices, text)
	return out
}

// headers is read by Cloudflare and applied to every page.
const headers = `/*
  Content-Security-Policy: default-src 'self'; img-src 'self' data:; frame-ancestors 'none'
  X-Content-Type-Options: nosniff
  Referrer-Policy: no-referrer
/state.json
  Cache-Control: no-cache
`

const chatHeaders = `/chat.json
  Cache-Control: no-cache
`

// chatPages are the files that exist only while the chat is on the site.
var chatPages = []string{"chat.html", "chat.js", "chat.json"}

// PublicFiles returns the whole public site, by file name.
func PublicFiles(d *Doc, c *Chat, web fs.FS, now time.Time) (map[string][]byte, error) {
	files := map[string][]byte{"_headers": []byte(headers)}
	for name, from := range map[string]string{
		"index.html":           "public/index.html",
		"public.js":            "public/public.js",
		"shared.js":            "shared.js",
		"style.css":            "style.css",
		"icon.svg":             "icon.svg",
		"fonts/atkinson.woff2": "fonts/atkinson.woff2",
		"fonts/LICENSE.txt":    "fonts/LICENSE.txt",
	} {
		b, err := fs.ReadFile(web, from)
		if err != nil {
			return nil, err
		}
		files[name] = b
	}
	site, chat := public(d, now), c.public(d.Owner)
	if chat != nil {
		site.Chat = true
		for _, name := range []string{"chat.html", "chat.js"} {
			b, err := fs.ReadFile(web, "public/"+name)
			if err != nil {
				return nil, err
			}
			files[name] = b
		}
		files["_headers"] = []byte(headers + chatHeaders)
		b, err := json.MarshalIndent(chat, "", " ")
		if err != nil {
			return nil, err
		}
		files["chat.json"] = b
	}
	b, err := json.MarshalIndent(site, "", " ")
	if err != nil {
		return nil, err
	}
	files["state.json"] = b
	return files, nil
}

// SavePublic writes the site to the public-site folder. It sits beside the
// data folder, never inside it, so uploading it cannot take private data along.
func (s *Store) SavePublic(web fs.FS) (string, error) {
	d, err := s.Get()
	if err != nil {
		return "", err
	}
	c, err := s.siteChat()
	if err != nil {
		return "", err
	}
	dir, err := s.beside("public-site")
	if err != nil {
		return "", err
	}
	return dir, writeSite(d, c, web, dir, s.now())
}

func (s *Store) beside(name string) (string, error) {
	data, err := filepath.Abs(s.dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(data), name), nil
}

func writeSite(d *Doc, c *Chat, web fs.FS, dir string, now time.Time) error {
	files, err := PublicFiles(d, c, web, now)
	if err != nil {
		return err
	}
	// A chat record that was taken back must not stay from last time.
	for _, name := range chatPages {
		if files[name] != nil {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for name, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
