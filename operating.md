# operating box

box shows JSON Lines from stdin as cards in a terminal UI, drawn in
whatever pane it runs in. A producer (a shell loop, jq, a script, an agent)
writes one message per line; box draws them and reads keys from the
terminal. Two modes: `{{.Bin}} list` is a picker you filter, mark and act
on, and `{{.Bin}} feed` is a log that follows its newest entry.
`{{.Bin}} board FILE` shows two panels, each a list, a feed or a text
view, as a YAML file sets them, and starts their inputs itself.
`{{.Bin}} plugin` serves the list and the feed as blocks of the Rex
terminal multiplexer (see "rex block").

## how it runs

There is no serve process, no store and no config file. Each run reads
card messages from stdin and keys from /dev/tty, and draws on /dev/tty, so
stdin must be a pipe or a file: `producer | {{.Bin}} list`. Cards live in
memory and are gone when the run ends. Board mode is the exception: it
reads a board file, takes nothing from stdin, and starts each panel's
input itself (see board mode). A Rex block takes nothing from stdin either
(see "rex block").

The UI stays open after stdin ends, and the footer says `input ended`. A
Rex block leaves that out when its producer ends with status 0.
Ctrl+C cancels the run. Esc quits in list mode with `--esc-quits`, and in
board mode with `esc-quits: true` in the board file, once there is nothing
left for it to clear.

Exit status:

- 0 after Esc quits with `--esc-quits`, or `esc-quits` in a board file.
- 130 after Ctrl+C, or an interrupt signal, in every mode. It is the
  status a shell reports for a command Ctrl+C ended, so a script can tell
  a cancel from a popup closed with Esc. box prints nothing for it.
- 2 for a usage error: an unknown flag, a flag value that is not one of
  its choices (`--newest middle`), stdin is a terminal, `--max` below 1,
  a board file box cannot use.
- 1 for anything else, such as no terminal to open, an `--out` file
  that cannot be opened, or a board file that cannot be read.

## list mode

    {{.Bin}} list [--out FILE] [--card-style none|space|line|box] [--newest top|bottom] [--esc-quits] [--wrap-last] [--rank] [--pictures] [--text-size PERCENT]

Flags:

- `--out FILE`: where emit actions go. Each one appends a JSON line to
  FILE, which is created when missing. Without it, an emit action fails.
- `--card-style`: how cards are set apart. `none` puts nothing between
  them, `space` a blank row, `line` a dim rule under each card, and `box`
  a dim rounded border around each card. Default `space`.
- `--newest`: where a card with a new id goes. `bottom` puts it below the
  other cards, `top` above them. Default `bottom`. In both, a card whose id
  is shown keeps its place, and a snapshot keeps the producer's order. The
  cursor and the marks stay on their cards when a card comes in above
  them. With `top`, until the first key or paste the cursor stays on the
  first card, the newest, so cards that come in one at a time start you
  there. After that the cursor stays on the card you moved it to, and
  Enter never lands on a card you did not pick. The filter applies to a
  new card as to any other.
- `--esc-quits`: Esc quits, with exit status 0, when there are no marks
  and the filter is empty. Before that each Esc still clears one thing, marks
  first and then the filter, so marks and a filter take three presses.
  Use it for a popup that should close on Esc the way fzf does. Leave it
  off in a pane that stays open, so a stray Esc does not quit it. Default
  off.
- `--wrap-last`: a card's last line that is wider than the card takes a
  second row instead of being cut. It breaks at the last space that fits,
  or inside the word when there is none, and a second row that is still
  too wide is cut with `…`. Only the last line wraps; any other line wider
  than the card is cut as always. A card whose lines fit looks the same as
  without the flag. A row of box is as tall as its tallest card, so the
  cards beside a wrapped one stay lined up. A resize wraps the line again,
  or puts it back on one row, to fit the new width. Default off.
- `--pictures`: each card is drawn as an image, a rounded box with an edge in
  the card's `edge` color, where the terminal shows images (the kitty graphics
  protocol) and says how large a cell is. Keys, filter and marks work the same.
  Elsewhere the list looks as without the flag. Default off. Only whole cards
  show, and cards with a `row` are the rows of a panel (see "the row"). A click puts
  the cursor on a card and the wheel moves it, so selecting text takes the key
  the terminal has for that, often Shift.
- `--text-size PERCENT`: the size of the text in the images, from 50 to 150
  percent of the terminal's text. A terminal does not tell the size of its font,
  so 100 is worked out from the height of a cell. Default 100.

Images are light or dark as the terminal is, in every mode that draws them.
{{.Bin}} asks for the color scheme with `CSI ? 996 n` and follows the reports of
mode 2031, so a switch draws them again at once. A terminal that gives no answer
gets the dark ones. On a light terminal a color as `#rrggbb` in a message, such
as that of a stage or an edge, is drawn darker until it reads well.

Keys:

- Typing: filters the cards (see "the filter"). Space marks instead of
  typing, so the filter is one word. While cards are marked, a letter that
  a marked card has an action for runs that action instead of typing (see
  `a` to `z` below). A paste goes into the filter with its spaces dropped.
  Backspace deletes the last character of the filter.
- Up and Down: move the cursor one row of cards. Left and Right: one card.
  Page Up and Page Down: one screen.
- Space: marks or unmarks the cursor card. The cursor stays on it.
- Enter: runs the enter action of every marked card that the filter shows,
  in screen order. With no mark it acts on the cursor card. Then it clears
  every mark. The footer reports the result, such as
  `ran 2, emitted 1, 1 without an action, 1 failed: <error>`, in red when
  anything failed. Enter does not quit.
- `a` to `z`: when a marked card that the filter shows has an action for
  the letter, the letter runs it on every such card in screen order. Then
  it clears every mark, as Enter does. Marked cards without that letter's
  action are skipped. The footer names the key and its label, then the
  result, such as `x ignore: ran 2, 1 without x`. In every other case the
  letter types into the filter: with nothing marked it always types, so a
  letter never acts on the cursor card alone. Shift and Caps Lock type a
  capital letter, which never acts.
- Esc: clears the marks when there are any, marks on cards the filter
  hides included, otherwise the filter, which brings the default set back
  (see "scopes"). With `--esc-quits`, Esc quits when there are no marks
  and the filter is empty.
- Ctrl+C: quits.

