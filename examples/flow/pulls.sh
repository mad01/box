#!/bin/sh
# Pull requests, from the first check to the deploy.
. ./flow.sh
title="PULL REQUESTS"
stages=$(join "$(stage checks Checks)" "$(stage review Review)" "$(stage merge 'Merge queue')" "$(stage done Deployed)")
key=$(join "$(color yellow running)" "$(color red failed)" "$(color blue waiting)" "$(color green ready)")

flow "$(card 'api#12' checks running yellow)" "$(card 'web#31' checks running yellow)" "$(card 'worker#7' review waiting blue)"
flow "$(card 'api#12' review waiting blue)" "$(card 'web#31' checks failed red)" "$(card 'worker#7' merge ready green)"
flow "$(card 'api#12' merge ready green)" "$(card 'web#31' checks running yellow)" "$(card 'worker#7' done live green)"
flow "$(card 'api#12' done live green)" "$(card 'web#31' review waiting blue)" "$(card 'worker#7' done live green)"
flow "$(card 'api#12' done live green)" "$(card 'web#31' done live green)" "$(card 'worker#7' done live green)"
