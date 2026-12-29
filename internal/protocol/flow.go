package protocol

import (
	"errors"
	"fmt"
)

// maxStages is the most stages a flow may have.
const maxStages = 12

type wireFlow struct {
	Title  string         `json:"title"`
	Stages []wireStage    `json:"stages"`
	Cards  []wireFlowCard `json:"cards"`
	Key    []wireKeyEntry `json:"key"`
}

type wireKeyEntry struct {
	Color string `json:"color"`
	Text  string `json:"text"`
}

type wireStage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Note  string `json:"note"`
}

type wireFlowCard struct {
	ID    string `json:"id"`
	Stage string `json:"stage"`
	Name  string `json:"name"`
	Note  string `json:"note"`
	Color string `json:"color"`

	Click *wireAction `json:"click"`
}

func (w *wireFlow) message() (Message, error) {
	if n := len(w.Stages); n < 1 || n > maxStages {
		return nil, fmt.Errorf("stages: got %d, want 1 to %d", n, maxStages)
	}
	flow := Flow{Title: Sanitize(w.Title)}
	stages := map[string]bool{}
	for i, s := range w.Stages {
		switch {
		case s.ID == "":
			return nil, fmt.Errorf("stage %d: id is required", i+1)
		case stages[s.ID]:
			return nil, fmt.Errorf("stage %d: id %q is taken", i+1, s.ID)
		}
		stages[s.ID] = true
		flow.Stages = append(flow.Stages,
			Stage{ID: s.ID, Title: Sanitize(s.Title), Note: Sanitize(s.Note)})
	}
	cards := map[place]bool{}
	for i, c := range w.Cards {
		if err := c.check(stages, cards); err != nil {
			return nil, fmt.Errorf("card %d: %w", i+1, err)
		}
		click, err := c.Click.action()
		if err != nil {
			return nil, fmt.Errorf("card %d: click: %w", i+1, err)
		}
		color, err := parseColor(c.Color)
		if err != nil {
			return nil, fmt.Errorf("card %d: %w", i+1, err)
		}
		cards[place{c.ID, c.Stage}] = true
		flow.Cards = append(flow.Cards, FlowCard{
			ID: c.ID, Stage: c.Stage, Click: click,
			Name: Sanitize(c.Name), Note: Sanitize(c.Note), Color: color,
		})
	}
	for i, k := range w.Key {
		color, err := parseColor(k.Color)
		if err != nil {
			return nil, fmt.Errorf("key %d: %w", i+1, err)
		}
		flow.Key = append(flow.Key, KeyEntry{Color: color, Text: Sanitize(k.Text)})
	}
	return flow, nil
}

// place is a card in one stage.
type place struct{ id, stage string }

// check says what is wrong with c, given the stages there are and the places
// of the cards before it.
func (c wireFlowCard) check(stages map[string]bool, taken map[place]bool) error {
	switch {
	case c.ID == "":
		return errors.New("id is required")
	case taken[place{c.ID, c.Stage}]:
		return fmt.Errorf("id %q is taken in stage %q", c.ID, c.Stage)
	case !stages[c.Stage]:
		return fmt.Errorf("no stage %q", c.Stage)
	}
	return nil
}