A `run` action starts its argv directly, with no shell, in a session of
its own: it outlives the UI, never reads the terminal, and its output is
discarded. box does not wait for it. For pipes or redirects, make the
argv `["sh", "-c", "..."]`. An `emit` action appends
`{"action":"NAME","id":"CARD_ID"}` and a newline to the `--out` file in
one write. The id is the one the producer sent, byte for byte.

Every card needs an id in list mode: a card without one is refused, and so
is a snapshot that holds one. A card whose id is already shown replaces it
in place. Panes narrower than 120 cells show one column of cards; 120 cells
and wider show two, and 180 and wider show three. The cursor card has a
gray bar down its left side and a bold first line; a marked card has a
green bar just right of that one, so a focused, marked card shows both.
The bars look the same in every card style. The footer
shows the filter, the shown and total counts, and the marked count. The
total counts the set the filter shows from: the default set, or the cards
in the scopes it selects, whose names come before the counts, as in
`> i:  ignored  2/5  0 marked`.

While a card the filter shows is marked, the footer also names the keys
the marked cards offer, such as `enter open  x ignore`. Each key comes
with its label, or with `run` or `emit` when it has none. Enter comes
first, then the letters in order. When marked cards label a key
differently, the first of them on screen names it. A label is cut to 16
cells there, and the whole row to the pane width.

## feed mode

    {{.Bin}} feed [--max N] [--card-style none|space|line|box] [--newest top|bottom] [--wrap-last] [--clock time|date-time] [--no-margin]

Flags:

- `--max N`: keep the newest N entries and drop older ones. Default 1000;
  below 1 is a usage error.
- `--card-style`: as in list mode. Default `none`.
- `--newest`: where the newest entry shows. `bottom` puts it at the
  bottom, `top` at the top with older entries pushed down. `--max` drops
  the oldest entries either way. Default `bottom`.
- `--wrap-last`: as in list mode, for an entry's last line that is wider
  than the space after the time column. Default off.
- `--clock`: the form of the time column. `time` draws `16:06`;
  `date-time` draws the month and the day too, as `Dec  9 16:06`, and the
  text starts further right. Default `time`.
- `--no-margin`: starts every row at the edge of the pane, as the panels of a
  list do. Without it each row has two columns before it.

Each entry starts with a time column in local time, in the `--clock`
form: the card's `at`, or the time its line arrived when `at` is missing.
The newest entry is at the bottom, or at the top with `--newest top`.

The feed follows its newest entry: the screen stays at the newest end as
entries arrive. A scroll key that moves the screen off the newest end
stops following and pins the screen, so it does not move while entries
arrive. One that brings the screen back to the newest end follows again,
and at the newest end a scroll key towards it changes nothing. While the
screen shows no entry (an
empty feed, or a filter that hides all of them), a scroll key changes
nothing, so a feed that follows keeps following. The footer says
`following`, or `scrolled, End follows` (`Home follows` with
`--newest top`).

Keys:

- Up and Down: scroll one entry. Page Up and Page Down: one screen. Each
  one stops following, unless it leaves the screen at the newest end.
- With the newest at the bottom, Home goes to the oldest entry and stops
  following, and End follows the newest entry again.
- With `--newest top`, the two swap: End goes to the oldest entry and
  stops following, and Home follows the newest entry again.
- Typing, Space included: filters the entries. A paste goes into the
  filter too. Backspace deletes the last character.
- Esc: clears the filter, which brings the default set back.
- Ctrl+C: quits. Enter does nothing; feed mode has no actions or marks.

The footer counts as in list mode: the shown entries, then the entries in
the set the filter shows from, after the names of the scopes it selects.

A card whose id is already in the feed replaces that entry in place. The
entry keeps its place and its arrival time, so an event sent again does
not show twice. A card with no id always adds an entry.

## board mode

    {{.Bin}} board FILE

A board is two panels in one split, drawn by one box process. Each
panel is a list or a feed, exactly as the two modes above draw them, or a
text panel, with a title, a frame, and an input box starts. FILE is a
YAML file:

    title: reviews                  # optional; shown in the last row
    esc-quits: true                 # optional: Esc quits; default false
    layout:
      columns: [needs, events]      # side by side; or rows: [a, b], stacked
      first: 40%                    # share of the first panel, 10% to 90%
    panels:
      needs:
        title: NEEDS REVIEW         # default: the panel's name
        show: list                  # list, feed or text
        style:
          card: line                # none, space, line, box
          newest: top               # top or bottom
          wrap-last: true
          rank: true                # list only
          border: rounded           # none, line, rounded
        input:
          run: [./list.sh, --cards] # a list starts as it is, with no shell
          refresh:                  # optional: when to run it again
            - changed: [inbox.json, state/]
            - stream: [./gh-events.sh]
            - every: 5m
          settle: 200ms             # a burst of triggers gives one run
        on:                         # list only: what an emit action starts
          view:
            popup: [gh, pr, view, "{id}"]   # full screen, then the board
          ignore:
            run: "./ignore.sh \"$1\""       # in the background
          triage:
            emit: true              # an event of the Rex block, only there
      events:
        show: feed
        max: 200                    # feed only
        style: {clock: date-time}   # clock is feed only
        input:
          follow: events.jsonl      # read as tail -F reads it
          last: 50                  # lines of the file to start with
          through: "jq -c -f card.jq"   # a string runs through sh -c

The layout names exactly two panels, and both must be under `panels`.
`first` defaults to 50%. The `style` keys mean what the flags of the same
name mean in list and feed mode and have the same defaults: `card` is
`space` for a list and `none` for a feed, `newest` is `bottom`, `clock` is
`time`, `max` is 1000. `border` defaults to `line`, a frame with square
corners; `rounded` rounds them, and `none` draws the title alone. `syntax`
goes with a text panel (see below). A key
box does not know, a key set twice, or a key that does not fit the
panel's `show` is an error that names the line and the key, and box
exits with status 2:

    board.yaml: line 12: panels.events.input: set one of run, follow and stream

An input is one of three things:

- `run`: a command whose output is the panel's card messages, one JSON
  line each, as on stdin in the other modes. Without `refresh` it runs
  once. When it ends, the panel's footer says `input ended`; when it
  fails, the footer shows the command, its exit status and the last line
  it wrote to stderr.
- `stream`: a command that keeps running, each line it prints a card
  message. With `restart: 5s` (at least `1s`) box starts it again that
  long after it ends, and a failed run shows in the footer; without
  `restart` it is a `run` by another name.
