package tracker

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Op is one change. Only the fields a change needs are set.
type Op struct {
	Op    string    `json:"op"`
	ID    string    `json:"id"`
	Stage int       `json:"stage"`
	Group int       `json:"group"`
	Text  string    `json:"text"`
	Why   string    `json:"why"`
	Value string    `json:"value"`
	Size  string    `json:"size"`
	On    bool      `json:"on"`
	Paid  *float64  `json:"paid"`
	Set   *Settings `json:"set"`
}

var errMissing = errors.New("that item is not in the tracker any more")

const maxText = 4000

func apply(d *Doc, o Op, now time.Time) error {
	at := now.Format(time.RFC3339)
	o.Text, o.Why = strings.TrimSpace(o.Text), strings.TrimSpace(o.Why)
	if len(o.Text) > maxText || len(o.Why) > maxText {
		return errors.New("that text is too long to save")
	}
	newID := func(p string) string { return fmt.Sprintf("%s-%d", p, now.UnixNano()) }
	log := func(f string, a ...any) {
		d.History = append(d.History, Event{At: at, Text: fmt.Sprintf(f, a...)})
		if n := len(d.History); n > 1000 {
			d.History = d.History[n-1000:]
		}
	}
	needText := func() error {
		if o.Text == "" {
			return errors.New("write something first")
		}
		return nil
	}

	switch o.Op {
	case "step.done":
		s, _, st := d.step(o.ID)
		if st == nil {
			return errMissing
		}
		if !o.On {
			st.Done = ""
			log("Unticked: %s", st.Text)
			return nil
		}
		if st.Kind == "result" {
			return errors.New("record pass or did not pass for this step")
		}
		st.Done, st.Aside = at, ""
		for _, p := range s.Parts {
			if (st.Part == "all" || st.Part == p.ID) && p.Status == "to order" {
				p.Status = "ordered"
			}
			if st.Kind == "wait" && p.Status == "ordered" {
				p.Status = "arrived"
			}
		}
		log("Done: %s", st.Text)
	case "step.aside":
		_, _, st := d.step(o.ID)
		if st == nil {
			return errMissing
		}
		if o.On {
			if o.Text == "" {
				o.Text = "No reason written"
			}
			st.Aside = o.Text
			log("Set aside: %s", st.Text)
		} else {
			st.Aside = ""
			log("Picked back up: %s", st.Text)
		}
	case "step.note":
		_, _, st := d.step(o.ID)
		if st == nil {
			return errMissing
		}
		st.Note = o.Text
	case "step.add":
		if err := needText(); err != nil {
			return err
		}
		if err := d.addStep(o.Stage, o.Group, newID("own"), o.Text); err != nil {
			return err
		}
		log("Added a step: %s", o.Text)
	case "note.step":
		for i, n := range d.Notes {
			if n.ID != o.ID {
				continue
			}
			if err := d.addStep(o.Stage, o.Group, newID("own"), n.Text); err != nil {
				return err
			}
			d.Notes = append(d.Notes[:i], d.Notes[i+1:]...)
			log("Turned a note into a step: %s", n.Text)
			return nil
		}
		return errMissing
	case "step.delete":
		_, g, st := d.step(o.ID)
		if st == nil {
			return errMissing
		}
		if !st.Own {
			return errors.New("only steps you added can be removed")
		}
		for i, x := range g.Steps {
			if x == st {
				g.Steps = append(g.Steps[:i], g.Steps[i+1:]...)
				break
			}
		}
		log("Removed a step: %s", st.Text)
	case "part.status":
		p := d.part(o.ID)
		if p == nil {
			return errMissing
		}
		switch o.Value {
		case "to order", "ordered", "arrived":
		default:
			return errors.New("unknown part status")
		}
		p.Status = o.Value
		log("%s: %s", p.Name, o.Value)
	case "part.paid":
		p := d.part(o.ID)
		if p == nil {
			return errMissing
		}
		if o.Paid != nil && (*o.Paid < 0 || *o.Paid > 1e6) {
			return errors.New("that price does not look right")
		}
		p.Paid = o.Paid
	case "stage.result":
		s := d.stage(o.Stage)
		if s == nil {
			return errMissing
		}
		if o.Value != "pass" && o.Value != "fail" {
			return errors.New("choose passed or did not pass")
		}
		s.Results = append(s.Results, Result{At: at, Outcome: o.Value, Text: o.Text})
		for _, g := range s.Groups {
			for _, st := range g.Steps {
				if st.Kind == "result" {
					st.Done = at
				}
			}
		}
		if o.Value == "pass" {
			log("Stage %d passed: %s", s.ID, s.Title)
		} else {
			log("Stage %d did not pass: %s", s.ID, s.Title)
		}
	case "stage.repeat":
		s := d.stage(o.Stage)
		if s == nil || o.Group < 1 || o.Group > len(s.Groups) {
			return errMissing
		}
		for _, g := range s.Groups[o.Group-1:] {
			for _, st := range g.Steps {
				// Parts that already arrived do not need to arrive again.
				if st.Kind != "wait" {
					st.Done, st.Aside = "", ""
				}
			}
		}
		log("Stage %d: starting again from \"%s\"", s.ID, s.Groups[o.Group-1].Title)
	case "question.answer":
		if err := needText(); err != nil {
			return err
		}
		for i, q := range d.Questions {
			if q.ID == o.ID {
				d.Questions = append(d.Questions[:i], d.Questions[i+1:]...)
				d.Decisions = append([]Decision{{ID: newID("d"), Text: o.Text, Why: q.Text, Topic: "Answered", By: d.Owner, Date: now.Format("2006-01-02")}}, d.Decisions...)
				log("Decided: %s", o.Text)
				return nil
			}
		}
		return errMissing
	case "question.add":
		if err := needText(); err != nil {
			return err
		}
		d.Questions = append(d.Questions, Question{ID: newID("q"), Text: o.Text})
	case "decision.add":
		if err := needText(); err != nil {
			return err
		}
		d.Decisions = append([]Decision{{ID: newID("d"), Text: o.Text, Why: o.Why, By: d.Owner, Date: now.Format("2006-01-02")}}, d.Decisions...)
		log("Decided: %s", o.Text)
	case "ai.add":
		if err := needText(); err != nil {
			return err
		}
		if err := d.addUse(o, newID("ai"), now); err != nil {
			return err
		}
		log("AI use added: %s", o.Text)
	case "ai.paid":
		if err := needText(); err != nil {
			return err
		}
		if o.Paid == nil || *o.Paid < 0 || *o.Paid > 1e6 {
			return errors.New("enter the amount in dollars")
		}
		d.AI.Paid = append([]AIPaid{{ID: newID("aipaid"), Date: now.Format("2006-01-02"), Text: o.Text, Amount: *o.Paid}}, d.AI.Paid...)
	case "ai.delete":
		n := len(d.AI.Uses) + len(d.AI.Paid)
		d.AI.Uses = slices.DeleteFunc(d.AI.Uses, func(u AIUse) bool { return u.ID == o.ID })
		d.AI.Paid = slices.DeleteFunc(d.AI.Paid, func(p AIPaid) bool { return p.ID == o.ID })
		if len(d.AI.Uses)+len(d.AI.Paid) == n {
			return errMissing
		}
	case "public":
		// ID is a decision, a question, an AI entry, "ai-all", or
		// "result-<stage>-<number>".
		if d.shareAI(o.ID, o.On) {
			return nil
		}
		var stage, n int
		if _, err := fmt.Sscanf(o.ID, "result-%d-%d", &stage, &n); err == nil {
			s := d.stage(stage)
			if s == nil || n < 0 || n >= len(s.Results) {
				return errMissing
			}
			s.Results[n].Public = o.On
			return nil
		}
		for i := range d.Decisions {
			if d.Decisions[i].ID == o.ID {
				d.Decisions[i].Public = o.On
				return nil
			}
		}
		for i := range d.Questions {
			if d.Questions[i].ID == o.ID {
				d.Questions[i].Public = o.On
				return nil
			}
		}
		return errMissing
	case "published":
		if d.Publish == nil {
			return errMissing
		}
		d.Publish.Sent = at
		log("Published the website")
	case "note.add":
		if err := needText(); err != nil {
			return err
		}
		d.Notes = append([]Note{{ID: newID("n"), Text: o.Text, At: at}}, d.Notes...)
	case "note.done", "note.delete":
		for i := range d.Notes {
			if d.Notes[i].ID != o.ID {
				continue
			}
			if o.Op == "note.delete" {
				d.Notes = append(d.Notes[:i], d.Notes[i+1:]...)
			} else if o.On {
				d.Notes[i].Done = at
			} else {
				d.Notes[i].Done = ""
			}
			return nil
		}
		return errMissing
	case "settings":
		if o.Set == nil {
			return errMissing
		}
		d.Settings = *o.Set
	default:
		return fmt.Errorf("unknown change %q", o.Op)
	}
	return nil
}

// addStep puts a step the owner wrote at the end of a group. Own steps are
// never published.
func (d *Doc) addStep(stage, group int, id, text string) error {
	s := d.stage(stage)
	if s == nil || group < 1 || group > len(s.Groups) {
		return errMissing
	}
	g := s.Groups[group-1]
	at := len(g.Steps)
	// A stage ends by recording its result, so new steps go before that.
	if at > 0 && g.Steps[at-1].Kind == "result" {
		at--
	}
	g.Steps = append(g.Steps[:at], append([]*Step{{ID: id, Text: text, Own: true}}, g.Steps[at:]...)...)
	return nil
}
