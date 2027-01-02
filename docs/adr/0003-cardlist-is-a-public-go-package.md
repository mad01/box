# ADR-0003: other Go programs get one package of box, `cardlist`, and it is the card list alone

**Date:** 2027-01-02
**Status:** Accepted

**Scope:** `box`: `cardlist`, and `internal/listview`, `internal/input`,
`internal/host` and `internal/protocol`, which it passes its calls to.

## Context

All the code that draws was under `internal/`, so the only way to use it was to
run the program. `box list` takes the whole terminal it runs on. A Go program that
wants the card list inside its own screen, next to rows it draws itself, could
not have that.

The list was already built to be hosted. It is a Bubble Tea model, and board
mode gives it a part of the screen and cuts its view into rows.

A public package is hard to take back, since other modules then import it. It
also looks at odds with `why.md`, which says that box is not a general TUI
framework. These were the questions:

- How much of box becomes public: the one list, or the parts it is made of.
- Whether the public model is a type alias of `listview.Model`. That is the
  least code, and it makes every method public that `internal/listview` has for
  other parts of box, such as `Apply` and `Touch`.
- Whether a program hands over cards as Go values or as JSON Lines.
- Who draws the cards as images when the list is not the whole screen. The images
  are not part of the text Bubble Tea draws: the runner of `box list` writes them
  after each frame. Only the program around the list knows where on the screen they
  belong. And that runner clears every image on the terminal to draw anew.
- How such a program shows an image of its own, such as a logo above the list,
  when the next clear takes it off the terminal.

## Decision

- `cardlist` is the one package meant for other programs, and it is one list. box
  offers no parts to build another view from.
- The list in it is the one `box list` runs, and each call goes to that code. The
  package adds only what a program around the list needs. That is an error for an
  action when its `Config` has no `Starter` or no `Emitter`, and the shift by the
  program's rows above the list (`Below` and `Model.Pictures`).
- `cardlist.Model`, `CardStyle` and `Newest` are types of their own, not
  aliases. A method is public only when `cardlist` declares it.
- Cards go in as JSON Lines through `cardlist.Read`, and no card type is
  exported. So every card passes `protocol.Decode`, which takes the control
  characters out of the text box draws (ADR-0001).
- The id of a card and the argv of a run action come out of the package as the feed
  sent them, since ADR-0001 keeps both verbatim for commands. box never draws them,
  but a program around the list may, and then an escape sequence in an id would reach
  the terminal. So the docs say that they are raw, and `cardlist.Sanitize` is the
  cleaning box does to card text, for a program that draws one.
- Images go through `cardlist.Run`, which is the runner of `box list`. It stays the
  only writer of images on the terminal. The program's own model returns the
  pictures of its list, moved down by its rows, and the runner places them. That
  model is a `Pictured`. It passes each `Pen` and `Picture` on and cannot look
  inside, so they are no way to draw. The one thing a `Pen` tells is the size of a
  cell in pixels (`Pen.Cell`), which a program needs to choose the cells for an image
  of its own. `cardlist.PenForTest` makes a `Pen` for the tests of such a program,
  which have no runner to get one from.
- An image of the program's own goes the same way: `cardlist.Image` makes a
  `Picture` of an `image.Image`, an id and a box of cells. It takes a decoded image
  and not the bytes of a PNG. So the program decodes once and deals with a bad file
  itself, and the format does not matter. A changed image is another
  `image.Image`, since comparing pixels for every frame would take too long.
- `Image` has no options. It makes an image smaller to fit, in its own shape, and
  never larger, and it sends at most a million pixels. A program that wants
  another size or crop makes that image itself.
- No option lets the list end the program. `--esc-quits` of `box list` has no field
  in `Config`; a program asks `EscClears` and closes itself. Ctrl+C returns
  Bubble Tea's interrupt, which the program can drop.
- The package follows the version of box. While that is v0, any 0.x release may
  change it, and a program that imports it pins a version.
- The card protocol is the stable part. A change to it counts for every
  producer, not only for Go programs.

## Consequences

- A change in `internal/listview` can reach programs outside this repo. A
  change that breaks `cardlist` is a `feat!:`, which bumps the minor version
  while box is on v0.
- The public functions take and return Bubble Tea types, so a program that
  imports `cardlist` uses the same major version of Bubble Tea. A move to the
  next one is a breaking change here too.
- A program with pictures gives up `tea.NewProgram` for `Run`, and writes no images to
  the terminal itself. Those in the `Images` of its `tea.View` would go at the next
  clear, and Bubble Tea would not know.
- A program must not draw on an image it handed over. The runner reads it at its own
  time, and would not send the change.
- A program that imports `cardlist` also builds the runner and the fonts of the
  images, with pictures or without. The Rex plugin and the board stay out of it.
- A Go program writes its cards as JSON and has them decoded again in the same
  process. That costs some work per card, and it keeps one set of rules.
- A program that needs another view, or a part of this one, does not get it from
  box.
- A second program that needs the same addition would be the reason to widen the
  package. So would v1, when the package has to hold still.
