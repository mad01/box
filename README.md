# box

> [!WARNING]
> **box is experimental.** It is tied to how block plugins work in the Rex
> preview, and that can change at any time. Breaking changes in box are likely,
> so pin a version if you depend on it.

![box: JSON Lines in, cards out, in any terminal pane. A hand-drawn style penguin in a space helmet stands on a box and holds up three cards.](docs/banner.png)

A terminal UI that shows JSON Lines from stdin as cards. Pipe any producer
into it and it draws the cards in whatever pane it runs in.

![Six scenes drawn by box: a wall of services, an incident board, a dashboard page, flights moving between lanes, a song queue with a chat, and pull requests with badges.](docs/demo.gif)

The [examples](examples/README.md) have the script behind each scene.

- `box list` is a picker. Type to filter, Space to mark, Enter to act on
  the marked cards. A card can also offer letter keys, such as `x` to
  ignore a pull request, that act on the marked cards.
- `box feed` is a live log. The newest entry is at the bottom, or at the
  top with `--newest top`, and a re-sent event replaces its old entry
  instead of adding a second one.
- `box board FILE` shows two panels side by side or stacked, each a
  list, a feed, or a text view that shows a command's output for the card
  under the other panel's cursor, can color it as a diff, and can flip
  between several commands with a key each. A YAML file
  names them and their inputs (a command to run, a stream, or a file to
  follow), and box starts the inputs itself. A command can run again when
  a file changes, when a trigger command prints a line, or on a timer. A
  key on a card can open a full screen popup or start a command in the
  background. Tab moves between the panels. `box docs` has the file
  format.
- `box flow` draws small cards that slide from stage to stage, as images
  where the terminal shows them.
- `box page` shows one page of text boxes to read, and prints the key that
  leaves it.

The producer can be a shell loop, jq, a script or an agent. It writes one
small JSON message per line, and box reads the keys from the terminal,
so stdin stays free for the data.

## Install

Build it with Go, into a folder on your PATH:

```bash
make install PREFIX=~/.local/bin   # the default folder is ~/code/bin
```

It runs on macOS and Linux. The `box` ralph recipe in `recipes/box` does the
same for a machine set up with ralph.

## Use it in Rex

In the Rex terminal multiplexer, box is a block plugin: a list, feed, board or
flow is a block of its own, next to your terminals. It needs a Rex version with
block plugins. That is a preview feature Rex has not documented yet, seen on
1.1.0-preview.2, so an update of Rex can break it.

1. Write `box.lua` to your Rex config folder. It leaves `init.lua` alone:

   ```bash
   box rex install
   ```

2. Add this to `init.lua`:

   ```lua
   local box = require("box")
   box.setup()

   box.action{
     name = "branches", title = "git: Pick a branch",
     command = "~/bin/branch-cards",   -- any program that prints cards
   }
   ```

3. Run `rex config reload`, then find "git: Pick a branch" in the command
   palette.

Your keys and actions stay as they are. On a Rex without block plugins, or with
no box program, `setup` logs why and the rest of your config loads.

| `box.action` field | What it does |
|---|---|
| `name`, `title` | Required. The action's name for `rex.bind`, and its text in the palette |
| `command` | Prints the cards. A string runs in your shell, a list starts as it is |
| `flavor` | `list` (default), `feed`, `flow` or `board` |
| `where` | `popup` (default) or `split`, beside the pane you are in |
| `options` | Options of the block, such as `{ card_style = "line" }` |

`box.open(ctx, spec)` does the same from an action of your own. For a config
kept in git or Nix, `box rex lua` prints the file. The comments in it cover the
other fields.

## Usage

A picker. Mark both targets and press Enter, and each one appends a line
to the `--out` file:

```bash
{
  printf '%s\n' '{"type":"header","text":"Deploy targets"}'
  printf '%s\n' '{"type":"card","id":"staging","lines":["staging",[{"text":"healthy","color":"green"}]],"actions":{"enter":{"emit":"deploy"}}}'
  printf '%s\n' '{"type":"card","id":"prod","lines":["prod",[{"text":"2 alerts","color":"red","bold":true}]],"actions":{"enter":{"emit":"deploy"}}}'
} | box list --out /tmp/picked.jsonl

cat /tmp/picked.jsonl   # {"action":"deploy","id":"staging"} and the same for prod
```

