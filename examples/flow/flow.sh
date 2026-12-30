# Helpers the flows in this folder share. Each flow sets title, stages and key,
# then calls flow once for each picture.
pause=${PAUSE:-1.5}

# stage ID TITLE
stage() { printf '{"id":"%s","title":"%s"}' "$1" "$2"; }

# color COLOR TEXT, what a color means
color() { printf '{"color":"%s","text":"%s"}' "$1" "$2"; }

# card NAME STAGE NOTE COLOR
card() { printf '{"id":"%s","stage":"%s","name":"%s","note":"%s","color":"%s"}' "$1" "$2" "$1" "$3" "$4"; }

# join ITEM..., with commas
join() (IFS=,; printf '%s' "$*")

# flow CARD..., prints the whole picture. box finds the cards that moved by
# their id, and slides them.
flow() {
  printf '{"type":"flow","title":"%s","stages":[%s],"cards":[%s],"key":[%s]}\n' \
    "$title" "$stages" "$(join "$@")" "$key"
  sleep "$pause"
}
