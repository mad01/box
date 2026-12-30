#!/bin/sh
# Plays every flow in turn, over and over, for a screen recording. Ctrl+C ends it.
cd "$(dirname "$0")" || exit 1
while :; do
  for flow in pulls orders agents data; do
    "./$flow.sh"
    sleep 1
  done
done | box flow