- `follow`: a file whose lines are the card messages. box reads the
  last `last` lines (default 0) and then every line appended, without
  polling. A file that does not exist yet is picked up when it appears,
  and a file that is replaced or cut short is read again from its start.
  With `through`, the lines are piped through that command first, so a
  log that is not card messages can be turned into them.

`refresh` goes with `run` and lists what makes box run the command
again. box waits for these and does not poll:

- `changed`: a path or a list of paths. A file triggers when it is
  written, made, removed or replaced, also when it did not exist at the
  start. A folder triggers on anything directly in it, not in folders
  under it. The folder that holds each path must exist at the start.
- `stream`: a command that keeps running. Each line it prints is a
  trigger; the text is not read. When it ends, the footer says so and
  box starts it again after 5 seconds.
- `every`: a timer, at least `1s`, as a safety net.

A burst of triggers gives one run: box waits until no trigger came for
`settle` (default `200ms`, from `0s` to `10s`), and at most ten times
that. A trigger that comes while the command runs does not stop it; the
command runs once more when it ends. Two runs never overlap. A run that
fails shows in the footer, and the next trigger runs the command again.
Times are written with a unit: `200ms`, `5s`, `5m`.

Each run adds to the panel, as more lines on stdin would. For a list,
have the command send a `snapshot` message so each run replaces the
cards. For a feed, give the cards ids so a run replaces its entries and
does not add them again.

`on` goes with a list panel and says what each `emit` action its cards
carry does. A card says `"actions": {"enter": {"emit": "view"}}`, and the
board file gives `view` one of three kinds:

- `popup`: the command takes over the whole terminal, with the keys, and
  the board comes back when it ends. The inputs keep running meanwhile.
  A popup that fails shows in the panel's footer.
- `run`: the command starts in the background, as a card's own `run`
  action does: box does not wait for it, and its output is dropped. A
  command that cannot start shows in the footer.
- `emit: true`: nothing starts. The board's Rex block sends the event
  `action`, the one a list block sends (see "a board block"). `true` is
  the only value. A pane has no block to send from, so there
  `{{.Bin}} board` refuses the file at the start, with exit status 2:

      board.yaml: line 28: panels.needs.on.triage.emit: sends an event of a Rex block, and this board runs in a pane; set run or popup, or show the board in a block

An event goes out once for each marked card, in the order on screen, or
for the cursor card when none is marked. A command runs once for each marked card, or for the cursor card when
none is marked; popups open one after the other. It gets the card's id
three ways: in a list, every `{id}` is replaced by it; in a string it is
`$1`, and the string itself is never rewritten, so quote it as `"$1"`;
and in both, the environment has `BOX_ID` and `BOX_ACTION`. In a
list, an id that starts with `-` is refused where an argument starts
with `{id}`, since the program would read it as an option. The command
does not start, and the panel's footer says why. Inside an argument, as
in `--repo={id}` or `pr-{id}`, any id is filled in. An
`emit` action with no event of its name under `on` fails with a footer
error. To show the result of an event, let it change a file a `refresh`
trigger watches.

A text panel (`show: text`) shows the output of a command for the card
under the cursor of the other panel, which must be a list:

    detail:
      show: text
      input:
        run: [gh, pr, view, "{id}"]
        cursor: needs               # the list panel it follows

When the cursor lands on another card, the panel empties and says
`loading`. box stops a run still going for the card before, and runs the
command once the cursor has rested for 0.15 seconds. So moving fast over
many box starts one command and not one per card. The panel shows the
output when the command ends, not as it comes. The command gets the card's id as an event does: `{id}` in a list, `$1`
in a string, and `BOX_ID` in both. A list refuses an id that starts
with `-` where an argument starts with `{id}`, as for an event: the
command does not run, and the footer shows the refusal. The panel shows
what it writes to standard output as text, wrapped to the panel. A color
code in it has no effect and shows as text, with a space for its escape
character, so have the command write none; `syntax: spans` (below) is the
way to color the text. A failed command shows its
error in the footer, above what it did write. A run is stopped after 30
seconds, and output past 1 MiB or 5000 lines is cut. With the focus on
the text panel, the arrows, Page Up, Page Down, Home and End scroll it.
It takes `title`, `style.border`, `style.syntax` and `views`, and no other
style key.

The text does not run again while the cursor stays on a card, also when
that card's own text changes.

`syntax` says what the text is: `none` (the default), `diff` or `spans`.
With `diff`, box colors a unified diff:

    detail:
      show: text
      style: {syntax: diff}
      input:
        run: [gh, pr, diff, "{id}"]
        cursor: needs

An added line is green, a removed one red, a hunk header (`@@`) cyan, and
the header lines of a file (`diff --git` to `+++`) are bold. A line that
wraps keeps its color on every row. The color comes from how the line
starts, and inside a hunk that is the mark of the diff itself: a removed
line with the text `-- x` shows as `--- x`, and is red.

With `spans`, the command picks the colors. Each line it prints is one LINE
as a card has them (see "values"): a JSON string, or an array of spans.

    "drops the retry on a timeout"
    [{"text":"RISK HIGH","color":"red","bold":true},{"text":"  2 files"}]

A `text`, `color`, `bold` and `link` mean what they do in a card, and a text
gets the same cleaning, so a tab in it is one space. A span that wraps keeps
its style on every row. An empty line is an empty row. A line that is not a
LINE, because it is no JSON or has an unknown color, shows as plain text, and
the footer counts it and shows the latest one, as it does for a bad card
message:

    1-4/4  1 error  line 3: protocol: invalid message: span 1: unknown color "pink"

Such a line fails nothing: the lines around it keep their colors. In output
cut at 1 MiB, the line the cut falls in and the note after it are two of them.

`views` gives a text panel more than one command for the card, each shown by
a letter:

    detail:
      show: text
      title: PR                     # optional
      input: {cursor: needs}        # no run here: each view has its own
      views:                        # the first shows at the start
        - title: SUMMARY
          run: [./summary.sh, "{id}"]
        - title: DIFF
          key: d
          run: [gh, pr, diff, "{id}"]
          style: {syntax: diff}

- `title` is required. The panel's frame shows it, after the panel's own
  title when that is set: `PR: SUMMARY`. Without one it is `SUMMARY` alone.
- `key` is one letter, `a` to `z`, and required for every view but the first.
  It shows the view, and pressed again it goes back to the first one. Ctrl
  and the letter has to work too, so `c` (Ctrl+C quits), `i` (Tab), `m` and
  `j` (Enter) and `h` (Backspace) are errors when box reads the file. So
  are two views with the same key, and a key that is not a letter.
