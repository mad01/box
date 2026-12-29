package boardconfig

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/mad01/box/internal/protocol"
	"github.com/mad01/box/internal/textview"
)

// View is one of the views of a text panel: a command of its own for the
// cursor card, and how its output is drawn. The panel shows one at a time.
type View struct {
	// Title names the view in the panel's title and in the key hint,
	// sanitized for drawing and never empty.
	Title string
	// Key is the letter, a to z, that shows the view: with Ctrl from either
	// panel, and alone in the text panel. It is empty only for the first view,
	// which the key of the view on screen goes back to.
	Key string
	// Run is the command whose output the view shows.
	Run Command
	// Syntax says what the output is, which colors its lines.
	Syntax textview.Syntax
}

// noViewKey has the letters no view can have, since Ctrl and the letter has to
// show the view, each with the reason why it cannot.
var noViewKey = map[string]string{
	"c": "ctrl+c quits the board",
	"h": "a terminal can send ctrl+h for Backspace",
	"i": "a terminal sends ctrl+i as Tab",
	"j": "a terminal can send ctrl+j for Enter",
	"m": "a terminal sends ctrl+m as Enter",
}

// parseViews reads the views of a panel that shows show, from the panel
// mapping m: a list, so a board given as JSON keeps their order too. It
// returns nil when the panel sets none.
func parseViews(m mapping, show Show) ([]View, error) {
	if err := onlyFor(m, "views", show, ShowText); err != nil {
		return nil, err
	}
	v, ok := m.values["views"]
	if !ok {
		return nil, nil
	}
	if v.node.Kind != yaml.SequenceNode {
		return nil, v.at.errorf("want a list of views; got %s", describe(v.node))
	}
	if len(v.node.Content) == 0 {
		return nil, v.at.errorf("want at least one view; got an empty list")
	}
	views := make([]View, 0, len(v.node.Content))
	for i, n := range v.node.Content {
		n = deref(n)
		place := at{path: fmt.Sprintf("%s item %d", v.at.path, i+1), line: n.Line}
		view, err := parseView(field{at: place, node: n}, views)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

// parseView reads the view v holds, which comes after those in before.
func parseView(v field, before []View) (View, error) {
	m, err := v.fields("title", "key", "run", "style")
	if err != nil {
		return View{}, err
	}
	var view View
	title, err := m.require("title", "set the name the panel shows for this view")
	if err != nil {
		return View{}, err
	}
	if view.Title, err = title.text(); err != nil {
		return View{}, err
	}
	view.Title = protocol.Sanitize(view.Title)
	if strings.TrimSpace(view.Title) == "" {
		return View{}, title.at.errorf("want a name; got an empty one")
	}
	if view.Key, err = parseViewKey(m, before); err != nil {
		return View{}, err
	}
	run, err := m.require("run", "set the command whose output this view shows")
	if err != nil {
		return View{}, err
	}
	c, err := run.command()
	if err != nil {
		return View{}, err
	}
	view.Run = *c
	view.Syntax, err = parseViewStyle(m)
	return view, err
}

// parseViewKey reads the key of a view from its mapping m: a letter that no
// view in before has and that shows the view with Ctrl too, see noViewKey.
func parseViewKey(m mapping, before []View) (string, error) {
	v, ok := m.values["key"]
	if !ok {
		if len(before) == 0 {
			return "", nil
		}
		return "", m.at.key("key", m.at.line).errorf(
			"missing; set the letter that shows this view, only the first needs none")
	}
	key, err := v.text()
	if err != nil {
		return "", err
	}
	if !protocol.IsLetter(key) {
		return "", v.at.errorf("want a letter from a to z, since the board and its panels use "+
			"the other keys; got %q", key)
	}
	if reason, ok := noViewKey[key]; ok {
		return "", v.at.errorf("%q cannot show a view, since ctrl+%s has to show it from "+
			"the other panel and %s; want another letter", key, key, reason)
	}
	if i := slices.IndexFunc(before, func(b View) bool { return b.Key == key }); i >= 0 {
		return "", v.at.errorf(
			"%q already shows view %q; want another letter",
			key,
			before[i].Title,
		)
	}
	return key, nil
}

// parseViewStyle reads the style of a view from its mapping m. Its one key is
// syntax: the frame is the panel's.
func parseViewStyle(m mapping) (textview.Syntax, error) {
	v, ok := m.values["style"]
	if !ok {
		return textview.SyntaxNone, nil
	}
	sm, err := v.fields("syntax")
	if err != nil {
		return textview.SyntaxNone, err
	}
	var s textview.Syntax
	if v, ok := sm.values["syntax"]; ok {
		if err := v.enum(&s, textview.SyntaxNames()); err != nil {
			return textview.SyntaxNone, err
		}
	}
	return s, nil
}
