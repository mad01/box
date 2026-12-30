#!/bin/sh
# Plays the examples that need no keys, one after the other, for a screen
# recording. Each scene shows its command first. Close the pane to end it.
cd "$(dirname "$0")" || exit 1

# box runs the program box, and ends it after $seconds. The shell that starts
# the timer becomes box, so $$ is the process id of box.
box() {
  sh -c '(sleep "$0"; kill -INT $$) </dev/null >/dev/null 2>&1 & exec box "$@"' "$seconds" "$@"
}

# scene FOLDER SECONDS COMMAND
scene() {
  seconds=$2
  printf '\033[2J\033[H\n  \033[32m$\033[0m %s\n' "$3"
  sleep 1.2
  (cd "$1" && eval "$3")
}

printf '\033[?25l' # hide the cursor
while :; do
  scene flow 12 './parcels.sh | box flow --text-size 60'
  scene services 8 './services.sh | box list --pictures'
  scene flow 11 './kitchen.sh | box flow --text-size 140'
  scene incident 9 'box board board.yaml'
  scene page 5 'box page week.jsonl'
  scene flow 12 './flights.sh | box flow --text-size 75'
  scene music 7 'box board board.yaml'
  scene pictures 6 './inbox.sh | box list --pictures'
done
