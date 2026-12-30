# Examples

Each folder has one example: the program that makes the cards, and a GIF of
what box draws from them. The data is made up, so they run without an account
or a network.

Put `box` on your PATH (`make install`), then run a command from the folder of
its example. Ctrl+C ends each one.

| Example | What it is for | Run |
|---|---|---|
| [flow](#flow) | See where each thing is in a process | `./parcels.sh \| box flow --text-size 60` |
| [services](#services) | Watch the state of a few things | `./services.sh \| box list --pictures` |
| [pictures](#pictures) | Rows in panels, with badges | `./inbox.sh \| box list --pictures` |
| [page](#page) | A dashboard of boxes | `box page week.jsonl` |
| [incident](#incident) | Alerts over a live log | `box board board.yaml` |
| [music](#music) | A list beside a chat | `box board board.yaml` |
| [board](#board) | Read the details of the item under the cursor | `box board board.yaml` |
| [list](#list) | Pick some items and act on them | `./deploys.sh \| box list --out picked.jsonl` |
| [feed](#feed) | Follow a live log | `./events.sh \| box feed` |

The flow, services, pictures and page examples draw images in a terminal with
the kitty graphics protocol, such as Rex, kitty or Ghostty. Other terminals show
them as text.

`./reel.sh` plays six of the ones that need no keys, one after the other. The GIF in
the main README is a recording of it, in a pane of about 83 by 19 cells.

## flow

A flow has a lane for each stage. The program prints the whole picture again
after each change, and box slides the cards that moved. The number of stages and
`--text-size` decide how it looks.

**Parcels**: many small cards. A full lane says how many it hides.
`./parcels.sh | box flow --text-size 60`

![Forty small cards move from Depot to Delivered in groups. A few are red, for late.](flow/parcels.gif)

**A kitchen**: few large cards, to read from across a room.
`./kitchen.sh | box flow --text-size 140`

![Large cards for restaurant tables move from Ordered to Ready, one at a time.](flow/kitchen.gif)

**Departures**: six thin lanes. `./flights.sh | box flow --text-size 75`

![Flights move from Check-in to Landed. One is delayed and turns red.](flow/flights.gif)

## services

Each card has an `edge` color. The program sends a card again with the same `id`
when its state changes, and the card changes in place.

![Four services. Payments goes from healthy to slow to down and back, and its edge follows.](services/demo.gif)

## pictures

A card with a `row` and a `group` is a row in a panel. The filter and the keys
work as in any list.

![Pull requests in two panels. The badges change as checks pass and one is merged.](pictures/demo.gif)

## page

A page is text in boxes. `share` sets how wide a box is, so boxes can stand side
by side, and `edge` sets its color. Press q to leave it.

![A dashboard with three numbers in green, yellow and red boxes over a list of best sellers and a to-do list.](page/week.png)

## incident

A board with two panels, one over the other. The alerts change in place, and the
log grows. An alert that is over goes away.

![Alerts over a log. An alert goes from fire to seen to done while the log grows.](incident/demo.gif)

## music

The same kind of board with other settings: panels side by side, a box around
each card, and the newest on top. `tone` gives a whole card its color.

![Song requests in colored cards on the left, a chat on the right.](music/demo.gif)

## board

The list on the left picks what the panel on the right shows. Ctrl+D switches
between a summary and the diff of the pull request under the cursor.

![Pull requests on the left. The right panel shows the diff or the summary of the selected one.](board/demo.gif)

## list

Type to filter, mark with Space, act with Enter. Here the filter is `prod`, and
Enter writes a line for each marked deploy target to `picked.jsonl`, for a
script to read.

![A list of deploy targets is filtered to prod, two are marked, and Enter writes both to a file.](list/demo.gif)

## feed

New entries come in at the bottom. The deploy is sent twice with the same `id`,
so its entry changes from running to done in place. Typing `error` leaves the
errors.

![A log of service events grows line by line, and is then filtered to its two errors.](feed/demo.gif)
