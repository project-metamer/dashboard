package tracker

import (
	"errors"
	"slices"
	"time"
)

// AI is the record of what the project's AI help cost. Uses are estimates of
// single pieces of work. Paid is what the owner was really charged, which for
// a monthly plan cannot be tied to one piece of work.
type AI struct {
	Uses []AIUse  `json:"uses"`
	Paid []AIPaid `json:"paid"`
}

type AIUse struct {
	ID   string `json:"id"`
	Date string `json:"date"`
	Text string `json:"text"`
	// Stage is a stage number, or 0 for the whole project.
	Stage int `json:"stage"`
	// Phase is "planning", "execution" or "review".
	Phase string `json:"phase"`
	// Low and High are a range in dollars. Without them there is no estimate.
	Low  *float64 `json:"low,omitempty"`
	High *float64 `json:"high,omitempty"`
	// How says where the estimate came from, and By who made it.
	How    string `json:"how,omitempty"`
	By     string `json:"by"`
	Public bool   `json:"public,omitempty"`
}

type AIPaid struct {
	ID     string  `json:"id"`
	Date   string  `json:"date"`
	Text   string  `json:"text"`
	Amount float64 `json:"amount"`
	Public bool    `json:"public,omitempty"`
}

// sizes are the quick guesses offered when adding an entry.
var sizes = map[string][]float64{"small": {0, 1}, "medium": {1, 5}, "large": {5, 15}, "unsure": nil}

func (d *Doc) addUse(o Op, id string, now time.Time) error {
	if o.Stage != 0 && d.stage(o.Stage) == nil {
		return errMissing
	}
	if !slices.Contains([]string{"planning", "execution", "review"}, o.Value) {
		return errors.New("choose planning, execution or review")
	}
	r, ok := sizes[o.Size]
	if !ok {
		return errors.New("choose a size")
	}
	u := AIUse{ID: id, Date: now.Format("2006-01-02"), Text: o.Text, Stage: o.Stage, Phase: o.Value, By: d.Owner}
	if r != nil {
		low, high := r[0], r[1]
		u.Low, u.High, u.How = &low, &high, "Guessed from the size of the job"
	}
	d.AI.Uses = append([]AIUse{u}, d.AI.Uses...)
	return nil
}

// shareAI makes one entry public or private, or every use with "ai-all".
func (d *Doc) shareAI(id string, on bool) bool {
	found := id == "ai-all"
	for i := range d.AI.Uses {
		if u := &d.AI.Uses[i]; id == "ai-all" || u.ID == id {
			u.Public, found = on, true
		}
	}
	for i := range d.AI.Paid {
		if p := &d.AI.Paid[i]; p.ID == id {
			p.Public, found = on, true
		}
	}
	return found
}

type publicAI struct {
	Uses []publicUse  `json:"uses"`
	Paid []publicPaid `json:"paid,omitempty"`
}

type publicUse struct {
	Date  string   `json:"date"`
	Text  string   `json:"text"`
	Stage int      `json:"stage"`
	Phase string   `json:"phase"`
	Low   *float64 `json:"low,omitempty"`
	High  *float64 `json:"high,omitempty"`
	How   string   `json:"how,omitempty"`
	By    string   `json:"by"`
}

type publicPaid struct {
	Date   string  `json:"date"`
	Text   string  `json:"text"`
	Amount float64 `json:"amount"`
}

// public returns nil until the owner shows an entry. With prices left out,
// the uses keep their words and what was paid is not mentioned at all.
func (a AI) public(prices bool, text func(string) string) *publicAI {
	out := &publicAI{Uses: []publicUse{}, Paid: []publicPaid{}}
	for _, u := range a.Uses {
		t := text(u.Text)
		if !u.Public || t == "" {
			continue
		}
		p := publicUse{Date: u.Date, Text: t, Stage: u.Stage, Phase: u.Phase, By: u.By}
		if prices {
			p.Low, p.High, p.How = u.Low, u.High, u.How
		}
		out.Uses = append(out.Uses, p)
	}
	for _, p := range a.Paid {
		if p.Public && prices {
			out.Paid = append(out.Paid, publicPaid{Date: p.Date, Text: p.Text, Amount: p.Amount})
		}
	}
	if len(out.Uses)+len(out.Paid) == 0 {
		return nil
	}
	return out
}
