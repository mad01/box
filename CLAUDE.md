# box, a terminal UI for JSON Lines cards (CLI)

Go CLI that reads card messages as JSON Lines on stdin and draws them in
the pane it runs in. `box list` is a picker (filter, mark, act on Enter);
`box feed` is a log that follows its newest entry. Keys come from
/dev/tty, so stdin stays the data stream.

## Build, run, test by hand

```bash
make check    # build, test and lint: the gate
make build    # ./box (build metadata via ldflags, set in the Makefile)
make install  # build + cp to ~/code/bin/box + codesign
make test     # go test ./...
make lint     # golangci-lint run ./...
make fmt      # golines -m 100 with gofumpt

# one card on screen; Ctrl+C quits
printf '%s\n' '{"type":"card","id":"a","lines":["hello"]}' | ./box list
./box doctor          # tty, TERM and color checks
./box docs            # the operating doc, rendered from operating.md
```

A change is done when `make check` passes after the last edit. Report its
last lines and its exit code.

## Module layout

```
box/
  cmd/box/         entrypoint; exits 2 on cli.ErrUsage, 130 on
                     cli.ErrCanceled (Ctrl+C), 1 on other errors
  embed.go facts.go  operating doc embed + agentdoc.Facts
  operating.md       protocol reference, modes, failure modes (`box docs`)
  cardlist/          the public Go package: the list model of list mode for
                     another program's screen, and Run, which draws its pictures
                     through internal/host
  internal/
    cli/             cobra commands: list, feed, flow, board, page,
                     plugin, version, docs, doctor; block.go runs a view on
                     a Rex block's terminal; blockoptions.go makes options of flags and
                     has those of a producer and a board; cursor.go sends
                     a list block's cursor events; blockboard.go makes a
                     block of a board; popup.go opens its popups; flow.go
                     is a flow block, which runs no Bubble Tea, and
                     flowcmd.go shows one on /dev/tty
    host/            runs a program on a terminal, with no command around it:
                     tui.go opens /dev/tty (Run), pictures.go puts images over the
                     text of a list or a page, and view.go shares a view
                     between the terminals of a block
    rexplugin/       the Rex block plugin protocol `box plugin` speaks:
                     control pipes and terminal sockets, no Bubble Tea.
                     Rex does not document it, so testdata/ holds recorded
                     sessions and TestReplay plays them back
    protocol/        Decode: one JSON line to a typed Message, all rules
                     and control-character sanitizing live here; DecodeLine
                     does it for one line of a text panel's spans
    input/           reads stdin lines, sends them to the program
    source/          a board panel's input: runs a command (once, again
                     on triggers, or restarted) or follows a file, and
                     sends its lines through input.Read; producer.go runs
                     the command of a Rex block, and popup.go one that has a
                     block's terminal to itself, on a pseudo terminal
    boardconfig/     the board file: YAML to a checked Config (no I/O
                     past reading the file)
    board/           board-mode model: two panels (list, feed, text) in one
                     split, framed, keys to the focused one; text.go has
                     the text panel, its views and their keys; maps emit
                     actions to the board file's events (no I/O: a
                     Launcher from cli starts them)
    liststore/       list-mode state: cards, filter, cursor, marks (no I/O)
    listview/        list-mode bubbletea model, view and actions (run, emit)
    feedstore/       feed-mode state: entries, replace by id, --max (no I/O)
    feedview/        feed-mode bubbletea model and view
    flowview/        a flow block's picture: layout, images and moves, and
                     the same as text (no I/O; it writes to a buffer)
    pageview/        the page of `box page`: reads its file, model, view
    picture/         a box of text as an image, for a list or a page, and
                     which of them are on the screen; image.go scales an
                     image that a program with cardlist has
    pixel/           shapes and text into images, and images onto a terminal
                     with the kitty graphics protocol; knows no cards
    textview/        one view of a board's text panel: scrolling text,
                     plain, colored as a diff or given as spans (no I/O)
    frame/           header and footer rows both modes share
    match/           smart-case subsequence filter and scope prefixes
    order/           the --newest end (bottom or top) both modes take
    render/          spans to styled, width-cut terminal text
  go.mod, Makefile   module github.com/mad01/box (own go.mod; shared moon-kit packages as a dependency)
  rexlua/            box.lua, the file a Rex user loads; `box rex install` writes it
```

## How it works

`input.Read` turns each stdin line into a message for the program, and
`protocol.Decode` turns the line into a typed `Message`. A store applies
it; the view draws the store. Stores and views do no I/O, so their tests
drive them with messages and key presses. The only side effects sit in
`internal/cli` and `internal/host` (the terminal) and `listview/action.go`
(starting a `run` argv, writing an `emit` line).

## Changing the protocol

1. Change `internal/protocol` (types in `protocol.go`, rules in
   `decode.go`) and its tests.
