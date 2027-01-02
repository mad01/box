package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mad01/box/internal/host"
	"github.com/mad01/box/internal/rexplugin"
)

const (
	yesImages = "\x1b_Gi=4000000;OK\x1b\\\x1b[?62;22c"
	noImages  = "\x1b[?62;22c"
)

func flowMessage(cards string) string {
	return `[{"type":"flow","title":"PR FLOW","stages":[
		{"id":"new","title":"Opened"},
		{"id":"done","title":"Merged"}],"cards":[` + cards + `]}]`
}

func applyFlow(t *testing.T, b *flowBlock, messages string) host.ApplyResult {
	t.Helper()
	got, err := b.Call(t.Context(), applyMethod, json.RawMessage(`{"messages":`+messages+`}`))
	if err != nil {
		t.Fatal(err)
	}
	return got.(host.ApplyResult)
}

// openedFlow is a flow block with an open terminal, in a synctest bubble.
type openedFlow struct {
	*flowBlock
	keys    *io.PipeWriter
	resized chan rexplugin.Size
	ended   chan error
	cancel  context.CancelFunc
	output  output
}

// openFlow opens a terminal that gives answer when it is asked for images.
func openFlow(t *testing.T, answer string) *openedFlow {
	t.Helper()
	b, err := newFlowBlock(nil, &sentEvents{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	in, keys := io.Pipe()
	o := &openedFlow{
		flowBlock: b, keys: keys, cancel: cancel,
		resized: make(chan rexplugin.Size, 1), ended: make(chan error, 1),
	}
	go func() {
		o.ended <- b.RunTerminal(ctx, rexplugin.Terminal{
			Size:  rexplugin.Size{Columns: 86, Rows: 42, CellWidth: 17, CellHeight: 36},
			Input: in, Output: &o.output, Resized: o.resized,
		})
	}()
	t.Cleanup(func() {
		cancel()
		_ = keys.Close()
		_ = b.Close()
	})
	if answer != "" {
		o.press(t, answer)
	}
	return o
}

func (o *openedFlow) press(t *testing.T, keys string) {
	t.Helper()
	if _, err := io.WriteString(o.keys, keys); err != nil {
		t.Fatal(err)
	}
}

func (o *openedFlow) drawn() string {
	time.Sleep(3 * time.Second)
	synctest.Wait()
	return o.output.take()
}

func TestFlowBlockDrawsImagesAndMovesACard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openFlow(t, yesImages)
		applyFlow(t, o.flowBlock, flowMessage(`{"id":"a","stage":"new","name":"api#1"}`))
		if got := o.drawn(); !strings.Contains(got, "a=t,f=100,i=1,") {
			t.Fatalf("the block sent no image: %.200q", got)
		}
		if got := o.drawn(); got != "" {
			t.Errorf("a flow at rest wrote %.200q, want nothing", got)
		}
		applyFlow(t, o.flowBlock, flowMessage(`{"id":"a","stage":"done","name":"api#1"}`))
		// 0.9 seconds at 30 frames a second.
		if moves := strings.Count(o.drawn(), "a=p,i=2,"); moves < 20 || moves > 35 {
			t.Errorf("the card was placed %d times on its way, want about 28", moves)
		}
	})
}

func TestFlowBlockFallsBackToText(t *testing.T) {
	for name, answer := range map[string]string{"a no": noImages, "no answer": ""} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openFlow(t, answer)
				o.drawn()
				applyFlow(t, o.flowBlock,
					flowMessage(`{"id":"a","stage":"new","name":"api#1","note":"failed"}`))
				got := o.drawn()
				wantDrawn(t, "after "+name, got, "PR FLOW", "Opened 1", "api#1  failed")
				if strings.Contains(got, "\x1b_G") {
					t.Errorf("the block sent an image: %.200q", got)
				}
			})
		})
	}
}

