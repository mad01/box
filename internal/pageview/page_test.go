package pageview

import (
	"image/png"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
)

const testPage = `{"lines":["\u001b[1;36m[1/2] acme/api#112\u001b[0m","\u001b[1mfix: close the idle streams\u001b[0m"]}
{"edge":"#f1c26b","share":0.6,"lines":["\u001b[1;33m▲ RISK MEDIUM\u001b[0m","It changes how a stream ends."]}
{"edge":"#8be9fd","share":0.4,"lines":["by me","review: none","checks: 3 passed"]}
{"edge":"#8be9fd","lines":["\u001b[1;36mWHAT IT DOES\u001b[0m","• one two three four five six seven eight nine ten eleven twelve thirteen","• short"]}
`

func testModel(t *testing.T, width, height int) *Model {
	t.Helper()
	parts, err := Read(strings.NewReader(testPage))
	if err != nil {
		t.Fatal(err)
	}
	m := New(Config{Parts: parts, Keys: "yn", Footer: "y approve"})
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return m
}

func TestPageAsText(t *testing.T) {
	got := ansi.Strip(testModel(t, 50, 17).View().Content)
	want := strings.Join([]string{
		"[1/2] acme/api#112",
		"fix: close the idle streams",
		"╭───────────────────────────╮ ╭──────────────────╮",
		"│ ▲ RISK MEDIUM             │ │ by me            │",
		"│ It changes how a stream   │ │ review: none     │",
		"│ ends.                     │ │ checks: 3 passed │",
		"╰───────────────────────────╯ ╰──────────────────╯",
		"╭────────────────────────────────────────────────╮",
		"│ WHAT IT DOES                                   │",
		"│ • one two three four five six seven eight nine │",
		"│   ten eleven twelve thirteen                   │",
		"│ • short                                        │",
		"╰────────────────────────────────────────────────╯",
		"", "", "",
		"y approve",
	}, "\n")
	if got != want {
		t.Errorf("page:\n%s\nwant:\n%s", got, want)
	}
}

func TestPageScrollsAndEndsOnItsKeys(t *testing.T) {
	m := testModel(t, 50, 6)
	press := func(r rune) tea.Cmd {
		_, cmd := m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		return cmd
	}
	press('j')
	if got := ansi.Strip(m.View().Content); !strings.HasPrefix(got, "fix:") {
		t.Errorf("after j the page starts with %q", got)
	}
	for range 40 {
		press('j')
	}
	if want := 13 - 5; m.top != want {
		t.Errorf("the page scrolls to row %d, want it to stop at %d", m.top, want)
	}
	if press('x') != nil || m.Pressed() != "" {
		t.Error("x ends the page, and is none of its keys")
	}
	if press('y') == nil || m.Pressed() != "y" {
		t.Errorf("y does not end the page: pressed %q", m.Pressed())
	}
}

func TestPagePictures(t *testing.T) {
	m := testModel(t, 85, 40)
	pen, err := picture.NewPen(pixel.Cell{W: 17, H: 36}, 0, pixel.Dark)
	if err != nil {
		t.Fatal(err)
	}
	m.SetPen(pen)
	all := m.Pictures()
	if len(all) != 3 || all[0].Top != 3 || all[1].Top != 3 || all[1].Column != 51 ||
		all[2].Column != 0 {
		t.Fatalf("pictures = %+v", all)
	}
	if all[0].Rows != all[1].Rows {
		t.Errorf("boxes side by side are %v and %v rows high", all[0].Rows, all[1].Rows)
	}
	if dir := os.Getenv("BOX_STILLS"); dir != "" {
		for _, p := range all {
			f, err := os.Create(dir + "/page" + p.ID + ".png")
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, pen.Draw(p.Look)); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 85, Height: 5})
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	if p := m.Pictures()[0]; p.Top != -1 || p.To != 4 {
		t.Errorf("a scrolled box is at %v up to %v, want -1 up to 4", p.Top, p.To)
	}
}

func TestSpansOnAPageOfText(t *testing.T) {
	_, err := Read(strings.NewReader(`{"box":true,"lines":[["name",{"text":"1 of 2","right":true}],[{"text":"1"},{"text":"one two three four","tab":3}]]}`))
	if err == nil {
		t.Fatal("Read took a string among spans")
	}
	parts, err := Read(strings.NewReader(`{"box":true,"lines":[[{"text":"name"},{"text":"1 of 2","right":true}],[{"text":"1"},{"text":"one two three four","tab":3}],[{"text":"─"}]]}`))
	if err != nil {
		t.Fatal(err)
	}
	m := New(Config{Parts: parts})
	m.Update(tea.WindowSizeMsg{Width: 20, Height: 7})
	want := strings.Join([]string{
		"╭──────────────────╮",
		"│ name      1 of 2 │",
		"│ 1  one two three │",
		"│    four          │",
		"│ ──────────────── │",
		"╰──────────────────╯",
	}, "\n")
	if got := ansi.Strip(m.View().Content); !strings.HasPrefix(got, want) {
		t.Errorf("page:\n%s\nwant:\n%s", got, want)
	}
}

func TestReadRefusesABadPart(t *testing.T) {
	for _, bad := range []string{
		`{`, `{"edge":"red"}`, `{"share":0}`, `{"share":2}`,
		`{"lines":[[{"text":"a","size":"huge"}]]}`, `{"lines":[[{"text":"a","badge":"star"}]]}`, `{"lines":[[{"text":"a","tab":-1}]]}`,
	} {
		if _, err := Read(strings.NewReader(bad)); err == nil {
			t.Errorf("Read(%s) took it", bad)
		}
	}
}