2. Update the protocol section of `operating.md`. `box docs` prints it,
   and `TestDocsCoversProtocol` fails when a message type has no example.
3. Update the short table in `README.md`.

## Public text

Treat this repo as public, also while it is private. No code, comment, commit,
branch name or pull request names a private repo, an employer, or a person's
machine or home folder. A recorded Rex session holds the recorder's paths:
replace them with text of the same length, since each chunk states its size.

## The Rex hook-in

`rexlua/box.lua` runs inside a config somebody else wrote. So it never raises
while the config loads, binds no key, assumes no other file, and
`box rex install` never edits `init.lua`. Try a change on a scratch server
(`rex server run --listen unix:///tmp/x.sock --config ...`), never on the live
one.

## Gotchas

- **Tests never need a real terminal.** `doctor.go` probes through the
  `terminal` struct (open, environ, profile), and tests fill it by hand.
  The mode tests drive the models directly. Keep it that way: CI runs with
  no /dev/tty to open.
- **Card text is untrusted.** Decode replaces control characters in every
  string a mode draws (docs/adr/0001). A new text field goes through
  `protocol.Sanitize`.
  An id and a `run` argv are never drawn and pass verbatim: an id is a key,
  and emit writes it back as sent.
- **A text panel takes a color by name only.** `syntax: diff` goes by how the
  cleaned line starts, and `syntax: spans` by the color names of the card
  protocol, through `protocol.DecodeLine`. Never read or pass on an escape
  sequence the command wrote, and give a new syntax no color names of its own
  (docs/adr/0001).
- **A span link is http or https only.** It goes to the terminal inside
  an escape sequence, so Decode cleans it and rejects any other scheme
  (docs/adr/0002). Draw a link only through `render.Cells.Line`.
- **`cardlist` is public, and it is one list.** Another module imports it, so a
  changed or dropped name there is a `feat!:`. Put nothing in it that `box list`
  needs too, export no card type, and do not make `Model` an alias of
  `listview.Model`: its other methods would be public too (docs/adr/0003).
- **Only the runner puts images on a terminal.** `picture.Board` clears every
  image there to draw anew, so a second writer would lose its own. A view returns
  `picture.Picture`s and the `PictureWriter` in `internal/host` places them. So do
  the lists of a program that hosts `cardlist`, and an image of its own is a
  `cardlist.Image` (docs/adr/0003). Keep `rexplugin` and `board` out of the imports
  of `internal/host`, or every such program gets them.
- **Filter marks are spans, set before wrap and cut.** `listview` asks
  `match.Query.Positions` for the hits in the card's drawn text and
  `render.Mark` splits the spans, so `WrapLast` and `Cut` carry the marks
  like any style. Do not paint marks into a rendered string.
- **Count cells with the model's `render.Cells`.** Bubble Tea's renderer
  counts by wcwidth until the terminal reports mode 2027, then by grapheme
  cluster, and each model follows the switch. A view that calls
  `ansi.StringWidth` or `ansi.Truncate` itself cuts rows the renderer sees
  as wider, so an emoji sequence joined by zero-width joiners pushes the
  row's tail off screen.
- **A letter key types unless a marked card offers it.** `listview`
  checks the marked cards the filter shows for an action on the text the
  key types (`frame.Typed`, so a capital letter still types) and acts only
  when one has it. Keep that gate, and keep letters off the cursor card
  when nothing is marked: otherwise typing a filter word fires actions.
  The footer hint and that check both read `liststore.Marked`, which costs
  the marks, not the cards, because the view calls it on every frame.
- **A scope prefix only counts for scopes present.** `match.Parse` takes
  the scopes the cards have, so `i:` selects `ignored` only while some
  card is in it, and stays filter text otherwise. `liststore` counts cards
  per scope. It parses the filter again and matches every card only when
  the first card of a scope comes or the last one goes. Keep the other
  cards on the one-card path so `TestManySingleCardsApplyFast` holds.
  `feedstore` parses on every read, since it rebuilds Visible anyway.
- **The board joins panel rows with `render.Cells`, never Lip Gloss.**
  Lip Gloss joins, borders and `Width` count by grapheme cluster whatever
  the terminal does, so a framed row could be wider for the renderer than
  for the board. `board` cuts and pads each panel row itself and draws its
  frames by hand.
- **A flow block draws past Bubble Tea.** Its renderer knows only cells and would
  drop an image's escape sequence, so `flowBlock` writes to the terminal itself
  and is a `rexplugin.Block` of its own, not a `cardBlock`. It writes nothing
  while nothing moves: the ticker runs only then. A View keeps what it sent and
  sends only what changed, so send a card's image again only when the card changed.
- **A block's terminal is not a tty.** `cardBlock.RunTerminal` does what
  Bubble Tea expects of one: a carriage return before each newline (without
  it the rows run down like stairs), a color profile from the terminal's
  own environment, and the newest size for every size message. Block tests
  run in a `synctest` bubble, so they wait on no real clock.
