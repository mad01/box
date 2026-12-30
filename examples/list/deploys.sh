#!/bin/sh
# Prints one card per deploy target. Swap the lines for a call to your own API.
cat <<'JSON'
{"type":"header","text":"Deploy targets"}
{"type":"card","id":"web-staging","lines":["web  staging",[{"text":"healthy","color":"green"},{"text":"  v2.4.0, 12 min ago","color":"dim"}]],"actions":{"enter":{"emit":"deploy","label":"deploy"},"r":{"emit":"rollback","label":"roll back"}}}
{"type":"card","id":"web-prod","lines":["web  prod",[{"text":"healthy","color":"green"},{"text":"  v2.3.9, 2 days ago","color":"dim"}]],"actions":{"enter":{"emit":"deploy","label":"deploy"},"r":{"emit":"rollback","label":"roll back"}}}
{"type":"card","id":"api-staging","lines":["api  staging",[{"text":"deploying","color":"yellow"},{"text":"  v5.1.0, now","color":"dim"}]],"actions":{"enter":{"emit":"deploy","label":"deploy"},"r":{"emit":"rollback","label":"roll back"}}}
{"type":"card","id":"api-prod","lines":["api  prod",[{"text":"2 alerts","color":"red","bold":true},{"text":"  v5.0.7, 1 hour ago","color":"dim"}]],"actions":{"enter":{"emit":"deploy","label":"deploy"},"r":{"emit":"rollback","label":"roll back"}}}
{"type":"card","id":"worker-prod","lines":["worker  prod",[{"text":"healthy","color":"green"},{"text":"  v1.8.2, 5 days ago","color":"dim"}]],"actions":{"enter":{"emit":"deploy","label":"deploy"},"r":{"emit":"rollback","label":"roll back"}}}
JSON
