# box architecture

## Overview

box is a tool: one Go program installed to `~/code/bin/box`. At
runtime it is a short-lived terminal UI built on bubbletea. It reads card
messages from stdin, reads keys from /dev/tty and draws on /dev/tty.
box itself leaves nothing running; run actions it started keep going.
There is no store: the cards live in memory for one run.

## Structure

```
cmd/box/          entrypoint
cardlist/         the public Go package: the list of list mode, for another program's screen
internal/cli/       cobra commands; block.go runs a view on a Rex block's terminal
internal/host/      runs the program on /dev/tty or a terminal it is given, puts pictures over its text, and shares a view between terminals
internal/rexplugin/ the protocol between a Rex server and its block plugin
internal/protocol/  Decode: one JSON line to a typed Message, with every rule; DecodeLine: one line of text
internal/input/     stdin lines to program messages
internal/source/    a board panel's input: a command's output (rerun on triggers) or a followed file; a Rex block's producer
internal/boardconfig/ the board file: YAML to a checked Config
internal/board/     board-mode model: two panels (list, feed or text) in one split
internal/liststore/ list-mode state: cards, filter, cursor, marks
internal/listview/  list-mode model and view, plus run and emit actions
internal/feedstore/ feed-mode state: entries, replace by id, the --max limit
internal/feedview/  feed-mode model and view
internal/flowview/  the picture of a flow: layout, images and moves, and the same as text
internal/picture/   a box of text, or an image a program has, as a picture, and which of them are on the screen
internal/pixel/     shapes and text into images, and images onto a terminal
internal/textview/  one view of a board's text panel: scrolling text, plain, colored as a diff or given as spans
internal/frame/     the header and footer rows both modes share
internal/match/     the smart-case subsequence filter and scope prefixes
internal/order/     the --newest end: where new cards go in both modes
internal/render/    spans to styled text, cut to a width in cells
rexlua/             box.lua, the file a Rex user loads from init.lua
```

The stores and the views do no I/O. The side effects sit at these edges:
`internal/cli` and `internal/host` own the terminal, `listview/action.go` starts `run`
argvs and writes `emit` lines, and `internal/source` starts the command of
a board panel or a Rex block, or follows a panel's file. In board mode an `emit` action
starts an event of the board file instead: `board` looks it up, and the
launcher in `internal/cli` starts it, a popup through `tea.ExecProcess`.
An event set to `emit: true` starts nothing: in a Rex block the launcher
sends it as a list block sends its actions, and a pane refuses the file.

Board mode puts the list and feed models inside one parent model,
unchanged. The parent tells each its part of the screen with a
`tea.WindowSizeMsg`, draws a frame around what it draws, and sends keys
only to the panel with the focus. Each panel's input reaches it as a
`input.PanelMsg`, so two inputs stay apart.

The public package `cardlist` offers the same to a Go program outside this
repo. Its `Model` holds a `listview.Model` and passes on `Init`, `Update`,
`View`, `CursorID` and `EscClears`, and `cardlist.Read` is `input.Read`. So the
program's own model does what `board` does: it sends the list the size of its
part, passes messages on, and puts the view below its own rows. `cardlist.Below`
takes those rows off the size and the mouse. What is public, and how long it
holds, is in docs/adr/0003.

A text panel is a model of its own in `board`, with one `textview` model per
view. It follows the card under the cursor of the list. For a new card, or a
view with no finished text for the card, it empties the view, asks the
launcher for a run and gets a number back. `source.Preview` waits for the
cursor to rest, stops the run before, and sends the output with that number,
so the panel can drop one that comes too late.

`textview` turns each line of the output into spans once, when the text
arrives or is laid out: one plain span, one in the color of its part of a
diff, or with `syntax: spans` what `protocol.DecodeLine` made of it. Wrapping,
scrolling and drawing know spans only, the same for all three.

In a Rex block (`box plugin`) the same list or feed model runs on the
terminal Rex gives the block. `cardBlock` in `internal/cli` stands in for
what a tty and stdin do in a pane: it passes on sizes, writes a carriage
return before each newline, and hands the messages of the `apply` method to
`protocol.Decode` and then to the model. A block with the option `command`
has a `source.Producer`, whose output goes through `input.Read` as stdin
does, but its clean end stays out of the footer. It starts and ends with the block. The model belongs to the block, not
to the terminal, and a lock keeps `apply`, the producer and the program
apart. The block's options are the flags of `listFlags` or `feedFlags`, set
from JSON instead of a command line, and a list's `Emitter` sends block
events instead of writing `--out`. With the option `cursor_events`, a
`cursorList` wraps the list model: after each message that can move the
cursor it tells a `cursorReporter` the card there, which sends the block event
`cursor` once the cursor has rested for `source.CursorRest`, the wait
`source.Preview` has before a run.

