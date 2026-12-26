// Package tracker holds the Project Metamer tracker: its data, the changes
// that can be made to it, and the web handler both programs share.
package tracker

import "encoding/json"

type Doc struct {
	Format    int        `json:"format"`
	Rev       int        `json:"rev"`
	Project   string     `json:"project"`
	Maker     *Maker     `json:"maker,omitempty"`
	Owner     string     `json:"owner"`
	About     string     `json:"about"`
	Source    string     `json:"source"`
	PlanLink  string     `json:"planLink"`
	PartsNote string     `json:"partsNote,omitempty"`
	Stages    []*Stage   `json:"stages"`
	Decisions []Decision `json:"decisions"`
	Questions []Question `json:"questions"`
	Notes     []Note     `json:"notes"`
	AI        AI         `json:"ai"`
	History   []Event    `json:"history"`
	Settings  Settings   `json:"settings"`
	Publish   *Publish   `json:"publish,omitempty"`
}

// Maker is who the project is by, shown small under its name on every page and
// on the public site, with how to say one word of the name.
type Maker struct {
	Name string `json:"name"`
	// Word is the word explained, Script is how its own language writes it,
	// Lang is that language's code and IPA is how to say it.
	Word   string `json:"word,omitempty"`
	Script string `json:"script,omitempty"`
	Lang   string `json:"lang,omitempty"`
	IPA    string `json:"ipa,omitempty"`
}

// Publish says where the public site goes. Without it, the site files are only
// saved in a folder.
type Publish struct {
	// Repo is the Git address the host watches. The files go in its "site" folder.
	Repo string `json:"repo"`
	// Site is the public address.
	Site string `json:"site"`
	// Sent is when this tracker was last published.
	Sent string `json:"sent,omitempty"`
}

type Stage struct {
	ID     int     `json:"id"`
	Title  string  `json:"title"`
	Why    string  `json:"why"`
	Budget float64 `json:"budget"`
	PassIf string  `json:"passIf"`
	// IfFails says what to do when the stage does not pass.
	IfFails string `json:"ifFails"`
	// RepeatFrom is the 1-based group to start again from after a fail.
	RepeatFrom int      `json:"repeatFrom"`
	Groups     []*Group `json:"groups"`
	Parts      []*Part  `json:"parts"`
	Results    []Result `json:"results"`
}

type Group struct {
	Title string `json:"title"`
	// AnyOrder lets later steps be offered while an earlier one is set aside.
	AnyOrder bool    `json:"anyOrder,omitempty"`
	Steps    []*Step `json:"steps"`
}

type Step struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Warn   string `json:"warn,omitempty"`
	Link   string `json:"link,omitempty"`
	// Kind is empty, "wait" (parts in the post) or "result" (pass or stop).
	Kind string `json:"kind,omitempty"`
	// Who is "claude" when the AI does the work. Empty means the owner.
	Who string `json:"who,omitempty"`
	// Part is a part ID, or "all", marked as ordered when the step is done.
	Part  string `json:"part,omitempty"`
	Done  string `json:"done,omitempty"`
	Aside string `json:"aside,omitempty"`
	Note  string `json:"note,omitempty"`
	Own   bool   `json:"own,omitempty"`
}

type Part struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Price  *float64 `json:"price"`
	Paid   *float64 `json:"paid,omitempty"`
	Where  string   `json:"where,omitempty"`
	Note   string   `json:"note,omitempty"`
	Status string   `json:"status"`
}

type Result struct {
	At      string `json:"at"`
	Outcome string `json:"outcome"`
	Text    string `json:"text,omitempty"`
	// Public lets Text appear on the public site. The outcome always does.
	Public bool `json:"public,omitempty"`
}

type Decision struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Why    string `json:"why,omitempty"`
	Topic  string `json:"topic,omitempty"`
	By     string `json:"by"`
	Date   string `json:"date,omitempty"`
	Public bool   `json:"public,omitempty"`
}

type Question struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	Public bool   `json:"public,omitempty"`
}

type Note struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	At   string `json:"at"`
	Done string `json:"done,omitempty"`
}

type Event struct {
	At   string `json:"at"`
	Text string `json:"text"`
}

type Settings struct {
	Theme     string `json:"theme"`
	Text      string `json:"text"`
	HideMoney bool   `json:"hideMoney"`
	// PublicPrices puts prices on the public site.
	PublicPrices bool `json:"publicPrices"`
}

func parse(b []byte) (*Doc, error) {
	d := &Doc{}
	if err := json.Unmarshal(b, d); err != nil {
		return nil, err
	}
	// Pages expect lists, and files from before AI use was tracked have none.
	if d.AI.Uses == nil {
		d.AI.Uses = []AIUse{}
	}
	if d.AI.Paid == nil {
		d.AI.Paid = []AIPaid{}
	}
	return d, nil
}

func (d *Doc) bytes() ([]byte, error) { return json.MarshalIndent(d, "", " ") }

func (d *Doc) stage(id int) *Stage {
	for _, s := range d.Stages {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (d *Doc) step(id string) (*Stage, *Group, *Step) {
	for _, s := range d.Stages {
		for _, g := range s.Groups {
			for _, st := range g.Steps {
				if st.ID == id {
					return s, g, st
				}
			}
		}
	}
	return nil, nil, nil
}

func (d *Doc) part(id string) *Part {
	for _, s := range d.Stages {
		for _, p := range s.Parts {
			if p.ID == id {
				return p
			}
		}
	}
	return nil
}
