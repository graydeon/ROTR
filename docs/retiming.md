# Retiming

`rotr-opt` (Go) gives each bus route one offset in whole minutes, both directions and every trip of the day, so that riders wait less at station transfers, without needing more buses.

```
go build ./cmd/rotr-opt
rotr-opt blocks -gtfs 20261102.zip -date 20261102          # how far each route can move
rotr-opt run -gtfs ... -blocks 20261102.zip \
  -tune 2026-11-02,... -test 2026-11-18,... \
  -offsets offsets.tsv -retime retimed.zip events-2026-11.tsv.gz subway-2026-11.tsv.gz
```

**Vehicles.** A set of offsets is allowed only if every bus, going from one trip to the next on its block (`block_id`, per service date), keeps at least the minimum layover (`-layover`, default 3 min). If the timetable already gives less, the gap may not shrink. If the next trip starts at a different stop, the gap may not shrink at all: the drive time is not published. `-station` treats two stops of one station as one stop. 36% of weekday blocks serve more than one route, so most routes cannot move alone (112 of 153 at 3 min). Linked routes can still move together.

**Score.** Scheduled minutes waited over every eligible station connection: something leaves within 60 minutes in the timetable as it stands. After a shift, a wait is capped at 60 minutes, also when nothing leaves later that day, so a shift cannot drop a connection from the score. A connection depends only on how far its two routes move against each other, so connections are summed per route pair into tables over that difference. Rescoring a route touches only its own pairs. A whole run takes under a minute.

**Search.** Coordinate descent. Moving a route pushes every route its buses tie it to, each by the least it must. Runs from zero and from 20 random feasible starts.

**Checks printed with every result:** no change; 200 random feasible offset sets; greedy (one route alone at a time); the vehicle check in seconds on every handoff; the retimed zip read back for a whole week, handoff by handoff; scheduled waits on every eligible connection, and actual waits on the same measured connections before and after, kept apart; routes and stations worse off; stranded riders; p90.

Actual times after a shift: the trip's recorded delay applied to the shifted schedule. A second run also moves the delay with the route's median delay in the new 15-minute slot.

**Boston, November 2026.** Settings: minimum layover 3 min, offsets within ±15 min, subway fixed, station transfers, waits capped at 60 min, every connection weighted the same. Offsets chosen on Mon to Thu 2, 3, 4, 5, 16, 17 November and tested on 18, 19, 23, 24, 25, 30 November. All twelve days run one bus timetable (checked trip by trip), so scheduled waits are the same on both halves. Only actual waits test days the search has not seen. December history is not published yet.

| Vehicle rule | Scheduled, all 289,117 eligible connections a day | Actual, measured, test days | Routes moved (only in a linked group) |
|---|---|---|---|
| Stop id must match | 11.1785 → 11.1549 min (−0.21%) | 13.5068 → 13.4986 (−0.008 min) | 68 of 153 (48) |
| Same station counts | 11.1785 → 11.1429 (−0.32%) | 13.5127 → 13.4907 (−0.022) | 112 (74) |
| No vehicle limits (reference, not feasible) | 11.1785 → 11.0423 (−1.22%) | 13.5512 → 13.5344 (−0.017) | 143 |

Baselines, stop rule: random feasible offsets are all worse than no change (+0.20% to +0.82%). Greedy reaches −0.14%.
On the 14 bus routes at Ruggles, with every other route held at zero, OR-Tools CP-SAT (`bench/exact.py`) proves the optimum under both vehicle rules, and the Go search finds the same offsets: no move under the stop rule, two routes under the station rule. Without vehicle limits, CP-SAT's best answer after 10 minutes uses the same 12 offsets as the Go search. It does not prove them optimal: its bound would allow up to about twice that gain on those routes.
MobilityData's validator (9.0.1) gives both retimed zips exactly the notices and counts of the original feed. The retimed zip moves only trips that run on the tuned weekday. Other service days keep their times, because their blocks were not checked.

Reading: the scheduled gain is about 1.4 seconds per connection. On measured connections, real delays shrink it to about half a second. The day-by-day changes run from −0.020 to +0.004 min.
