#!/bin/sh
# Prints service events, one every PAUSE seconds. The deploy is sent twice with
# the same id, so its second event replaces the first one in place.
pause=${PAUSE:-0.7}

event() {
  printf '%s\n' "$1"
  sleep "$pause"
}

event '{"type":"header","text":"Service events"}'
event '{"type":"card","lines":[[{"text":"web  ","color":"cyan"},{"text":"GET /cart 200 in 41 ms"}]]}'
event '{"type":"card","lines":[[{"text":"api  ","color":"magenta"},{"text":"GET /orders 200 in 18 ms"}]]}'
event '{"type":"card","id":"deploy-51","lines":[[{"text":"ci   ","color":"blue"},{"text":"deploy api v5.1.0  "},{"text":"running","color":"yellow"}]]}'
event '{"type":"card","lines":[[{"text":"web  ","color":"cyan"},{"text":"POST /checkout 200 in 96 ms"}]]}'
event '{"type":"card","lines":[[{"text":"api  ","color":"magenta"},{"text":"ERROR payment gateway timed out","color":"red","bold":true}]]}'
event '{"type":"card","lines":[[{"text":"api  ","color":"magenta"},{"text":"WARN retry 1 of 3","color":"yellow"}]]}'
event '{"type":"card","lines":[[{"text":"api  ","color":"magenta"},{"text":"payment accepted on retry"}]]}'
event '{"type":"card","id":"deploy-51","lines":[[{"text":"ci   ","color":"blue"},{"text":"deploy api v5.1.0  "},{"text":"done","color":"green"}]]}'
event '{"type":"card","lines":[[{"text":"web  ","color":"cyan"},{"text":"GET /cart 200 in 39 ms"}]]}'
event '{"type":"card","lines":[[{"text":"api  ","color":"magenta"},{"text":"ERROR stock service returned 503","color":"red","bold":true}]]}'
event '{"type":"card","lines":[[{"text":"web  ","color":"cyan"},{"text":"GET /orders/81 200 in 52 ms"}]]}'
