#!/bin/sh
# Prints the summary of pull request $1 for the right panel. Each line is a JSON
# string, or a list of spans with colors.
case "$1" in
12) cat <<'JSON'
[{"text":"RISK MEDIUM","color":"yellow","bold":true},{"text":"  2 files, +9 -2","color":"dim"}]

"A payment that times out is sent again, at most 3 times."

[{"text":"Check","bold":true}]
"- The same order key goes with each try, so nobody pays twice."
"- A refused card is not sent again."
JSON
;;
31) cat <<'JSON'
[{"text":"RISK LOW","color":"green","bold":true},{"text":"  1 file, +4 -1","color":"dim"}]

"The header shows the cart total beside the cart icon."

[{"text":"Check","bold":true}]
"- An empty cart shows no total."
JSON
;;
*) cat <<'JSON'
[{"text":"RISK HIGH","color":"red","bold":true},{"text":"  6 files, +12 -340","color":"dim"}]

"The worker reads from the new queue only."

[{"text":"Check","bold":true}]
"- The old queue is empty before this merges."
[{"text":"- test-integration failed","color":"red"}]
JSON
;;
esac
