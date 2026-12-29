package boardconfig

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mad01/box/internal/textview"
)

// viewsBoard returns a board file of the list panel a and the text panel b
// whose views are the flow mappings in views.
func viewsBoard(views ...string) string {
	return pair(listA,
		"show: text, input: {cursor: a}, views: ["+strings.Join(views, ", ")+"]")
}

const (
	summaryView = "{title: SUMMARY, run: [sum.sh, '{id}'], style: {syntax: spans}}"
	diffView    = "{title: DIFF, key: d, run: 'gh pr diff \"$1\"', style: {syntax: diff}}"
)

func TestParseViews(t *testing.T) {
	want := Panel{
		Name:  "b",
		Show:  ShowText,
		Style: Style{Border: BorderLine},
		Input: Input{Cursor: &Cursor{Panel: 0}},
		Views: []View{
			{
				Title: "SUMMARY", Syntax: textview.SyntaxSpans,
				Run: Command{Args: []string{"sum.sh", "{id}"}},
			},
			{
				Title: "DIFF", Key: "d", Syntax: textview.SyntaxDiff,
				Run: Command{Line: `gh pr diff "$1"`},
			},
		},
	}
	if got := mustParse(t, viewsBoard(summaryView, diffView)).Panels[1]; !reflect.DeepEqual(
		got,
		want,
	) {
		t.Errorf("panel =\n%+v\nwant\n%+v", got, want)
	}
}

// TestParseViewsFromJSON has the board as a Rex block gets it, where an object
// has no order.
func TestParseViewsFromJSON(t *testing.T) {
	data, err := json.Marshal(map[string]any{
		"layout": map[string]any{"columns": []string{"a", "b"}},
		"panels": map[string]any{
			"a": map[string]any{"show": "list", "input": map[string]any{"run": "ls"}},
			"b": map[string]any{
				"show": "text", "title": "PR", "input": map[string]any{"cursor": "a"},
				"views": []map[string]any{
					{"title": "Z", "run": "z"}, {"title": "A", "key": "y", "run": "a"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	p := mustParse(t, string(data)).Panels[1]
	if p.Title != "PR" || len(p.Views) != 2 || p.Views[0].Title != "Z" || p.Views[1].Key != "y" {
		t.Errorf("panel = %+v, want the title PR, then view Z before view A with key y", p)
	}
}

func TestParseViewTitleIsSanitized(t *testing.T) {
	p := mustParse(t, viewsBoard(`{title: "a\e[2Jb", run: x}`)).Panels[1]
	if got := p.Views[0].Title; got != "a [2Jb" {
		t.Errorf("Title = %q, want the escape replaced with a space", got)
	}
}

func TestParseViewErrors(t *testing.T) {
	keyed := func(key string) string {
		return viewsBoard(summaryView, "{title: DIFF, key: "+key+", run: x}")
	}
	const wantLetter = "panels.b.views item 2.key: want a letter from a to z, " +
		"since the board and its panels use the other keys; got "
	noChord := func(key, reason string) string {
		return `panels.b.views item 2.key: "` + key + `" cannot show a view, since ctrl+` + key +
			" has to show it from the other panel and " + reason + "; want another letter"
	}
	for _, tc := range []struct{ name, data, want string }{
		{"ctrl quits", keyed("c"), noChord("c", "ctrl+c quits the board")},
		{"ctrl is Tab", keyed("i"), noChord("i", "a terminal sends ctrl+i as Tab")},
		{"ctrl is Enter", keyed("m"), noChord("m", "a terminal sends ctrl+m as Enter")},
		{"ctrl can be Enter", keyed("j"), noChord("j", "a terminal can send ctrl+j for Enter")},
		{"ctrl can be Backspace", keyed("h"), noChord("h", "a terminal can send ctrl+h for Backspace")},
		{
			"ctrl quits, on the first view", viewsBoard("{title: A, key: c, run: x}"),
			"panels.b.views item 1.key: \"c\" cannot show a view",
		},
		{"key of the board", keyed("tab"), wantLetter + `"tab"`},
		{"key of a list", keyed("enter"), wantLetter + `"enter"`},
		{"key to quit", keyed("ctrl+c"), wantLetter + `"ctrl+c"`},
		{"space", keyed("' '"), wantLetter + `" "`},
		{"a capital", keyed("D"), wantLetter + `"D"`},
		{
			"key of another view",
			viewsBoard("{title: SUMMARY, key: d, run: x}", diffView),
			`panels.b.views item 2.key: "d" already shows view "SUMMARY"; want another letter`,
		},
		{
			"no key", viewsBoard(summaryView, "{title: DIFF, run: x}"),
			"panels.b.views item 2.key: missing; " +
				"set the letter that shows this view, only the first needs none",
		},
		{
			"no title", viewsBoard("{run: x}"),
			"panels.b.views item 1.title: missing; set the name the panel shows for this view",
		},
		{
			"empty title", viewsBoard("{title: ' ', run: x}"),
			"panels.b.views item 1.title: want a name; got an empty one",
		},
		{
			"no run", viewsBoard("{title: A}"),
			"panels.b.views item 1.run: missing; set the command whose output this view shows",
		},
		{
			"unknown key", viewsBoard("{title: A, input: {run: x}}"),
			"panels.b.views item 1.input: unknown key; want one of title, key, run, style",
		},
		{
			"unknown style", viewsBoard("{title: A, run: x, style: {border: none}}"),
			"panels.b.views item 1.style.border: unknown key; want one of syntax",
		},
		{
			"unknown syntax", viewsBoard("{title: A, run: x, style: {syntax: go}}"),
			`panels.b.views item 1.style.syntax: want one of none, diff, spans; got "go"`,
		},
		{"no views", viewsBoard(), "panels.b.views: want at least one view; got an empty list"},
		{
			"a mapping", pair(listA, "show: text, input: {cursor: a}, views: {d: x}"),
			"panels.b.views: want a list of views; got a mapping",
		},
		{
			"a view that is text", viewsBoard("x"),
			"panels.b.views item 1: want a mapping with the keys title, key, run, style",
		},
		{
			"run beside views",
			pair(listA, "show: text, input: {run: x, cursor: a}, views: ["+summaryView+"]"),
			"panels.b.input.run: each view has its own; set it in a view",
		},
		{
			"syntax beside views",
			pair(listA, "show: text, style: {syntax: diff}, input: {cursor: a}, views: ["+
				summaryView+"]"),
			"panels.b.style.syntax: each view has its own; set it under the style of a view",
		},
		{
			"no input", pair(listA, "show: text, views: ["+summaryView+"]"),
			"panels.b.input: missing; set cursor",
		},
		{
			"on a list", board("", "views: ["+summaryView+"]", ""),
			"panels.a.views: only a text panel takes views, not a list panel",
		},
	} {
		t.Run(tc.name, func(t *testing.T) { checkParseError(t, tc.data, tc.want) })
	}
}

func TestParseViewErrorNamesItsLine(t *testing.T) {
	checkParseError(t, `layout: {columns: [a, b]}
panels:
  a: {show: list, input: {run: ls}}
  b:
    show: text
    input: {cursor: a}
    views:
      - title: SUMMARY
        run: x
      - title: DIFF
        run: x
        key: esc
`, "line 12: panels.b.views item 2.key: want a letter")
}
