# Helpers for the flows in this folder. A flow sets title, stages and key, puts
# its first cards in place, and then moves one card at a time. box starts a
# slide while others still go on, so the cards do not move together.
cards=""
moves=0

# stage ID TITLE
stage() { printf '{"id":"%s","title":"%s"}' "$1" "$2"; }

# color COLOR TEXT, what a color means
color() { printf '{"color":"%s","text":"%s"}' "$1" "$2"; }

# join ITEM..., with commas
join() (IFS=,; printf '%s' "$*")

# put NAME STAGE NOTE COLOR, adds a card or changes the one with that name
put() {
  take "$1"
  cards="$cards$(printf '{"id":"%s","stage":"%s","name":"%s","note":"%s","color":"%s"}' "$1" "$2" "$1" "$3" "$4")
"
}

# take NAME, takes a card away
take() {
  cards=$(printf '%s' "$cards" | grep -vF "{\"id\":\"$1\",")
  cards="${cards:+$cards
}"
}

# show prints the whole picture, and waits between 0.15 and 1 second. The waits
# are uneven, and the same in every run.
show() {
  printf '{"type":"flow","title":"%s","stages":[%s],"cards":[%s],"key":[%s]}\n' \
    "$title" "$stages" "$(printf '%s' "$cards" | paste -sd, -)" "$key"
  moves=$((moves + 1))
  sleep "$(awk -v n="$moves" 'BEGIN { srand(n * 7919); rand(); printf "%.2f", 0.15 + rand() * 0.85 }')"
}

# move NAME STAGE NOTE COLOR
move() { put "$@"; show; }