- `run` is the command, with the card's id as above. `style` takes `syntax`
  only; `input.run` and `style.syntax` of the panel do not go with `views`.

Ctrl and the letter shows the view from either panel, here Ctrl+D, and leaves
the filter and the marks as they are. With the focus on the text panel the
letter alone does the same. On the list a letter alone works as in list mode:
it goes into the filter, or runs the action a marked card has for it. The
last row names the key for the panel with the focus and the view it shows
now: `ctrl+d DIFF` on the list, `d DIFF` on the text panel.

Only the view on screen runs its command, and it follows the cursor as a
panel with one command does. A flip stops the run of the view it leaves. A
view keeps its output, and the place it was scrolled to, while the cursor
stays on the card, so a flip back shows it at once. A view whose command
failed, or was stopped before it ended, runs it again on the next flip. So a
command with nothing final to show yet can print a line that says so and
exit with a status other than 0.

`esc-quits: true` makes Esc quit the board, with exit status 0, when the
panel with the focus has nothing for Esc to clear: a list with no marks and
an empty filter, a feed with an empty filter, a text panel always. Before
that each Esc still clears one thing, marks first and then the filter. What
the other panel has does not count. The last row then names the key, as
`esc quit`. Use it for a board in a popup, and leave it off in a pane that
stays open. Default `false`. A box without this key refuses the file as
one with an unknown key.

A command is a YAML list, started as it is with no shell, or a string,
started as `sh -c STRING`. Commands start in the board file's folder, and
a relative `follow` path starts there too; `~/` is the home folder.

When the board ends, box stops the input commands that still run, each
with the processes it started, also those in the background: SIGTERM, and
SIGKILL for what is left 1 second later. Quitting waits for that, which
takes a second when something ignores SIGTERM. When the cursor moves on, a
text panel's command is stopped the same way before the next one runs.

Keys:

- Tab, Shift+Tab: move the keys to the other panel. Its frame and title
  turn cyan; the other panel's are dim.
- Ctrl+C: cancels the board, with exit status 130.
- Esc: clears in the panel with the focus, as in its mode. With
  `esc-quits`, it quits the board when nothing is left there to clear.
- Ctrl and the letter of a view: shows that view of the text panel, from
  either panel. With the focus on the text panel, the letter alone does too.
- Every other key goes to the panel with the focus and works as in its
  mode: typing filters, the arrows move or scroll, and in a
  list Space marks and Enter or a letter acts. Each panel keeps its own
  filter, cursor and marks.

Limit for now: a board has one split.

## page

    {{.Bin}} page FILE [--keys LETTERS] [--footer TEXT] [--text-size PERCENT]

Shows one page to read, with text and boxes, and prints the key that leaves
it. FILE is JSON Lines, one part of the page per line:

    {"lines":["\u001b[1;33mRISK MEDIUM\u001b[0m","It changes how a stream ends."],"edge":"#f1c26b","share":0.6}

- `lines`: the text, one string or list of spans per line, which wraps to the
  width there is. A line that starts with a bullet or a number keeps its rows
  lined up after it. In a string, escape sequences for bold, dim and the 8
  colors count, and any other is dropped. In a box drawn as an image, an empty
  line is half a row, and a line with only `─` is a thin line across the box.
- `box`: `true` puts the lines in a box.
- `edge`: the color of an edge around the box, as `#rrggbb`. It makes a box
  without `box` too. A part with neither is plain text.
- `share`: the part of the width a box takes, above 0 and at most 1 (the
  default). A box that has room beside the one before it goes there.

The boxes are images where the terminal shows them, and text boxes elsewhere.
j and k, the arrows, space, b, u, g and G scroll. Each letter of `--keys`
(default `q`) ends the page and is printed on stdout. Ctrl+C prints nothing and
exits with status 130. `--footer` is the text of the last row, dim
unless it has escape sequences of its own, and
`--text-size` works as in list mode. There is no Rex
block for a page.

## rex block

`{{.Bin}} rex install` writes `box.lua` to the Rex config folder. With
`require("box").setup()` in `init.lua`, it declares the plugin below, and its
`action` puts a block in the command palette. `{{.Bin}} rex lua` prints the file,
and its comments list the fields. To declare the plugin by hand:

    rex.plugin{ name = "box", command = { "/path/to/{{.Bin}}", "plugin" } }

With that line in Rex's `init.lua`, Rex starts `{{.Bin}} plugin` itself. A
block of the flavor `com.mad01.box.list` shows list mode, one of the
flavor `com.mad01.box.feed` shows feed mode, one of the flavor
`com.mad01.box.board` shows a board (see "a board block"), and one of the
flavor `com.mad01.box.flow` shows a flow (see "a flow block"). In a shell the
command is a usage error.

    rex api call session.new_split '{"session_id":"SESSION","direction":"horizontal","side":"after","layout":{"block":{"flavor":"com.mad01.box.list","options":{"card_style":"line","newest":"top"}}}}'

The options of a list and a feed are the flags of the mode that shape the
view, spelled with underscores:

- a list: `card_style`, `newest`, `esc_quits`, `wrap_last`, `rank`,
  `pictures` and `text_size`.
- a feed: `max`, `card_style`, `newest`, `wrap_last` and `clock`.

