#!/bin/sh
# Songs people ask for. The board puts the newest one on top.
pause=${PAUSE:-1.3}

song() {
  printf '{"type":"card","id":"%s","tone":"%s","lines":[[{"text":"%s","bold":true}],"%s"]}\n' "$1" "$3" "$1" "$2"
  sleep "$pause"
}

song "Slow Tram Home" "asked for by Ida" blue
song "Paper Lanterns" "asked for by Omar" magenta
song "Nine Lives" "asked for by Kim" yellow
song "Copper Moon" "asked for by Lena" cyan