func TestFlowBlockFollowsTheScheme(t *testing.T) {
	const darkReport, lightReport = "\x1b[?997;1n", "\x1b[?997;2n"
	// upload is the image of the lanes and their titles.
	upload := func(drawn string) string {
		_, after, _ := strings.Cut(drawn, "a=t,f=100,i=1,")
		image, _, _ := strings.Cut(after, "a=p,")
		return image
	}
	first := func(t *testing.T, answer string) (*openedFlow, string) {
		o := openFlow(t, answer)
		applyFlow(t, o.flowBlock, flowMessage(`{"id":"a","stage":"new","name":"api#1"}`))
		return o, upload(o.drawn())
	}
	synctest.Test(t, func(t *testing.T) {
		o, dark := first(t, darkReport+yesImages)
		_, light := first(t, lightReport+yesImages)
		if dark == "" || light == "" || dark == light {
			t.Fatal("a light terminal got the same image as a dark one, or none")
		}
		o.press(t, darkReport)
		if got := o.drawn(); got != "" {
			t.Errorf("the scheme it had already drew %.100q", got)
		}
		o.press(t, lightReport)
		if upload(o.drawn()) != light {
			t.Error("a switch to light did not draw the light image")
		}
	})
}

func TestFlowBlockRepaints(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openFlow(t, yesImages)
		applyFlow(t, o.flowBlock, flowMessage(`{"id":"a","stage":"new","name":"api#1"}`))
		o.drawn()
		size := rexplugin.Size{Columns: 100, Rows: 40, CellWidth: 17, CellHeight: 36}
		for what, do := range map[string]func(){
			"r":          func() { o.press(t, "r") },
			"the focus":  func() { o.press(t, "\x1b[I") },
			"a new size": func() { o.resized <- size },
		} {
			do()
			if !strings.Contains(o.drawn(), "a=t,f=100,i=1,") {
				t.Errorf("%s did not draw the images again", what)
			}
		}
		size.Columns, size.Rows = 20, 5
		o.resized <- size
		got := o.drawn()
		wantDrawn(t, "with no room", got, "PR FLOW", "Opened 1")
		if !strings.Contains(got, "a=d,d=A") {
			t.Error("the images stay behind the text")
		}
	})
}

func TestFlowBlockClosesOnCtrlC(t *testing.T) {
	for name, answer := range map[string]string{"while it waits": "", "later": yesImages} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				o := openFlow(t, answer)
				o.press(t, "\x03")
				if err := <-o.ended; err != nil {
					t.Errorf("RunTerminal = %v after Ctrl+C, want nil", err)
				}
			})
		})
	}
}

func TestFlowBlockEndsWithItsTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := openFlow(t, yesImages)
		o.drawn()
		o.cancel()
		if err := <-o.ended; !errors.Is(err, context.Canceled) {
			t.Errorf("RunTerminal = %v, want context.Canceled", err)
		}
	})
}

func TestFlowBlockReportsABadMessage(t *testing.T) {
	b, err := newFlowBlock(nil, &sentEvents{})
	if err != nil {
		t.Fatal(err)
	}
	got := applyFlow(t, b, `[{"type":"card","id":"a","lines":["x"]},{"type":"nope"}]`)
	if got.Applied != 0 || len(got.Errors) != 2 ||
		got.Errors[0].Error != "a flow takes only flow messages" {
		t.Errorf("apply = %+v, want both refused", got)
	}
}

func TestFlowBlockShowsItsProducer(t *testing.T) {
	const line = `{"type":"flow","title":"T","stages":[{"id":"s","title":"S"}]}`
	options, err := json.Marshal(map[string]any{
		"command": []string{
			"/bin/sh",
			"-c",
			`printf '%s\n' "$1"; echo broken >&2; exit 3`,
			"sh",
			line,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := newFlowBlock(options, &sentEvents{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	waitUntil(t, "the flow and why the producer ended", func() bool {
		flow, problem, _ := b.current()
		return flow.Title == "T" && strings.Contains(problem, "broken")
	})
}
