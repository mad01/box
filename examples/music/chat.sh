#!/bin/sh
# The chat beside the songs, with a color for each person.
pause=${PAUSE:-1}

say() {
  printf '{"type":"card","lines":[[{"text":"%s","color":"%s","bold":true}],"%s"]}\n' "$1" "$2" "$3"
  sleep "$pause"
}

say Ida blue "something calm first"
say Omar magenta "then we dance"
say Kim yellow "louder please, the kitchen hears nothing"
say Lena cyan "last one is mine"
say Ida blue "good list"
