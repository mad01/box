# box configuration

## Where config lives

box has no configuration file of its own. Each run takes its settings
from flags, its cards from stdin, and its keys from /dev/tty. Nothing is
saved between runs.

`box board FILE` is the one command that reads a file: a board file
you write and pass by path. It sets the two panels, their style and
their inputs. `box docs` describes every key under "board mode".

## Flags

- `--version` (bool, default `false`): print the build version and exit,
  the standard cobra root flag.

`box list`:

- `--out FILE` (default none): append each emit action to FILE as a JSON
  line. FILE is created when missing. Without it, emit actions fail.
- `--card-style STYLE` (default `space`): how cards are set apart: `none`
  (nothing), `space` (a blank row), `line` (a dim rule under each card) or
  `box` (a dim rounded border).
- `--newest END` (default `bottom`): where a card with a new id goes,
  `bottom` or `top`. A snapshot keeps its own order either way.
- `--esc-quits` (bool, default `false`): Esc quits, with exit status 0,
  when there are no marks and the filter is empty. Before that, Esc
  clears the marks, then the filter. Feed mode has no such flag.
- `--wrap-last` (bool, default `false`): a card's last line that is wider
  than the card takes a second row, broken at a space, instead of being
  cut. A card whose lines fit looks the same.
- `--rank` (bool, default `false`): while the filter holds text, show the
  best match first and put the cursor on it. Cards that match equally
  well keep their order. Without filter text the order is the usual one.

A list block in Rex (`box plugin`) takes all of these but `--out` as
its options, so `--card-style line` is `"card_style": "line"` there.

`box feed`:

- `--max N` (default `1000`): keep the newest N entries. Below 1 is a
  usage error.
- `--card-style STYLE` (default `none`): as in list mode.
- `--newest END` (default `bottom`): where the newest entry shows,
  `bottom` or `top`. With `top`, Home follows the newest entry and End
  goes to the oldest.
- `--wrap-last` (bool, default `false`): as in list mode.
- `--clock FORM` (default `time`): the form of each entry's time, in
  local time: `time` (`16:06`) or `date-time` (`Dec  9 16:06`).

A feed block in Rex takes all of these as its options. A list and a feed
block also take `command`, `env` and `cwd`, which name the program that
prints their cards and say how it starts. The `run` actions of a list's
cards start with the same `env` and `cwd`. A board block takes `file` or
`config`, `env` and `cwd`.
`box docs` describes them under "rex block".

`box version -o json` prints the build metadata object instead of the
bare version token. `docs` and `doctor` take no flags.

## Rex config

`box rex install` writes `box.lua` to the Rex config folder: that of
`$REX_CONFIG`, or `$XDG_CONFIG_HOME/rex`, or `~/.config/rex`. `--dir FOLDER`
names another one. It replaces only a `box.lua` it wrote itself, and never a
link. `box rex lua` prints the file.

`box.setup{ bin = "/path/to/box" }` names the program when `setup` does not find
it. It looks in the server's `PATH`, then in `/opt/homebrew/bin`,
`/usr/local/bin`, `~/.local/bin`, `~/go/bin`, `~/bin` and `~/code/bin`.

## Environment variables

box reads no variable of its own. The terminal library reads these to
pick the colors it draws with, and `box doctor` reports the result:

- `TERM`: must be set and not `dumb`.
- `COLORTERM`: `truecolor` or `24bit` turns on full color.
- `NO_COLOR`: any value turns color off. Bold and dim still show.

A `run` action starts its argv with the environment and `PATH` box was
started with. In a Rex block, the option `env` adds to them.

## Example

A Rex config with one list in a popup and one feed beside the current pane:

```lua
local box = require("box")
box.setup()

box.action{ name = "todo", title = "todo: Show the list", command = "~/bin/todo-cards" }
box.action{
  name = "app_log", title = "app: Follow the log", flavor = "feed", where = "split",
  command = "~/bin/log-cards", options = { max = 200 },
}
```
