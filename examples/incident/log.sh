#!/bin/sh
# What happens during the incident, one line at a time.
pause=${PAUSE:-0.8}

line() {
  printf '{"type":"card","lines":[[{"text":"%-9s","color":"%s"},{"text":"%s","color":"%s"}]]}\n' "$1" "$2" "$3" "${4:-default}"
  sleep "$pause"
}

line web cyan "GET /cart 200"
line payments magenta "connection pool is full" yellow
line payments magenta "ERROR timed out after 30 s" red
line web cyan "ERROR POST /checkout 502" red
line pager blue "paged Kim"
line Kim green "restarts payments"
line payments magenta "ready, 20 connections" green
line web cyan "POST /checkout 200" green
line pager blue "resolved" green
