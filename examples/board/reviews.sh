#!/bin/sh
# Prints the pull requests of the left panel as cards.
cat <<'JSON'
{"type":"card","id":"12","lines":["Retry a payment that times out",[{"text":"acme/api#12  ","color":"dim"},{"text":"checks passed","color":"green"}]]}
{"type":"card","id":"31","lines":["Show the cart total in the header",[{"text":"acme/web#31  ","color":"dim"},{"text":"checks running","color":"yellow"}]]}
{"type":"card","id":"7","lines":["Drop the old queue client",[{"text":"acme/worker#7  ","color":"dim"},{"text":"1 check failed","color":"red"}]]}
JSON
