package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mad01/box/internal/protocol"
)

// clickAt is what a terminal sends for a left click at a cell, from 1.
func clickAt(column, row int) string { return fmt.Sprintf("\x1b[<0;%d;%dM", column, row) }

func TestFlowBlockClicks(t *testing.T) {
	const (
		emits    = `{"id":"a","stage":"new","name":"api#1","click":{"emit":"triage"}}`
		noAction = `{"id":"a","stage":"new","name":"api#1"}`
		release  = "\x1b[<0;30;4m"
	)
	onCard := clickAt(30, 4)
	event := actionEvent + ` {"action":"triage","id":"a"}`
	for name, tc := range map[string]struct {
		answer, card string
		sent         []string // each clickAgain after the one before
		want         []string
	}{
		"a card":              {yesImages, emits, []string{onCard, release}, []string{event}},
		"with the focus":      {yesImages, emits, []string{focusIn + onCard}, []string{event}},
		"twice, some time on": {yesImages, emits, []string{onCard, onCard}, []string{event, event}},
		"a double click":      {yesImages, emits, []string{onCard + release + onCard}, []string{event}},
		"beside the card":     {yesImages, emits, []string{clickAt(5, 4)}, nil},
		"the right button":    {yesImages, emits, []string{"\x1b[<2;30;4M"}, nil},
		"no action":           {yesImages, noAction, []string{onCard}, nil},
		"text":                {noImages, emits, []string{onCard}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openFlow(t, tc.answer)
				events := &sentEvents{}
				o.emitter = eventEmitter{events}
				applyFlow(t, o.flowBlock, flowMessage(tc.card))
				asks := strings.Contains(o.drawn(), watchClicks)
				if want := tc.answer == yesImages; asks != want {
					t.Errorf("the block asks for clicks: %v, want %v", asks, want)
				}
				for _, sent := range tc.sent {
					o.press(t, sent)
					time.Sleep(clickAgain)
					synctest.Wait()
				}
				if !slices.Equal(events.events, tc.want) {
					t.Errorf("the block sent %q, want %q", events.events, tc.want)
				}
			})
		})
	}
}

func TestFlowBlockClickRunsACommand(t *testing.T) {
	b := emptyFlowBlock()
	b.starter = actionStarter{env: []string{"WHO=me"}}
	file := filepath.Join(t.TempDir(), "out")
	b.act(protocol.FlowCard{ID: "a", Click: &protocol.Action{
		Run: []string{"/bin/sh", "-c", `printf %s "$WHO" >"$1"`, "sh", file},
	}})
	waitUntil(t, "the command to run with the block's environment", func() bool {
		got, _ := os.ReadFile(file)
		return string(got) == "me"
	})
}

func TestFlowBlockSaysWhatAClickGotWrong(t *testing.T) {
	pane := emptyFlowBlock()
	pane.act(protocol.FlowCard{ID: "a", Click: &protocol.Action{Emit: "triage"}})
	if _, problem, _ := pane.current(); problem != "click: "+errNoFlowBlock.Error() {
		t.Errorf("the first row says %q", problem)
	}
}

func TestFlowBlockTakesTheOptionsOfItsClicks(t *testing.T) {
	events := &sentEvents{}
	b, err := newFlowBlock(json.RawMessage(`{}`), events)
	if err != nil {
		t.Fatal(err)
	}
	b.act(protocol.FlowCard{ID: "a", Click: &protocol.Action{Emit: "triage"}})
	if len(events.events) != 1 || b.starter == nil {
		t.Errorf("a new block sent %q, want one event, and a starter", events.events)
	}
}
