package protocol

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeFlow(t *testing.T) {
	got, err := Decode([]byte(`{"type":"flow","title":"PR\u001bFLOW",
		"stages":[{"id":"new","title":"Opened","note":"1\u001bPR"},{"id":"old"}],
		"cards":[{"id":"a\u001b","stage":"new","name":"api#1","note":"failed","color":"red",
			"click":{"run":["open","u"]}},
			{"id":"a\u001b","stage":"old","name":"api#1"}],"key":[{"color":"red","text":"failed"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Flow{
		Title:  "PR FLOW",
		Stages: []Stage{{ID: "new", Title: "Opened", Note: "1 PR"}, {ID: "old"}},
		Cards: []FlowCard{{
			ID: "a\x1b", Stage: "new", Name: "api#1", Note: "failed", Color: ColorRed,
			Click: &Action{Run: []string{"open", "u"}},
		}, {ID: "a\x1b", Stage: "old", Name: "api#1", Color: ColorDefault}},
		Key: []KeyEntry{{Color: ColorRed, Text: "failed"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decode = %+v, want %+v", got, want)
	}
}

func TestDecodeFlowRefuses(t *testing.T) {
	const stage = `{"id":"new","title":"Opened"}`
	for name, tc := range map[string]struct{ stages, cards, want string }{
		"no stages":     {``, ``, "stages: got 0"},
		"a stage twice": {stage + "," + stage, ``, `id "new" is taken`},
		"a color that is none": {
			stage, `{"id":"a","stage":"new","color":"pink"}`, `card 1: unknown color "pink"`,
		},
		"a stage without an id": {
			`{"title":"Opened"}`, ``, "stage 1: id is required",
		},
		"a card without an id": {stage, `{"stage":"new"}`, "card 1: id is required"},
		"a card twice in a stage": {
			stage, `{"id":"a","stage":"new"},{"id":"a","stage":"new"}`, `card 2: id "a" is taken in stage "new"`,
		},
		"a click that does nothing": {
			stage, `{"id":"a","stage":"new","click":{}}`, "card 1: click: set one of run and emit",
		},
		"a card in no stage": {stage, `{"id":"a","stage":"old"}`, `no stage "old"`},
	} {
		t.Run(name, func(t *testing.T) {
			line := `{"type":"flow","stages":[` + tc.stages + `],"cards":[` + tc.cards + `]}`
			_, err := Decode([]byte(line))
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Decode error = %v, want ErrInvalid with %q", err, tc.want)
			}
		})
	}
}
