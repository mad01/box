#!/bin/sh
# Coding agents and the task each one works on.
. ./flow.sh
title="AGENTS"
stages=$(join "$(stage queue Queue)" "$(stage work Working)" "$(stage ask 'Needs you')" "$(stage done Done)")
key=$(join "$(color cyan working)" "$(color magenta question)" "$(color dim queued)" "$(color green done)")

flow "$(card 'fix login' work edit cyan)" "$(card 'add tests' queue next dim)" "$(card 'bump deps' queue next dim)" "$(card 'write docs' queue next dim)"
flow "$(card 'fix login' ask 'which key?' magenta)" "$(card 'add tests' work edit cyan)" "$(card 'bump deps' work build cyan)" "$(card 'write docs' queue next dim)"
flow "$(card 'fix login' work edit cyan)" "$(card 'add tests' work test cyan)" "$(card 'bump deps' done ok green)" "$(card 'write docs' work edit cyan)"
flow "$(card 'fix login' done ok green)" "$(card 'add tests' done ok green)" "$(card 'bump deps' done ok green)" "$(card 'write docs' ask 'tone?' magenta)"
flow "$(card 'fix login' done ok green)" "$(card 'add tests' done ok green)" "$(card 'bump deps' done ok green)" "$(card 'write docs' done ok green)"
