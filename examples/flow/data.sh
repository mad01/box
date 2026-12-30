#!/bin/sh
# A nightly data job: each table goes through the same steps.
. ./flow.sh
title="NIGHTLY DATA JOB"
stages=$(join "$(stage fetch Fetch)" "$(stage clean Clean)" "$(stage check Check)" "$(stage load Loaded)")
key=$(join "$(color yellow running)" "$(color red 'bad rows')" "$(color green ok)")

flow "$(card users fetch 40% yellow)" "$(card orders fetch 15% yellow)" "$(card stock fetch 80% yellow)"
flow "$(card users clean 25% yellow)" "$(card orders fetch 60% yellow)" "$(card stock check ok green)"
flow "$(card users check '3 bad' red)" "$(card orders clean 50% yellow)" "$(card stock load 12k green)"
flow "$(card users clean again yellow)" "$(card orders check ok green)" "$(card stock load 12k green)"
flow "$(card users load 9k green)" "$(card orders load 88k green)" "$(card stock load 12k green)"