A flow, in a block or from `box flow`, runs no model. `flowBlock` in `internal/cli` keeps the last `flow`
message, and each terminal has a `flowview.View`, which turns the difference
between two messages into images and moves through `internal/pixel`. The block
asks the terminal first whether it shows images, and draws `flowview.Text` where it
does not.

A list with `--pictures`, and `box page`, stay Bubble Tea programs that draw
text. The text keeps the layout, the filter and what a terminal copies, and the
images go on top of it. `PictureWriter` in `internal/host` is what the program writes to: after each write
it asks the view for its `picture.Picture` list and lets a `picture.Board` place
them, since the program scrolls them away and knows nothing of them. The view
asks for more room per card only once the terminal said it shows images.

A Go program gets the same through `cardlist.Run`, which is `host.Run`, the
runner of `box list`. The runner finds the pictures by the methods of the model it
runs, and here that is the program's own model. So that model is a
`cardlist.Pictured`: it hands the pen on to its list, and returns what the list's
`Pictures(top)` gives. Those are moved down by the `top` rows above the list, and
cut at its first and last row. The parent cannot look inside a `Pen` or a
`Picture`, but `Pen.Cell` tells it the size of a cell. The list makes a pen in its own text size of the one it gets, and each
picture names the pen that draws it.

`cardlist.Image` makes a `picture.Picture` of an image the program has. It has no
pen: `picture.Board` scales the image down to its box of cells instead of drawing a
`Look`, and does the rest as for a card. The board tells an image from the one
before by identity and not by its pixels, which it would have to read for every
frame. A terminal puts an image for a cell it does not have in its last row or
column. So `Run` cuts all pictures at the last row of the screen, and drops one
whose first column is off it.

The runner is the only one to put images on a terminal, since `picture.Board`
clears every image there to draw anew. When the program lends the terminal to
another one, the runner takes the images off, and asks the terminal again once
the program gets messages again.

A board block runs the model `box board` runs, and `launcher.startBoard`
starts the panels' commands for both. `boardHost` says where the board runs.
In a block it adds the option `env` and has `source` stop commands by the
rules of a block. The one thing a block needs its own code for is a popup:
the program cannot hand over a tty it does not have, so `source.RunPopup`
gives the command a pseudo terminal and passes its keys, output and size
between that and the block's terminal.

`box.lua` is the Rex side of box. `box rex install` writes it to the user's
Rex config folder. It declares the plugin and turns a `box.action` into a
palette action, which asks the Rex server for a layer or a split with a box
block in it.

## Data flow

1. `box list` or `box feed` checks that stdin is not a terminal, opens
   /dev/tty, and starts a bubbletea program on it.
2. A goroutine reads stdin line by line. Each line goes through
   `protocol.Decode`, which checks the rules and replaces control
   characters, and reaches the model as a message.
3. The model applies the message to its store and redraws. A bad line
   becomes a footer error instead of a card, and reading goes on.
4. Keys from /dev/tty edit the filter, move the cursor or scroll. In list
   mode, Enter takes the target cards from the store and runs their enter
   actions. A letter key runs its action on the marked cards when one of
   them has it, and types into the filter otherwise.
5. At the end of stdin the footer says `input ended` and the UI stays up.
   Ctrl+C cancels: the model returns Bubble Tea's interrupt, and the
   command exits with status 130. In list mode with `--esc-quits`, Esc
   quits with status 0 once there are no marks and no filter left to
   clear. A board file's `esc-quits` does the same for the focused panel.

## Storage

None. Cards, marks and the filter live in memory for one run. `--out` appends to
a file the user names, and `box rex install` writes `box.lua`.

## Interfaces

CLI: `list [--out FILE] [--card-style STYLE] [--newest END]
[--esc-quits] [--wrap-last]`, `feed [--max N] [--card-style STYLE]
[--newest END] [--wrap-last] [--clock FORM]`,
`rex install`, `rex lua`, `plugin`, `docs`, `doctor`, and `version` (bare token, or the shared four-key build
metadata object with `-o json`) via the shared
`github.com/mad01/moon-kit/buildinfo` package.

Go: the package `github.com/mad01/box/cardlist`, a model and a `Run` that opens
`/dev/tty` as `box list` does. Everything else is under
`internal/`, but for the root package, which holds the operating doc.

Input: the JSON Lines protocol on stdin, with six message types
(`header`, `card`, `remove`, `snapshot`, `clear`, `flow`). The full reference is
in [operating.md](operating.md).

Output: list mode's emit actions append `{"action":"NAME","id":"ID"}` lines
to the `--out` file. A Rex block sends the same object as the payload of its
event `action`. box writes nothing else; stdout is unused.