They have the values and defaults of the flags. One that is on or off
takes `true` or `false`, `max` and `text_size` take a number, and the others
take a string. `--out` is not an option, because a block sends events instead. A
list has one option that is no flag: `cursor_events`, `true` or `false`, has
it say where its cursor is (see "keys and events").
A list and a feed also take `command`, `env` and `cwd` (see "a block's
producer"). With an option the flavor does not have, or a value that does
not fit, no block is made, and the error names everything that is wrong:

    options: no option "nope", want one of card_style, clock, command, cwd, env, max, newest, wrap_last

`rex api call block_creator.list '{}'` lists the options and the events.

Nothing is piped in. The messages of a list or a feed come from the block's
producer, from its `apply` method, or from both.

### a board block

    {"file":"/path/to/board.yaml","env":{"PATH":"/opt/homebrew/bin:/usr/bin:/bin"}}

- `file`: the board file, the one `{{.Bin}} board` takes, as an absolute path.
- `config`: the board itself in place of `file`, as an object with the keys
  of a board file: `{"layout":{"columns":["a","b"]},"panels":{...}}`. A
  script can make a board with it and write no file. Set one of the two.
- `env`: variables for the board's commands, on top of the Rex server's
  environment. `PATH` works as for a producer.
- `cwd`: the folder the commands start in, as an absolute path. Without it
  that is the board file's folder. A relative path under `follow` or
  `changed` starts in the board file's folder also with `cwd`. A `config`
  has no folder, so there both start in `cwd`, or without it in a folder
  Rex keeps for the plugin.

`env` and `cwd` go for every command: inputs, triggers, text panels, events
and a card's own `run`. A board that cannot be read or has a mistake in it
is refused, with the message `{{.Bin}} board` gives. A command that fails
shows in the footer of its panel, as in a pane.

The block works as a board in a pane does, with these differences:

- A `popup` gets a pseudo terminal in the block, with the block's size and
  `TERM`. When the block shows in several terminals, it opens in the one that
  got the key, and the others go on with the board. It ends with that
  terminal: when the block closes or the plugin stops, it gets SIGHUP and
  SIGTERM, and 0.4 seconds later SIGKILL.
- When an input command ends, what it left running in the background is
  stopped, as for a producer. The stop when the block closes waits 0.4
  seconds before SIGKILL, not 1. What a `run` event started keeps running.
- It has no `apply` method.
- It sends the event `action` for an `emit` action whose name has
  `emit: true` under `on`: `"on":{"triage":{"emit":true}}`. The payload and
  the order are those of a list block. A name that is not under `on` sends
  nothing and shows an error in the panel's footer.

The file is read when the block is made and again after a restart of the
plugin or the server. When it has a mistake by then, Rex keeps the block's
place and shows it as `unavailable: restore_failed`. Repair the file and
restart the plugin:

    rex api call server.plugin_restart '{"name":"box"}'

### a flow

    producer | {{.Bin}} flow [--text-size PERCENT]

A flow shows cards that move from stage to stage: a lane for each stage, with
small cards of one line that slide to their next lane. A card can be in several
stages at once. A card is as wide as its text, between 7 and 18 times the text
size. When a stage fills up, its widest cards get narrower: first they drop their
note, then their name is cut.
`{{.Bin}} flow` shows one in a pane, and a block of the flavor
`com.mad01.box.flow` shows the same. The block takes the options `command`,
`env` and `cwd` (see "a block's producer"), and `text_size`, the flag
`--text-size` of list mode, with which the cards grow too. Both take only `flow` messages.
Each message is the whole picture, so a producer prints all of it again after
a change.

It draws images with the kitty graphics protocol, and asks the terminal
first. It shows the same stages and cards as text where the terminal does not
answer within a second, says no, gives no cell size in pixels, or has too
little room: under 97 pixels a stage, or 528 across, at a cell 36 pixels
high and text of the usual size. A stage with more cards than fit hides the last ones and says `+N more`
under its title, or after it as text. A hidden card fades in when a
place frees up, and one that loses its place fades out, so none jumps.

A card that comes into a stage goes in front, and the ones that were there keep
their order. So a full stage hides the card that came in first.

- `r` draws everything again, and so does the focus coming to the block, in
  case the terminal lost its images.
- A left click on a card does its `click` action, once for a double click. A
  `run` command starts in the background with the block's `env` and `cwd`, and
  its output is dropped. An `emit` sends the block event `action`, as a list
  does, with the card's id; in a pane there is no block to send from, and the
  first row says so. The number of hidden cards takes no click, and neither does
  a flow shown as text, where the terminal keeps the mouse to select with.
- Ctrl+C quits, and closes a block. No other key does anything.
- A bad message, or a producer that failed, shows in red in the first row until
  the next good message. The cards stay.
- It sends no events.

### a block's producer

The option `command` names a program that prints the block's messages, one
per line, as a producer does in front of `{{.Bin}} list`:

    {"command":["/path/to/producer.sh","ARG"],"env":{"PATH":"/opt/homebrew/bin:/usr/bin:/bin"},"cwd":"/path"}

- `command`: the program and its arguments. There is no shell, so a
  pipeline needs one: `["sh","-c","tail -n 200 -F \"$1\" | jq --unbuffered -c -f \"$2\"","sh","/path/events.jsonl","/path/card.jq"]`.
- `env`: variables on top of the Rex server's environment, which is not
  that of a login shell. Pass `PATH` when the command needs more than the
  system's programs. The program itself is looked for there too.
- `cwd`: the folder it starts in, as an absolute path. `~` is not
  expanded. Without it, that is a folder Rex keeps for the plugin.

`env` and `cwd` go for the `run` actions of a list's cards too, so a list
takes them without a `command` as well. A feed has no actions and refuses
them then.

The producer starts with the block, before any terminal is open. It starts
again when Rex brings the block back after a restart of the plugin or the
server, so the block fills up again. Give feed cards an id, so that a
producer that sends its last events again shows none of them twice.

Its lines are read as stdin is, and a bad one shows in the footer as
`line N`, counted over what the producer printed. When the producer ends,
the cards stay. After exit status 0 the footer says nothing about it, so a
producer can print its cards once and be done. After a failure the footer
shows why, with the last line of the producer's stderr:

    input ended  1 error  input: exit status 127: sh: jq: command not found

It is not started again. All other stderr is dropped: it reaches neither
the screen nor Rex's log, so a producer that has more to say writes a log
of its own. Its stdin is empty.

The producer runs in a process group of its own. `kill 0` in a script ends
that producer and nothing else. When the block closes, or the plugin
stops, the whole group gets SIGTERM, and what still runs 0.4 seconds later
gets SIGKILL. The plugin does that too when SIGTERM, SIGINT or SIGHUP ends
it, as `pkill {{.Bin}}` does. When the producer ends by itself, what it left
running in the group is stopped the same way.

### the apply method

A client sends messages to a list or a feed with `apply`, also when the block
has a producer:

    rex block call -b BLOCK apply '{"messages":[{"type":"card","id":"a","lines":["hello"]}]}'

`messages` holds messages of the protocol below, applied in order. A bad
one does not stop the rest. The answer says how many were applied, and for
each of the others why not, with its `index` in `messages`, from 0:

    {"applied":2,"errors":[{"index":1,"error":"protocol: unknown message type \"x\""}]}

The footer shows a bad message as `line N` too, where N counts every
message `apply` got, from 1. A card with an id the block has replaces that
card, as in the mode the block shows. Rex itself refuses the whole call,
and nothing is applied, when `messages` is missing or holds something that
is not an object, and when the call is larger than 1 MiB. An answer over
1 MiB, which takes thousands of bad messages, fails the call too, but the
good ones were applied.

The block keeps its cards for as long as it lives, also while its terminal
is not open yet. After a restart of the plugin or of Rex it has its
options, but the cards from `apply` are gone.

### keys and events

The keys are those of the mode, and Ctrl+C closes the block. In a list with
`esc_quits`, Esc closes it too, when there are no marks and the filter is
empty, and in a board with `esc-quits` in its file or `config`, when the
panel with the focus has nothing to clear. A block has no exit status, so a script cannot tell one from the
other. Leave the option off for a block that should stay in the layout.

A block has one view, however many terminals show it at a time: a filter
typed in one shows in the others. They share one size too, that of the
terminal opened or resized last, so in one of another size the view is cut
off or leaves cells empty until that terminal is resized.

A `run` action in a list starts its argv as in list mode, but as the
block's producer starts: with the block's `env` on top of the Rex server's
environment, its program looked for in the `PATH` there, and in the
block's `cwd`. Without `cwd` it starts in a folder Rex keeps for the
plugin, so give it absolute paths then.

An `emit` action in a list sends the block event `action`, and so does one
in a board whose name has `emit: true` under `on`. Its payload has the two
fields of a line in the `--out` file:

    {"action":"NAME","id":"CARD_ID"}

With several cards marked, each card sends an event of its own, in the
order the cards have on screen. An event over 1 MiB, which takes a card id
of that length, is not sent, and the footer says so. This prints the payloads one per line as
they come:

    rex events -s SESSION --json | jq -c --unbuffered '.payload.event.payload | select(.creator_name == "com.mad01.box" and .name == "action") | .payload'

With the option `cursor_events`, a list also sends the block event `cursor`,
with the id of the card under its cursor, so that something beside the list
can show that card:

    {"id":"CARD_ID"}

It is sent when the cursor has stayed on another card than that of the last
event for 0.15 seconds, so moving over many box sends nothing for those on
the way. The first one names the card the cursor starts on. A change to the
cards or the filter that puts the cursor on another card sends one too, and one
that leaves it there does not. When no card is under the cursor, because the
list is empty or the filter hides every card, the id is `""`. A list with no
message yet sends nothing.

Beside `creator_name`, `block_id` says which block sent the event. An
event only reaches a listener that is already connected: Rex does not keep
it for later, so start the listener before the user can act.

## the filter

Both modes filter as you type. In list mode the filter is one word,
because Space marks. In feed mode the filter takes spaces: the query
splits on them and every word must match. A word matches when its
characters appear in order, with gaps allowed, so `lgn` matches `login`. Smart case: a query with no capital
letter ignores case, and one with a capital letter matches case exactly.
The filter runs against the card's `match` text, or else every line's text
joined with spaces.

List mode underlines the letters the filter matched, in bold, on every
card it shows. A word is marked where it stands as one run, at the start
of a word when it can, and else letter by letter from the left. The marks
go on the lines the card draws. A card with `match` text of its own can
match on text it does not draw, and then shows fewer marks or none. Feed
mode does not mark.

With `--rank`, list mode shows the best match first while the filter
holds text. The filter word scores 3 when it stands in the match text as
one run at the start of a word, 2 as one run elsewhere, and 1 when its
letters only appear in order. Cards with the same score keep the order
they have without the flag, so `--newest` still decides among them. Each
change to the filter text puts the cursor on the first card, the best
match. An empty filter, or a scope prefix alone, shows the usual order.
Default off, so a list keeps the producer's order while you filter.

### the edge

A card may carry an `edge`, a color as `#rrggbb`. With `--pictures` it is the
color of the card's box. Without it, or for a card with none, the box is gray.
A list of text ignores it, and so does a card with a `row`.

### the row

A card may carry a `row`: 2 to 8 cells, each a string or a list of spans like an
item of `lines`. With `--pictures` each card is then one row of a panel, and the
cells stand below each other in columns. The second cell gets the room the
others leave, and is cut with `…` when it is wider. The others are as wide as
their widest text, and a column that is empty in every card takes no room. The
`lines` show in a list of text, and in a pane too narrow for the columns.

Cards after each other with the same `group` are in one panel, which has the
name of the group and the number of its cards above it. Send the cards of a
group together, or it gets more than one panel. A card with no `group` is in a
panel without a title. Panels are as wide as the pane, and the header, the
titles and the prompt start at its edge too. The filter looks at `match` or
`lines`, never at the row, so keep the same text in them.

### scopes

A card may carry a `scope`, the name of a set such as `ignored`. The
filter shows the default set, the cards with no scope, until its first
word selects scopes. That word selects them when it holds a colon and the
part before the first colon starts the name of a scope that some card
has, shown or not. Then only the cards in every scope that part starts
show. The rest of the word after the colon, and any later words in feed
mode, filter within them as above. The empty filter, and any filter whose
first word selects nothing, shows the default set.

Only the scopes present count. With cards in the scope `ignored`, `i:`,
`ign:` and `ignored:` show them all, and `i:lgn` shows the ignored ones
that match `lgn`. With no card in a scope that starts with `docs`, `docs:`
is plain filter text, so it still finds pull request titles like
`docs: fix typo`. When the first card of a scope arrives, or the last one
goes, the filter is read again.

Everything else works within the shown cards as it does without a scope:
the cursor, marks, letter keys, Enter and `--newest`. Marks on cards the
filter hides stay, as they do for any hidden card. The cards in a scope
keep the producer's order, so a producer that wants the latest ignored
pull request first sends its snapshot in that order.

A pull request list can send each ignored pull request with a scope and
an `x` action that brings it back. Type `i:` to see them, then Space and
`x` on one:

    {"type":"card","id":"pr-9","lines":["Bump deps"],"scope":"ignored","actions":{"x":{"run":["/usr/local/bin/unmute","pr-9"],"label":"unignore"}}}

## protocol

Each line on stdin is one JSON object, and its `type` field names the
message. Leading and trailing white space is trimmed, blank lines are
skipped, and fields the protocol does not know are ignored, so a producer
may send fields a later version understands. The one exception is a key
name in a card's `actions`, which must be one the protocol knows. A line may be up to 16 MiB,
its line ending not counted. A longer line is skipped and reported as an
error, and reading goes on with the next line.

### messages

`header` sets the line drawn above the cards. `text` is a LINE and is
required. A header with no color or bold of its own is drawn bold.

    {"type":"header","text":"Open pull requests"}

`card` adds a card, or replaces the card with the same id.

    {"type":"card","id":"pr-12","lines":["Fix login timeout",[{"text":"ci passing","color":"green"}]],"tone":"default","match":"fix login timeout pr-12","at":"2026-11-21T09:30:00Z","actions":{"enter":{"run":["open","https://example.com/pr/12"],"label":"open"},"x":{"run":["/usr/local/bin/mute","pr-12"],"label":"ignore"}}}

| Field | Type | Rule |
|-------|------|------|
| `id` | string | Keys the card for replace and remove. Required in list mode; in feed mode a card with no id always adds an entry. |
| `lines` | array of LINE | Required, 1 to 3 lines. |
| `tone` | COLOR | Colors every span that has no color of its own. Default `default`. |
| `match` | string | The text the filter runs against. Default: the line texts joined with spaces. |
| `at` | string | When the event happened, RFC3339 (`2026-11-21T09:30:00Z`). Feed mode shows it in the time column; list mode ignores it. |
| `scope` | string | The set the card belongs to, which the filter selects by prefix (see "scopes"). A lowercase letter, then lowercase letters, digits and hyphens, at most 32 characters. Default: no scope, the default set. |
| `edge` | string | A color as `#rrggbb` (see "the edge"). |
| `row` | array of LINE | The card as one row of a panel, 2 to 8 cells (see "the row"). |
| `group` | string | The title of the panel the row is in (see "the row"). |
| `actions.enter` | ACTION | What Enter does on the card in list mode. Feed mode ignores it. |
| `actions.a` to `actions.z` | ACTION | What that lowercase letter does on the card in list mode while it is marked. Feed mode ignores them. |

`actions` takes only the key names `enter` and `a` to `z`. Any other
name, a capital letter included, makes the card invalid, so a mistyped
key cannot leave a card without its action. A key whose action is `null`
has no action.

`remove` drops the card with `id`, which is required. In list mode an
unknown id is ignored; in feed mode every entry with that id goes.

    {"type":"remove","id":"pr-12"}

`snapshot` replaces every card at once with `box`, an array of card
objects with the fields above and no `type`. One invalid card refuses the
whole snapshot. List mode keeps the snapshot's order with either
`--newest`, and a repeated id keeps its first place and its last content.
Feed mode drops every entry, then adds the cards in order, so the last
card is the newest entry.

    {"type":"snapshot","cards":[{"id":"a","lines":["first"]},{"id":"b","lines":["second"]}]}

A list with no cards after a snapshot shows the snapshot's `empty` text, or
`no cards` without one. Before the first snapshot it shows `waiting for cards`.
Feed mode ignores `empty`.

    {"type":"snapshot","cards":[],"empty":"nothing to review"}

`clear` drops every card and keeps the header.

    {"type":"clear"}

`flow` is the whole picture of a flow block (see "a flow block"), and the only
message one takes. The other modes refuse it. The next one replaces it.

    {"type":"flow","title":"PR FLOW","stages":[{"id":"checks","title":"PR checks","note":"1 PR"},{"id":"done","title":"Done"}],"cards":[{"id":"pr-12","stage":"checks","name":"api#12","note":"failed","color":"red"}],"key":[{"color":"red","text":"failed"}]}

| Field | Type | Rule |
|-------|------|------|
| `title` | string | The first row. |
| `stages` | array | Required, 1 to 12, from first to last. Each has an `id` of its own, a `title`, and a `note`, a few words under the title. `+N more` takes the place of the note while the stage hides cards. |
| `cards` | array | The order counts for the first flow, and for cards that come into a stage together. After that a new card goes in front. |
| `cards[].id` | string | Required, at most once in a stage. The same id in several stages is one card in each. When it leaves one stage and is new in another, it moves there. |
| `cards[].stage` | string | Required, the `id` of a stage. |
| `cards[].name` | string | What the card shows. A name that is too long is cut, but not the part from its last `#` on. |
| `cards[].note` | string | A word or two at the end of the card. A card made narrower in a full stage leaves it out. |
| `cards[].color` | COLOR | The color of the dot and the note. Default: that of the text. |
| `cards[].click` | ACTION | What a left click on the card does. Default: nothing. |
| `key` | array | What the colors mean, as `{"color": COLOR, "text": STRING}`, in a row under the last stage. A flow shown as text leaves it out. |

### values

A LINE is a JSON string, or an array of spans. A string is one span with
no color. Any other JSON value, null included, is a bad line. A board's text
panel with `syntax: spans` takes a LINE for each line of its text.

A span is `{"text": STRING, "color": COLOR, "bold": BOOL, "link": URL}`.
Every field is optional. A span whose color is `default` or missing takes
the card's tone; in a text panel it is the terminal's normal text color.

A span with a `link` is a hyperlink in a terminal that knows them
(Operating System Command 8, OSC 8): the text opens the URL on a click,
or on the terminal's own key for links. Other terminals show the text as
without it. The URL must start with `http://` or `https://` and name a
host; any other link is invalid. A link takes no cells, and both modes
and the header draw it.

Four more fields of a span are for the images of a `row` and of a page:

- `size`: `small` or `large` text.
- `badge`: a pill around the text in its color, `fill` for a full one and `line`
  for an outline.
- `right`: `true` puts the span, and the ones after it, at the right end of the
  cell or line.
- `tab`: the column the span starts at, or later, from 0 to 80. The rows it wraps
  to start there too.

Text in cells ignores them, but a page keeps `right` and `tab` there.

    {"type":"card","id":"12","lines":[[{"text":"acme/api#12","link":"https://example.com/acme/api/pull/12"},{"text":" Fix login"}]]}

A COLOR is one of `default`, `red`, `green`, `yellow`, `blue`, `magenta`,
`cyan`, `white` and `dim`. They are the terminal's own colors, so the
user's theme picks the shade. `default` is the terminal's normal text
color, and `dim` is the faint attribute, not a hue. An empty or missing
color is `default`; any other name is invalid.

An ACTION sets exactly one of two fields:

- `{"run": ["PROGRAM", "ARG", ...]}`: an argv to start. It must not be
  empty and its first element must not be empty.
- `{"emit": "NAME"}`: an event name written to the `--out` file, or sent
  as a block event in a Rex block. It must not be empty.

Setting both, or neither, is invalid. An ACTION may also carry `label`,
a short name for it, such as `{"run": [...], "label": "ignore"}`. List
mode shows the label in the footer next to the key. Keep it to a word or
two; the footer cuts a label to 16 cells.

### untrusted text

Card text often comes from places the producer does not control, such as
pull request titles and commit messages. box replaces every control
character with a space in each string it keeps for drawing: span text,
span links, `match`, emit names and action labels. The control characters are U+0000 to U+001F (tab,
CR, LF and ESC among them), U+007F, and U+0080 to U+009F. So no producer
can send a terminal escape sequence. Text typed or pasted into the filter
gets the same replacement, and so does what a board's text panel shows,
whatever its `syntax`: with `diff` the colors are box's own, and with
`spans` they are the named ones above.

Two fields are never drawn, so they pass through as sent. A `run` argv is
started, not drawn. An id is a key: ids that differ only in a control
character stay two cards, and an emit writes the id back unchanged.

### errors

A line that breaks the protocol does not stop the stream. The footer
counts it and shows the latest one in red as `line N: <error>`, where N
counts every line from 1, blank lines included. The errors read:

- `protocol: bad JSON: ...`: not JSON, or a field of the wrong JSON type.
- `protocol: unknown message type "x"`: a missing or unknown `type`.
- `protocol: invalid message: card: lines: got 4, want 1 to 3`: well-formed
  JSON that breaks a rule; the text names the message and the field.
- `liststore: card id is required`: list mode got a card with no id.
- `longer than 16 MiB, skipped`: the line was too long to read, so cards
  dropped it.

## examples

A picker built with printf. Marking both targets and pressing Enter
appends one line per card to the `--out` file:

```sh
{
  printf '%s\n' '{"type":"header","text":"Deploy targets"}'
  printf '%s\n' '{"type":"card","id":"staging","lines":["staging",[{"text":"healthy","color":"green"}]],"actions":{"enter":{"emit":"deploy"}}}'
  printf '%s\n' '{"type":"card","id":"prod","lines":["prod",[{"text":"2 alerts","color":"red","bold":true}]],"actions":{"enter":{"emit":"deploy"}}}'
} | {{.Bin}} list --out /tmp/picked.jsonl

cat /tmp/picked.jsonl
# {"action":"deploy","id":"staging"}
# {"action":"deploy","id":"prod"}
```

A live log built with jq. Each log line becomes an entry, and error lines
are red. `--unbuffered` makes jq pass each line on at once instead of in
blocks:

```sh
tail -f app.log \
  | jq -R -c --unbuffered '{type: "card", lines: [.], tone: (if test("ERROR") then "red" else "default" end)}' \
  | {{.Bin}} feed --max 500
```

## failure modes

`stdin is a terminal; pipe card messages in`: the command ran with no
producer in front of it. Pipe something in: `producer | {{.Bin}} list`.

`list: open terminal: open /dev/tty: ...` (or `feed: ...`): there is no
controlling terminal, as in a launchd job, cron or a shell an agent runs
with no terminal. box needs one to read keys. Run it in a terminal pane;
`{{.Bin}} doctor` checks it.

The footer shows `line N: protocol: ...` in red: the producer sent a bad
line, and the "errors" section above says which rule it broke. Check the
producer's lines one by one with `producer | head -5 | jq -c .`.

Enter reports `emit needs --out FILE`: list mode was started without
`--out`, so an emit action has nowhere to go. A letter key reports the
same.

A letter runs an action instead of going into the filter: cards are
marked, and a marked card has an action for that letter. Press Esc to
clear the marks, then type; or type the filter before you mark.

A letter flips a board's text panel instead of going into the filter: the
text panel has the focus, and the letter is the key of one of its `views`.
Press Tab to go to the list, then type.

A view's letter goes into the filter instead of flipping the text panel: the
list has the focus. Press Ctrl and the letter, or Tab first.

The list quits on Esc: it runs with `--esc-quits`, and there were no
marks and no filter for Esc to clear. Drop the flag where the list should
stay open.

A card never shows: it has a `scope`, and the filter shows the default
set. Type the start of the scope's name and a colon, such as `i:` for
`ignored`; the footer then names the scope.

A word with a colon filters as text when you meant a scope: no card in
that scope is present, so there is nothing to select. The footer names no
scope.

The footer shows `protocol: invalid message: card: actions: unknown key
"..."`: a card's `actions` holds a key name other than `enter` and the
lowercase letters `a` to `z`.

Enter reports `failed: start "PROGRAM": ...`: the program is not on the
PATH box runs with, or not executable. The argv runs with no shell, so
pipes, globs and `~` do nothing; use `["sh", "-c", "..."]` for those.

A run action seems to do nothing: its output is discarded by design. Have
the command write to a file, or open a window of its own.

No colors, or the wrong ones: NO_COLOR is set, or TERM names a terminal
with fewer than 16 colors. `{{.Bin}} doctor` reports what it detects.

A block's footer says `input: exec: "NAME": executable file not found in
$PATH`, or its producer's stderr says `command not found`: the producer has
the environment of the Rex server. Pass a `PATH` in the option `env`.

A block's footer says `input: panic: ...`, or a call or a terminal of the
block fails with `panic: ...`: a bug in box, which ended that producer,
call or terminal and nothing else. The stack is in Rex's server log.

A block's producer still runs after the plugin was killed outright
(`kill -9`, a crash), next to the one Rex started for the restored block:
nothing was left to stop it. Its output leads nowhere, so most programs end
when they next write a line. A script that can go long without one should
end with its parent, for example
`while sleep 2 && kill -0 "$PPID"; do ...`.

The feed never shows new lines: the producer buffers its output. Use
`jq --unbuffered`, `grep --line-buffered`, or `stdbuf -oL` in front of it.

## version skew

A Rex server keeps the plugin it started. After an update of box, restart it:

    rex api call server.plugin_restart '{"name":"box"}'

Run `{{.Bin}} rex install` again too, so that `box.lua` is the one of this
version, and then `rex config reload`. The plugin speaks revision 64 of the Rex
plugin protocol, recorded from Rex 1.1.0-preview.2. Rex does not document that
protocol, so a newer Rex can refuse it. `rex server status` then shows the
plugin's error.

## first moves

1. `{{.Bin}} doctor` (the terminal opens, TERM is usable, 16 colors or
   more)
2. `printf '%s\n' '{"type":"card","id":"a","lines":["hello"]}' | {{.Bin}} list`
   (one card on screen; Ctrl+C quits)
3. `producer | head -5 | jq -c .` (each line parses as JSON on its own)
4. `{{.Bin}} version -o json` after an install
