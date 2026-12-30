#!/bin/sh
# The open alerts. A new state of an alert replaces the old one, and remove
# takes an alert that is over off the list.
pause=${PAUSE:-0.8}

alert() {
  printf '{"type":"card","id":"%s","lines":[[{"text":"%s  ","color":"%s","bold":true},{"text":"%s"},{"text":"  %s","color":"dim"}]]}\n' "$1" "$2" "$3" "$1" "$4"
}

alert "disk on db-2 at 81%" WARN yellow "since 08:12"
sleep "$pause"; sleep "$pause"
alert "payments does not answer" FIRE red "now"
sleep "$pause"
alert "checkout errors at 12%" FIRE red "now"
sleep "$pause"; sleep "$pause"
alert "payments does not answer" SEEN magenta "Kim looks at it"
sleep "$pause"; sleep "$pause"
printf '%s\n' '{"type":"remove","id":"checkout errors at 12%"}'
sleep "$pause"
alert "payments does not answer" DONE green "after 4 min"
