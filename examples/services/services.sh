#!/bin/sh
# A wall of services. A card sent again with the same id changes in place, so
# the edge and the text of a service follow its state.
pause=${PAUSE:-1.4}

# service NAME STATE COLOR EDGE DETAIL
service() {
  printf '{"type":"card","id":"%s","edge":"%s","lines":["%s",[{"text":"%s","color":"%s","bold":true},{"text":"  %s","color":"dim"}]]}\n' \
    "$1" "$4" "$1" "$2" "$3" "$5"
}
up() { service "$1" healthy green '#7bc47f' "$2"; }
slow() { service "$1" slow yellow '#f1c26b' "$2"; }
down() { service "$1" down red '#f07178' "$2"; }

printf '%s\n' '{"type":"header","text":"Services"}'
up web "41 ms, 320 requests a second"
up api "18 ms, 910 requests a second"
up payments "96 ms, 12 requests a second"
up search "33 ms, 140 requests a second"
sleep "$pause"
slow payments "840 ms, 12 requests a second"
sleep "$pause"
down payments "no answer for 20 seconds"
slow api "410 ms, 870 requests a second"
sleep "$pause"
slow payments "starting again"
sleep "$pause"
up payments "91 ms, 14 requests a second"
up api "19 ms, 905 requests a second"
sleep "$pause"
