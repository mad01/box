#!/bin/sh
# Few large cards, to read from across a room: the orders of a restaurant.
# Looks best with --text-size 140.
. ./flow.sh
title="KITCHEN"
stages=$(join "$(stage new Ordered)" "$(stage stove Cooking)" "$(stage pass Ready)")
key=""

put 'Table 4' new pasta blue
move 'Table 9' stove '6 min' yellow
move 'Table 2' new soup blue
move 'Table 4' stove pasta yellow
move 'Table 9' pass 'serve now' green
move 'Table 7' new fish magenta
move 'Table 2' stove soup yellow
take 'Table 9'; show
move 'Table 5' new cake cyan
move 'Table 7' stove fish yellow
move 'Table 2' pass 'serve now' green
move 'Table 4' stove burnt red
move 'Table 5' pass 'serve now' green
move 'Table 4' pass 'serve now' green