- **A list or feed flag is also a block option.** `listFlags` and
  `feedFlags` hold the flags that shape the view, and a block takes the same
  ones as options (`--card-style` is `card_style`). A flag added there
  belongs in the "rex block" section of `operating.md` too. Rex passes
  options on unchecked, whatever the schema says, so `blockOptions.set` is
  the only check, and a flag has to refuse a bad value itself, as
  `entryLimit` does for `--max`.
- **`cursor_events` is the one block option with no flag behind it.**
  `listBlockView` adds it to the flag set of the block alone, since a list in a
  pane has no event to send. A new message type that can move the cursor goes
  in the switch of `cursorList.Update` too.
- **A block's producer has to be gone within the shutdown grace.** Rex gives
  a plugin as little as 1 second to stop, and one that takes longer counts
  as crashed and can leave a producer running. `blockGrace` keeps SIGTERM,
  SIGKILL and the wait for stderr inside that. The commands of a board block
  follow the same rule (`InBlock` in `source`), and all of them stop at the
  same time, an open popup too: one after the other would take too long. A
  producer and a board's commands start in `newCardBlock`, which serves
  `block.create` and `block.restore` alike, and end in
  `cardBlock.Close`. Every way the plugin ends waits for that, also for a
  block whose close is still going: a shutdown, a closed control channel,
  and SIGTERM, SIGINT or SIGHUP, which `runPlugin` takes.
- **All blocks share one process.** A panic in one would end them all, and
  Bubble Tea recovers only those in its own program. So the server's requests
  and the terminals run under `guard` in `rexplugin`, and a producer's lines
  and what a board's commands send under `CatchPanic` in `source`. A new
  goroutine that runs a block's code needs one too.
- **Signal a process group only while a process of it can be left.** The
  kernel keeps a group's id as long as one is, and gives it to a stranger
  later. That is why a producer that ends has the rest of its group stopped
  at once, not when the block closes.
- **A popup in a block reads the keys through a pipe.** Bubble Tea can stop
  a read of a file only. With the reader Rex's input comes in, it would take
  the first key typed into the popup. So a board block's terminal has a pipe
  (`popupTerminal`), and a list or a feed has none, since their tests run in
  a `synctest` bubble, where a read of a pipe never counts as waiting. Tests
  of a board block use the real clock.
- **Tell a late text by its run number.** `source.Preview` sends no result of
  a run a newer one replaced, but one can sit in the program's queue when the
  cursor moves. So each run has a number, `input.TextMsg.Run` has it too, and
  `textPanel` drops every text but that of the run it waits for. Code that
  makes a `TextMsg` keeps the number, as `receivePanel` does.
- **The list keeps every letter.** With the focus on the list, only Ctrl and
  the letter of a view shows that view; the letter alone goes to the filter
  or a marked card's action. Do not take it there. A letter whose Ctrl chord
  is in use or does not arrive is in `noViewKey`: a new `ctrl+` key in a
  panel or the board goes in there too.
- **The list does not see the chord of a view.** So `showView`
  has to call the list's `Touch`: with `newest: top` the cursor goes to
  each new card until the first key, away from the one the user reads.
- **Board code does not know where it runs.** What differs between a pane
  and a block is in `boardHost` and `launcher`, and `board` only asks its
  `Launcher`. Keep it that way: `box board` and the block share the rest.
- **Only the board ends a board.** It drops the commands its panels
  return and takes Ctrl+C itself, and with `esc-quits` the Esc a panel's
  `EscClears` has no use for. `tea.View.WindowTitle` is left unset:
  with it set, Bubble Tea 2.1.2 drew nothing in a pseudo terminal.
- **A card id is never pasted into a shell line.** A board event written
  as a string gets the id as `$1` and in `BOX_ID`; only an argv list
  has `{id}` replaced. Card text is untrusted, so a rewrite of the shell
  line would let a card run commands.
- **A card id never starts an option.** `eventArgv` refuses an id that
  starts with `-` when an argument of the list starts with `{id}`, and
  the refusal shows in the panel. Do not add `--` instead: programs treat
  it differently.
- **Run actions have no shell.** The argv starts in its own session with
  its output discarded, and box does not wait for it.
- **Version probe convention.** `box version -o json` returns the shared
  four-key build metadata object (`version`, `commit`, `tag`,
  `build_time`) from `github.com/mad01/moon-kit/buildinfo`; plain
  `box version` stays a bare token that a script can read. box has no
  serve process, so there is no `/version` endpoint.
- **Runtime debugging lives in `operating.md`.** Keep failure modes there,
  not here.

## See also

- Recipe: `recipes/box/recipe.toml` (build and install only)
- Human docs: `README.md`, `architecture.md`, `config.md`, `why.md`
