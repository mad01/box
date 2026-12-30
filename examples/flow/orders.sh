#!/bin/sh
# Orders of a web shop, from paid to delivered.
. ./flow.sh
title="ORDERS"
stages=$(join "$(stage paid Paid)" "$(stage pack Packing)" "$(stage road 'On the road')" "$(stage home Delivered)")
key=$(join "$(color blue new)" "$(color yellow 'in work')" "$(color red late)" "$(color green 'on time')")

flow "$(card 'Lamp#801' paid new blue)" "$(card 'Desk#802' paid new blue)" "$(card 'Chair#799' pack box yellow)" "$(card 'Rug#795' road 'on time' green)"
flow "$(card 'Lamp#801' pack box yellow)" "$(card 'Desk#802' paid new blue)" "$(card 'Chair#799' road 'on time' green)" "$(card 'Rug#795' home 10:42 green)"
flow "$(card 'Lamp#801' road 'on time' green)" "$(card 'Desk#802' pack box yellow)" "$(card 'Chair#799' road late red)" "$(card 'Rug#795' home 10:42 green)"
flow "$(card 'Lamp#801' home 11:15 green)" "$(card 'Desk#802' road 'on time' green)" "$(card 'Chair#799' home 11:58 red)" "$(card 'Rug#795' home 10:42 green)"
flow "$(card 'Lamp#801' home 11:15 green)" "$(card 'Desk#802' home 12:20 green)" "$(card 'Chair#799' home 11:58 red)" "$(card 'Rug#795' home 10:42 green)"
