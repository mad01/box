package cli

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mad01/box/internal/feedview"
	"github.com/mad01/box/internal/listview"
	"github.com/mad01/box/internal/order"
	"github.com/mad01/box/internal/render"
	"github.com/mad01/box/internal/rexplugin"
	"github.com/mad01/box/internal/source"
)

func TestListOptions(t *testing.T) {
	defaults := listview.Config{Style: render.CardSpace}
	tests := []struct {
		name  string
		given json.RawMessage
		want  listview.Config
	}{
		{"none", nil, defaults},
		{"empty", json.RawMessage(`{}`), defaults},
		{
			"one",
			json.RawMessage(`{"rank":true}`),
			listview.Config{Style: render.CardSpace, Rank: true},
		},
		{
			"all",
			json.RawMessage(`{"card_style":"box","newest":"top","esc_quits":true,` +
				`"wrap_last":true,"rank":true}`),
			listview.Config{
				Style: render.CardBox, Newest: order.Top, EscQuits: true, WrapLast: true, Rank: true,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got listview.Config
			if err := flagOptions(listFlags(&got)).set(tt.given); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("options %s set %+v, want %+v", tt.given, got, tt.want)
			}
		})
	}
}

func TestFeedOptions(t *testing.T) {
	tests := []struct {
		name  string
		given json.RawMessage
		want  feedview.Config
	}{
		{"none", nil, feedview.Config{Max: 1000}},
		{
			"all",
			json.RawMessage(`{"max":5,"card_style":"line","newest":"top","wrap_last":true,` +
				`"clock":"date-time"}`),
			feedview.Config{
				Max: 5, Style: render.CardLine, Newest: order.Top, WrapLast: true,
				Clock: feedview.ClockDateTime,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got feedview.Config
			if err := flagOptions(feedFlags(&got)).set(tt.given); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("options %s set %+v, want %+v", tt.given, got, tt.want)
			}
		})
	}
}

func TestProducerOptions(t *testing.T) {
	var got source.Request
	err := producerOptions(&got).set(json.RawMessage(
		`{"command":["sh","-c","exit"],"env":{"PATH":"/bin","A":"x=y"},"cwd":"/tmp"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := source.Request{
		Argv: []string{"sh", "-c", "exit"}, Env: []string{"A=x=y", "PATH=/bin"}, Dir: "/tmp",
	}
	if !slices.Equal(got.Argv, want.Argv) || !slices.Equal(got.Env, want.Env) ||
		got.Dir != want.Dir {
		t.Errorf("the options set %+v, want %+v", got, want)
	}
}

func TestBlockRefusesOptions(t *testing.T) {
	const (
		listNames = "want one of card_style, command, cursor_events, cwd, env, esc_quits, newest, pictures, rank, text_size, wrap_last"
		feedNames = "want one of card_style, clock, command, cwd, env, max, newest, no_margin, wrap_last"
		noProgram = "command: want an array of strings that starts with the program"
	)
	tests := []struct {
		name, flavor, options string
		want                  []string
	}{
		{"unknown", "list", `{"nope":1}`, []string{`no option "nope", ` + listNames}},
		{"unknown to a feed", "feed", `{"rank":true}`, []string{`no option "rank", ` + feedNames}},
		{
			"a flag's spelling",
			"list",
			`{"card-style":"line"}`,
			[]string{`no option "card-style", ` + listNames},
		},
		{
			"a flag that is no option",
			"list",
			`{"out":"f"}`,
			[]string{`no option "out", ` + listNames},
		},
		{
			"values there are none of",
			"list",
			`{"card_style":"fancy","newest":"middle"}`,
			[]string{
				`card_style: render: card style "fancy" is not one of none, space, line, box`,
				`newest: order: newest "middle" is not one of bottom, top`,
			},
		},
		{"a string for a boolean", "list", `{"rank":"true"}`, []string{"rank: want a boolean"}},
		{"a boolean for a string", "list", `{"newest":true}`, []string{"newest: want a string"}},
		{"null", "list", `{"rank":null}`, []string{"rank: want a boolean"}},
		{"not an object", "list", `["rank"]`, []string{"want an object"}},
		{"a string for an integer", "feed", `{"max":"5"}`, []string{"max: want an integer"}},
		{"a part of an entry", "feed", `{"max":1.5}`, []string{"max: want an integer"}},
		{"no entries", "feed", `{"max":0}`, []string{"max: must be at least 1, got 0"}},
		{"a command line", "list", `{"command":"cat f"}`, []string{noProgram}},
		{"an empty command", "list", `{"command":[]}`, []string{noProgram}},
		{"a command with no program", "list", `{"command":["","f"]}`, []string{noProgram}},
		{
			"a list for env",
			"feed",
			`{"command":["cat"],"env":["A=b"]}`,
			[]string{"env: want an object of strings"},
		},
		{
			"a bad name in env",
			"feed",
			`{"command":["cat"],"env":{"A=b":"c"}}`,
			[]string{`env: "A=b" cannot name a variable`},
		},
		{
			"a relative cwd",
			"feed",
			`{"command":["cat"],"cwd":"~/x"}`,
			[]string{"cwd: want an absolute path"},
		},
		{"cwd alone", "feed", `{"cwd":"/tmp"}`, []string{"env and cwd need a command"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newCardBlock(tt.flavor, json.RawMessage(tt.options), nil)
			if _, ok := errors.AsType[rexplugin.InvalidInputError](err); !ok {
				t.Fatalf("a block with options %s = %v, want an InvalidInputError", tt.options, err)
			}
			if want := "options: " + strings.Join(tt.want, "; "); err.Error() != want {
				t.Errorf("a block with options %s = %v, want %s", tt.options, err, want)
			}
		})
	}
}