A live log. Each log line becomes an entry, and error lines are red:

```bash
tail -f app.log \
  | jq -R -c --unbuffered '{type: "card", lines: [.], tone: (if test("ERROR") then "red" else "default" end)}' \
  | box feed
```

Keys in both modes: type to filter, Backspace to delete a character, Esc
to clear, Ctrl+C to cancel, which exits with status 130. List mode
underlines the letters the filter matched, and with `--rank` shows the
best match first. In list mode Space marks, so the filter is one
word. In feed mode the filter takes spaces, and every word must match.
The UI stays open after the input ends, so you can keep filtering.

A card with a `scope`, such as `ignored`, stays hidden until the filter's
first word is the start of that name and a colon. So `i:`, `ign:` or
`ignored:` show the ignored cards, and `i:lgn` filters within them.
The footer names the scope while it shows. This only works for scopes
that some card has, so `docs:` stays plain text while no scope starts
with `docs`.

| Mode | Keys | Flags |
|------|------|-------|
| `list` | arrows move, Space marks, Enter runs the enter action of the marked cards (or the cursor card), a letter with an action on a marked card runs it on the marked cards instead of typing, Esc clears the marks and then the filter | `--out FILE`, `--card-style` (default `space`), `--newest` (default `bottom`), `--esc-quits` (default off), `--wrap-last` (default off), `--pictures` (default off) |
| `feed` | arrows, Page Up, Page Down and Home scroll and stop following, End follows again, and so does scrolling back to the newest entry; with `--newest top`, End scrolls and Home follows | `--max N` (default 1000), `--card-style` (default `none`), `--newest` (default `bottom`), `--wrap-last` (default off), `--clock` (default `time`), `--no-margin` (default off) |

`--card-style` takes `none`, `space`, `line` or `box`. `--newest` takes
`bottom` or `top`. In list mode it says where a card with a new id goes; a
snapshot keeps its own order. In feed mode it says where the newest entry
shows.

`--esc-quits` is for a popup that runs `box list` and should close on
Esc the way fzf does. Esc still clears the marks first, then the filter,
and quits only when nothing is left to clear. Without the flag, Esc never
quits, so a list in a pane that stays open survives a stray Esc.

`--wrap-last` gives a card's last line a second row when it is too wide
for the card. The line breaks at a space, or inside a word that has none,
and a second row that is still too wide ends in `…`. Other lines are cut
as before, and a card that fits looks the same.

`--pictures` draws each card of a list as an image, a box with an edge in the
card's color or a row in the panel of its group, where the terminal shows
images. A click puts the cursor on a card of a list, and does the `click` action of a card of a flow. `--text-size PERCENT` makes the text in images larger or smaller than the
terminal's, for `list`, `page` and `flow`.

Images have light colors on a light terminal and dark ones on a dark terminal,
and change with it. A terminal that does not say which it is gets the dark ones.

`--clock date-time` draws each feed entry's time with its month and day,
as `Dec  9 16:06`, instead of `16:06` alone. The text moves right to make
room.

## The protocol in short

Six message types, one JSON object per line:

| Type | What it does |
|------|--------------|
| `header` | Sets the line above the cards: `{"type":"header","text":"..."}` |
| `card` | Adds a card, or replaces the card with the same `id` |
| `remove` | Drops the card with `id` |
| `snapshot` | Replaces every card at once with the `box` array; `empty` is the text a list shows when it has none |
| `clear` | Drops every card and keeps the header |
| `flow` | Sets every stage and card of `box flow`, which takes no other type |

A card has 1 to 3 `lines`. A line is a string, or a list of spans
(`{"text","color","bold","link"}`) in the 16 terminal colors by name. A
`link` is an http or https URL the span opens in a terminal that knows
hyperlinks. A card can
also carry `tone`, `match`, `at`, `scope` and `actions`: one for Enter
and one for each lowercase letter `a` to `z` it offers. An action runs an argv
(`run`) or writes a name to the `--out` file (`emit`), and may carry a
short `label` that the footer shows while cards are marked. Any other key
name in `actions` makes the card invalid. box replaces control
characters in all text it draws, so untrusted text such as commit
messages cannot send escape sequences to your terminal. A board event
never passes a card `id` that starts with `-` where the program would
read it as an option.

