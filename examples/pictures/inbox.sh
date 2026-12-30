#!/bin/sh
# Prints pull requests as rows of two panels. A terminal without images shows
# the "lines" of each card instead.

# row GROUP REPO TITLE STATE COLOR AGE
row() {
  printf '{"type":"card","id":"%s","group":"%s","lines":["%s",[{"text":"%s  ","color":"dim"},{"text":"%s","color":"%s"}]],"row":[[{"text":"%s","color":"dim"}],[{"text":"%s","bold":true}],[{"text":"%s","color":"%s","badge":"line"}],[{"text":"%s","color":"dim"}]],"actions":{"enter":{"emit":"open","label":"open"}}}\n' \
    "$2" "$1" "$3" "$2" "$4" "$5" "$2" "$3" "$4" "$5" "$6"
}

printf '%s\n' '{"type":"header","text":"Pull requests"}'
row "Needs your review" "api#12" "Retry a payment that times out" "checks passed" green "2 h"
row "Needs your review" "web#31" "Show the cart total in the header" "running" yellow "5 h"
row "Needs your review" "worker#7" "Drop the old queue client" "1 failed" red "1 d"
row "Yours" "api#14" "Log the order key with each payment" "approved" green "20 min"
row "Yours" "web#29" "Load the font from our own server" "changes asked" magenta "3 d"
# The same ids again: a check starts over and passes, and a review is done.
pause=${PAUSE:-1.4}
sleep "$pause"
row "Needs your review" "worker#7" "Drop the old queue client" "running" yellow "1 d"
sleep "$pause"
row "Needs your review" "web#31" "Show the cart total in the header" "checks passed" green "5 h"
row "Yours" "api#14" "Log the order key with each payment" "merged" magenta "now"
sleep "$pause"
row "Needs your review" "worker#7" "Drop the old queue client" "checks passed" green "1 d"
