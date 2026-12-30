#!/bin/sh
# Many small cards: 40 parcels go from the depot to the door, in groups of a
# random size. Parcels leave on even ticks and arrive on odd ones, since a new
# card moves the others in its lane, and those need time to get there. The seed
# makes every run the same. Looks best with --text-size 60.
awk -v tick="${TICK:-0.45}" '
BEGIN {
  split("Oslo Malmo Turku Bergen Aarhus Lund Tampere Visby", city, " ")
  srand(7)
  for (n = 0; n < 40; n++) {
    late[n] = rand() < 0.12
    leaves[n] = 2 + 2 * int(rand() * 7)
    arrives[n] = leaves[n] + 3 + 2 * int(rand() * 3) + late[n] * 2
  }
  for (now = 0; now <= 22; now++) {
    cards = ""; split("", count)
    for (n = 0; n < 40; n++) {
      stage = now < leaves[n] ? "depot" : now < arrives[n] ? "road" : "door"
      color = stage == "depot" ? "dim" : late[n] ? "red" : stage == "road" ? "yellow" : "green"
      count[stage]++
      cards = cards (n ? "," : "") sprintf("{\"id\":\"%d\",\"stage\":\"%s\",\"name\":\"#%d\",\"note\":\"%s\",\"color\":\"%s\"}", n, stage, 4100 + n, city[n % 8 + 1], color)
    }
    printf "{\"type\":\"flow\",\"title\":\"PARCELS TODAY\",\"stages\":[%s,%s,%s],\"cards\":[%s],\"key\":[%s]}\n", \
      lane("depot", "Depot"), lane("road", "On the road"), lane("door", "Delivered"), cards, \
      "{\"color\":\"yellow\",\"text\":\"on time\"},{\"color\":\"red\",\"text\":\"late\"},{\"color\":\"green\",\"text\":\"delivered\"}"
    fflush()
    system("sleep " tick)
  }
}
function lane(id, title) {
  return sprintf("{\"id\":\"%s\",\"title\":\"%s\",\"note\":\"%d parcels\"}", id, title, count[id])
}'