`box docs` prints the full reference: every field and rule, both modes
and the failure modes. The same text is in [operating.md](operating.md).

## Use the list in a Go program

The Go package `github.com/mad01/box/cardlist` is the list of `box list` as a
Bubble Tea v2 model, for a Go program that wants the card list inside its own
screen:

```go
list := cardlist.New(cardlist.Config{
	Style:   cardlist.CardSpace,
	Starter: cardlist.ProcessStarter{}, // starts run actions as box list does
	Emitter: s,                         // gets the emit actions
})
go cardlist.Read(r, program.Send) // the same JSON Lines
```

Your model passes messages on to the list and draws the list's view below its own
rows. `cardlist.Below` makes the screen size and the mouse fit the list's part of
the screen:

```go
func (s *screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := s.list.Update(cardlist.Below(msg, myRows))
	return s, cmd
}
```

`Pictures: true` draws the cards as images, as `box list --pictures` does. Then
your model passes two more things on, and `cardlist.Run` runs the program instead
of `tea.NewProgram`, since one writer has to place every image:

```go
func (s *screen) SetPen(pen cardlist.Pen)      { s.list.SetPen(pen) }
func (s *screen) Pictures() []cardlist.Picture { return s.list.Pictures(myRows) }
```

The images move down with the list and never cover your rows. A terminal that
shows no images gets text.

`cardlist.Image` puts an image of your own on the screen, such as a logo in the
rows above the list. Return it with the pictures of the list for as long as it
should show:

```go
func (s *screen) Pictures() []cardlist.Picture {
	// s.logo is an image.Image: what png.Decode returned, once.
	logo := cardlist.Image("logo", s.logo, cardlist.Place{Row: 0, Column: 0, Rows: 2, Columns: 4})
	return append(s.list.Pictures(myRows), logo)
}
```

- It is made smaller to fit in those cells and keeps its shape. It is never made
  larger, so hand over a larger image for that.
- To work out the cells from the size of your image, ask the pen that `SetPen` gets:
  `pen.Cell()` is the width and height of a cell in pixels. In a test of your model,
  `cardlist.PenForTest(8, 16)` makes a pen with cells of that size.
- What is transparent in it stays so, on a light terminal and on a dark one. It
  lies over your text, so leave its cells blank.
- To change it, return another `image.Image` with the same id. Never draw on one
  you returned. An image of a type of your own is best a pointer: one that `==`
  cannot compare is sent for every frame.
- At most a million pixels of it are sent. A larger image is made smaller first.
- Where the terminal shows no images, nothing is drawn. `SetPen` tells you: until it
  gets a pen that is not `cardlist.Pen{}`, show text there instead.

The id of a card, from `CursorID` or in your `Emitter`, and the argv in a `Starter`
of your own are what the feed sent, escape sequences included. Give them to commands
as they are, and put them through `cardlist.Sanitize` before you draw them.

The [example](cardlist/example_test.go) is a whole program.

It is one list, not a framework. Any 0.x release may change it, so pin a
version. The messages are the stable part
([why](docs/adr/0003-cardlist-is-a-public-go-package.md)).

## Debugging by hand

- `box doctor` checks that `/dev/tty` opens, TERM is set and not `dumb`,
  and the terminal shows at least 16 colors. It exits nonzero when a check
  fails.
- A bad line does not stop the stream. The footer counts it and shows the
  latest one in red as `line N: <error>`.
- Check what a producer sends, line by line: `producer | head -5 | jq -c .`
- Try one card on its own:
  `printf '%s\n' '{"type":"card","id":"a","lines":["hello"]}' | box list`
- `box version -o json` shows which build you run.

## Develop

```bash
make build    # ./box
make test     # go test ./...
make lint     # golangci-lint
make fmt      # golines + gofumpt
```

The protocol lives in `internal/protocol`: change a message or a field
there first, then update the reference in `operating.md`. See
[CLAUDE.md](CLAUDE.md) for the package layout.

## Docs

- [examples](examples/README.md): what each mode looks like, with scripts to run
- [architecture](architecture.md): internal structure and data flow
- [operating](operating.md): the protocol reference, both modes, failure
  modes and first moves (printed by `box docs`)
- [cardlist](cardlist/example_test.go): a Go program with the list inside its
  own screen
- [why](why.md): why this component exists
- [config](config.md): flags and environment
