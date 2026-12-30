#!/bin/sh
# Many stages: flights from check-in to landing. Looks best with --text-size 75.
. ./flow.sh
title="DEPARTURES"
stages=$(join "$(stage checkin Check-in)" "$(stage gate Gate)" "$(stage board Boarding)" "$(stage taxi Taxi)" "$(stage air 'In the air')" "$(stage land Landed)")
key=$(join "$(color cyan 'on time')" "$(color red delayed)" "$(color magenta 'last call')" "$(color green arrived)")

put SK402 checkin 09:40 cyan
put AY811 checkin 09:55 cyan
put LH2415 gate 09:10 cyan
put KL1108 board 08:55 cyan
put BA777 taxi 08:40 cyan
put IB3120 air 08:20 cyan
move AF1063 air 08:15 cyan
move BA777 air 08:40 cyan
move LH2415 board 09:10 cyan
move AF1063 land 10:20 green
move KL1108 board 'last call' magenta
move SK402 gate 09:40 cyan
move AY811 checkin 10:35 red
move KL1108 taxi 08:55 cyan
move LH2415 taxi 09:10 cyan
move IB3120 land 10:44 green
move SK402 board 09:40 cyan
move KL1108 air 08:55 cyan
move AY811 gate 10:35 red
move BA777 land 10:50 green
move LH2415 air 09:10 cyan
