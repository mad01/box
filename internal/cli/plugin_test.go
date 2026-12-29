package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mad01/box/internal/rexplugin"
)

func TestPluginOutsideRexIsUsageError(t *testing.T) {
	if err := runPlugin("", io.Discard); !errors.Is(err, ErrUsage) {
		t.Errorf("runPlugin without pipes error = %v, want ErrUsage", err)
	}
}

// pluginMessage is a message of the plugin, with the fields the tests read.
type pluginMessage struct {
	Type     string
	ID       int
	Creators []rexplugin.Creator
	Error    *struct{ Code, Message string }
}

// servePlugin runs the plugin on messages of the server and a shutdown after
// them, and returns what the plugin answered.
func servePlugin(t *testing.T, messages ...string) []pluginMessage {
	t.Helper()
	cfg, err := pluginConfig(t.Output())
	if err != nil {
		t.Fatal(err)
	}
	messages = append(messages, `{"type":"shutdown","grace_ms":5000}`)
	var out bytes.Buffer
	in := strings.NewReader(strings.Join(messages, "\n"))
	if err := rexplugin.Serve(t.Context(), in, &out, cfg); err != nil {
		t.Fatal(err)
	}
	var answers []pluginMessage
	for line := range strings.Lines(out.String()) {
		var m pluginMessage
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("the plugin sent %q: %v", line, err)
		}
		answers = append(answers, m)
	}
	return answers
}

func TestPluginOffersFlavorsAndEvents(t *testing.T) {
	creator := servePlugin(t, `{"type":"hello"}`)[0].Creators[0]

	option := func(kind string, byDefault any, description string) map[string]any {
		return map[string]any{"type": kind, "default": byDefault, "description": description}
	}
	text := map[string]any{"type": "string"}
	command := map[string]any{
		"type": "array", "items": text,
		"description": "the program that prints the block's card messages as JSON Lines, " +
			"and its arguments, started with no shell",
	}
	env := map[string]any{
		"type": "object", "additionalProperties": text,
		"description": "variables for the command and a list's run actions, such as PATH, " +
			"on top of the Rex server's environment",
	}
	cwd := map[string]any{
		"type": "string",
		"description": "the folder the command and a list's run actions start in, " +
			"as an absolute path",
	}
	wrapLast := option("boolean", false,
		"give a card's last line a second row when it is too wide, broken at a space")
	textSize := option("integer", 100.0,
		"the size of the text in images, in PERCENT of the terminal's text")
	want := map[string]map[string]any{
		"list": {
			"card_style": option("string", "space",
				"set cards apart with STYLE: none, space, line, box"),
			"newest": option("string", "bottom",
				"put a card with a new id at the END of the list: bottom, top"),
			"esc_quits": option("boolean", false,
				"quit on esc when there are no marks and no filter to clear"),
			"wrap_last": wrapLast,
			"pictures": option(
				"boolean",
				false,
				"draw each card as an image where the terminal shows images, and as text elsewhere",
			),
			"rank": option("boolean", false,
				"while the filter holds text, show the best match first"),
			"text_size": textSize,
			"cursor_events": option("boolean", false,
				"send the event cursor when the cursor comes to rest on another card"),
			"command": command, "env": env, "cwd": cwd,
		},
		"feed": {
			"max": option("integer", 1000.0, "keep the newest N entries"),
			"card_style": option("string", "none",
				"set cards apart with STYLE: none, space, line, box"),
			"newest": option("string", "bottom",
				"show the newest entry at the END of the feed: bottom, top"),
			"wrap_last": wrapLast,
			"clock": option("string", "time",
				"draw each entry's time in FORM: time, date-time"),
			"no_margin": option("boolean", false, "start every row at the edge of the pane"),
			"command":   command, "env": env, "cwd": cwd,
		},
		"flow": {"command": command, "env": env, "cwd": cwd, "text_size": textSize},
		"board": {
			"file": map[string]any{
				"type":        "string",
				"description": "the board file, the one box board takes, as an absolute path",
			},
			"config": map[string]any{
				"type": "object",
				"description": "the board itself, in place of file: " +
					"an object with the keys of a board file",
			},
			"env": map[string]any{
				"type": "object", "additionalProperties": text,
				"description": "variables for the board's commands, such as PATH, " +
					"on top of the Rex server's environment",
			},
			"cwd": map[string]any{
				"type": "string",
				"description": "the folder the board's commands start in, " +
					"as an absolute path, in place of the board file's",
			},
		},
	}
	if len(creator.Flavors) != len(want) {
		t.Errorf("the plugin offers %d flavors, want %d", len(creator.Flavors), len(want))
	}
	for _, flavor := range creator.Flavors {
		var got any
		if err := json.Unmarshal(flavor.OptionsSchema, &got); err != nil {
			t.Fatal(err)
		}
		schema := map[string]any{
			"type": "object", "additionalProperties": false, "properties": want[flavor.Name],
		}
		if !reflect.DeepEqual(got, schema) {
			t.Errorf("the options schema of %s is %v, want %v", flavor.Name, got, schema)
		}
	}

	events := slices.Sorted(maps.Keys(creator.API.Events))
	if !slices.Equal(events, []string{"action", "cursor"}) {
		t.Errorf("the events are %q, want action and cursor", events)
	}
}

func TestPluginMakesEachFlavor(t *testing.T) {
	for _, flavor := range []string{"list", "feed", "flow"} {
		created := servePlugin(t,
			`{"type":"block.create","id":1,"block_id":"a","flavor":"`+flavor+`"}`)[0]
		if created.Type != "reply" || created.Error != nil {
			t.Errorf("a %s block got %+v, want a reply with no error", flavor, created)
		}
	}
	refused := servePlugin(t,
		`{"type":"block.create","id":1,"block_id":"a","flavor":"grid"}`)[0]
	if refused.Error == nil || refused.Error.Message != `no flavor "grid"` {
		t.Errorf("a grid block got %+v, want a refusal", refused.Error)
	}
}

func TestPluginRefusesABlockWithABadOption(t *testing.T) {
	refused := servePlugin(t,
		`{"type":"block.create","id":1,"block_id":"a","flavor":"list","options":{"nope":1}}`)[0]
	if refused.Error == nil || refused.Error.Code != "invalid_input" ||
		!strings.HasPrefix(refused.Error.Message, `options: no option "nope"`) {
		t.Errorf("a block with an unknown option got %+v, want a refusal", refused.Error)
	}
	created := servePlugin(t,
		`{"type":"block.create","id":1,"block_id":"a","flavor":"list","options":{"rank":true}}`)[0]
	if created.Type != "reply" || created.Error != nil {
		t.Errorf("a block with a good option got %+v, want a reply with no error", created)
	}
}
