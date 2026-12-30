# Examples

Each folder has one example: the program that makes the cards, and a GIF of
what box draws from them. The data is made up, so they run without an account
or a network.

Put `box` on your PATH (`make install`), then run a command from the folder of
its example. Ctrl+C ends each one.

| Example | What it is for | Run |
|---|---|---|
| [flow](#flow) | See where each thing is in a process | `./demo.sh` |
| [list](#list) | Pick some items and act on them | `./deploys.sh \| box list --out picked.jsonl` |
| [pictures](#pictures) | The same picker, drawn as rows in panels | `./inbox.sh \| box list --pictures` |
| [feed](#feed) | Follow a live log | `./events.sh \| box feed` |
| [board](#board) | Read the details of the item under the cursor | `box board board.yaml` |
| [page](#page) | Read one summary | `box page release.jsonl` |

The flow, pictures and page examples draw images in a terminal with the kitty
graphics protocol, such as Rex, kitty or Ghostty. Other terminals show them as
text.

## flow

A flow has a lane for each stage. The program prints the whole picture again
after each change, and box slides the cards that moved. `./demo.sh` plays the
four flows in turn. To see one, run it on its own, such as
`./orders.sh | box flow`.

**Pull requests** (`pulls.sh`), from the first check to the deploy:

![Three pull requests move from Checks to Deployed. One fails its checks on the way.](flow/pulls.gif)

**Orders** (`orders.sh`) of a web shop, from paid to delivered:

![Four orders move from Paid to Delivered. One of them is late.](flow/orders.gif)

**Coding agents** (`agents.sh`), with a lane for the ones that wait on you:

![Four tasks move from Queue to Done. Two stop in the lane Needs you with a question.](flow/agents.gif)

**A nightly data job** (`data.sh`), where each table goes through the same
steps:

![Three tables move from Fetch to Loaded. One has bad rows and goes back to Clean.](flow/data.gif)

## list

Type to filter, mark with Space, act with Enter. Here the filter is `prod`, and
Enter writes a line for each marked deploy target to `picked.jsonl`, for a
script to read.

![A list of deploy targets is filtered to prod, two are marked, and Enter writes both to a file.](list/demo.gif)

## pictures

A card with a `row` and a `group` is a row in a panel when the list runs with
`--pictures`. The filter and the keys work as in any list.

![Pull requests in two panels, Needs your review and Yours, with a colored badge for the state of each.](pictures/demo.gif)

## feed

New entries come in at the bottom. The deploy is sent twice with the same `id`,
so its entry changes from running to done in place. Typing `error` leaves the
errors.

![A log of service events grows line by line, and is then filtered to its two errors.](feed/demo.gif)

## board

The list on the left picks what the panel on the right shows. Ctrl+D switches
between a summary and the diff of the pull request under the cursor.

![Pull requests on the left. The right panel shows the diff or the summary of the selected one.](board/demo.gif)

## page

A page is text in boxes, for one thing to read before a decision. Press q to
leave it.

![A release page with boxes for the risk, the checks, the changes and how to roll back.](page/demo.gif)
