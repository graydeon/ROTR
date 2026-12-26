# Retiming

Everything on this page counts connections, each the same unless a row says otherwise. The search weighted by estimated riders is on its own page: [retiming by riders, Minneapolis](retiming-riders.md).

`rotr-opt` (Go) gives each bus route one offset in whole minutes, both directions and every trip of the day, so that riders wait less at station transfers, without needing more buses.

```
go build ./cmd/rotr-opt
rotr-opt blocks -gtfs 20261102.zip -date 20261102          # how far each route can move
rotr-opt run -gtfs ... -blocks 20261102.zip \
  -tune 2026-11-02,... -test 2026-11-18,... \
  -offsets offsets.tsv -retime retimed.zip events-2026-11.tsv.gz subway-2026-11.tsv.gz
```

**Vehicles.** A set of offsets is allowed only if every bus, going from one trip to the next on its block (`block_id`, per service date), keeps at least the minimum layover (`-layover`, default 3 min). If the timetable already gives less, the gap may not shrink. If the next trip starts at a different stop, the gap may not shrink at all: the drive time is not published. `-station` treats two stops of one station as one stop. 36% of weekday blocks serve more than one route, so most routes cannot move alone (112 of 153 at 3 min). Linked routes can still move together.

**Score.** Scheduled minutes waited over every eligible station connection: something leaves within 60 minutes in the timetable as it stands. After a shift, a wait is capped at 60 minutes, also when nothing leaves later that day, so a shift cannot drop a connection from the score. A connection depends only on how far its two routes move against each other, so connections are summed per route pair into tables over that difference. Rescoring a route touches only its own pairs. A whole run takes 1 to 8 minutes, depending on the city.

**Search.** Coordinate descent. Moving a route pushes every route its buses tie it to, each by the least it must. Runs from zero and from 20 random feasible starts.

**Checks printed with every result:** no change; 200 random feasible offset sets; greedy (one route alone at a time); the vehicle check in seconds on every handoff; the retimed zip read back for a whole week, handoff by handoff; scheduled waits on every eligible connection, and actual waits on the same measured connections before and after, kept apart; routes and stations worse off; stranded riders; p90.

Actual times after a shift: the trip's recorded delay applied to the shifted schedule. A second run also moves the delay with the route's median delay in the new 15-minute slot.

**Boston, November 2026.** Settings: minimum layover 3 min, offsets within ±15 min, subway fixed, station transfers, waits capped at 60 min, every connection weighted the same. Offsets chosen on Mon to Thu 2, 3, 4, 5, 16, 17 November and tested on 18, 19, 23, 24, 25, 30 November. All twelve days run one bus timetable (checked trip by trip), so scheduled waits are the same on both halves. Only actual waits test days the search has not seen. December history is not published yet.

| Vehicle rule | Scheduled, all 289,117 eligible connections a day | Scheduled, not capped | Actual, measured, test days | Missed, test days | Routes moved (only in a linked group) |
|---|---|---|---|---|---|
| Stop id must match | 11.1785 → 11.1549 min (−0.21%) | −0.23% | 13.5068 → 13.4986 (−0.008 min) | 15.05% → 15.12% | 68 of 153 (48) |
| Same station counts | 11.1785 → 11.1429 (−0.32%) | −0.35% | 13.5127 → 13.4907 (−0.022) | 15.06% → 15.12% | 112 (74) |
| No vehicle limits (reference, not feasible) | 11.1785 → 11.0423 (−1.22%) | −0.84% | 13.5512 → 13.5344 (−0.017) | 15.08% → 15.43% | 143 |

**Correction (0.3.1).** The 60-minute cap flatters the no-vehicle-limits row: the search moved some connections past the cap, where they cost nothing more. "Not capped" scores the same offsets with no cap and leaves out connections with nothing later that day: 60 a day under the stop rule, 78 under the station rule, 302 with no vehicle limits. The two valid timetables barely change. The no-limits reference falls from −1.22% to −0.84%.

**Missed connections** (measured, test days): the rider was ready after the promised vehicle actually left; stranded riders count as missed. Measured: 61.5% to 62.1% of eligible connections. All three sets of offsets raise the rate slightly. The search does not aim at it.

Baselines, stop rule: random feasible offsets are all worse than no change (+0.20% to +0.82%). Greedy reaches −0.14%.
On the 14 bus routes at Ruggles, with every other route held at zero, OR-Tools CP-SAT (`bench/exact.py`) proves the optimum under both vehicle rules, and the Go search finds the same offsets: no move under the stop rule, two routes under the station rule. Without vehicle limits, CP-SAT's best answer after 10 minutes uses the same 12 offsets as the Go search. It does not prove them optimal: its bound would allow up to about twice that gain on those routes.
MobilityData's validator (9.0.1) gives both retimed zips exactly the notices and counts of the original feed. The retimed zip moves only trips that run on the tuned weekday. Other service days keep their times, because their blocks were not checked.

Reading: the scheduled gain is about 1.4 seconds per connection. On measured connections, real delays shrink it to about half a second. The day-by-day changes run from −0.020 to +0.004 min.

**Three cities, every kind of transfer.** The same days, search and strict vehicle rule (`-hub -street`, 0.6.2). Unseen days:

| | Boston | New York | Minneapolis |
|---|---|---|---|
| Actual wait, riders reached | 13.780 → 13.771 min (−0.010) | 11.146 → 11.093 (−0.053) | 15.555 → 15.513 (−0.042) |
| The same on the tune days | −0.007 | −0.049 | −0.050 |
| Change with each stranded rider as 60 min / 180 min | −0.008 / −0.005 | −0.046 / −0.030 | −0.035 / −0.016 |
| Missed | 14.93% → 14.95% | 18.59% → 18.69% | 8.10% → 8.16% |
| Stranded, six days | 2,511 → 2,558 | 49,253 → 52,511 | 5,261 → 5,633 |
| Scheduled wait, every eligible connection | 12.653 → 12.639 (−0.11%) | 8.738 → 8.718 (−0.23%) | 14.578 → 14.466 (−0.77%) |

None meets the [bar](roadmap.md), and each strands more riders. **Correction (0.6.2):** up to 0.6.1 ROTR ignored New York transfer rules that name a station and lost the direction of trains without a timetable trip, so about half of the subway station connections were missing. The Boston and New York columns are from 0.6.2; in 0.6.1 New York read 11.203 → 11.153 (−0.050) and Boston 13.759 → 13.750. The earlier Boston tables on this page were not run again with 0.6.2 and may have moved a little. **Correction (0.6.1):** the README gave the change in wait without the rise in missed and stranded riders. The average leaves stranded riders out, so a rider who becomes stranded lowers it. The third row puts them back: at 60 minutes, the cap on scheduled waits, the gain shrinks by 13% to 17%; at 180, what the search for actual waits charges, by 43% to 62%. The commands are in the [README](../README.md#reproduce-held-out-evaluation).

**Why the New York and Minneapolis figures changed in 0.6.1.** Up to 0.6.0 the README gave results of 0.4.0: actual wait −0.056 min in New York and −0.086 in Minneapolis. That version had no hub tier. Since 0.5.0 `-street` alone leaves hub transfers out in those two cities, so later versions could not repeat them; the table above scores all transfers. In Minneapolis the larger set halves the gain. Also, `rotr feed` wrote the joined New York bus timetable in a different row order each time, and the 0.4.0 result depends a little on that order (−0.049 instead of −0.056 with another order). The order is now fixed.

**Does a route's delay stay the same when it moves?** Measured on the 12 days, bus lines with a recorded time, 15-minute slots with at least 40 lines: a route's median delay changes by a median of 54 s (p90 171 s) from one slot to the next, and by 51 s (p90 164 s) between the same slot on tune and test days. So neighbouring quarter-hours differ about as much as one week from the next. There is a drift at the rush-hour edges: delay grows by 20 to 35 s per quarter-hour as the morning and evening rush begin, and falls by 15 to 44 s per quarter-hour from 17:45 to 18:45. The second run moves each trip's delay by that drift. On the test days it gives −0.010 min (stop rule), −0.019 (station rule) and −0.004 (no vehicle limits), against −0.008, −0.022 and −0.017 with the recorded delay kept.

## Limits of this result

- One offset per route for the whole day.
- Every connection weighted the same; how many riders make each transfer is not published.
- Subway times fixed; only bus routes move.
- No change to single trips, running times or the number of buses.
- Measured connections lean toward longer waits: their average scheduled wait is 12.6 min, against 11.2 for every eligible connection.
- One month of data: 12 November 2026 weekdays, one bus timetable.
- Station transfers only.

## Ceiling tests

Each idea run with no vehicle limits at all, so none of these is a valid timetable. The number is the most the idea could gain in this setting. Same 12 days and split, offsets within ±15 min, station transfers. Actual waits are on measured connections only (about 61% of eligible connections), and every gain is against the timetable as it stands. Bar set before building any of them: at least 0.25 min per connection on the test days, or 1 point fewer missed connections, keeping at least half the tune-day gain, with no more stranded riders.

| Idea | Tune days | Test days | Test days better | Missed, test |
|---|---|---|---|---|
| One offset per route, aimed at scheduled waits (0.3.0) | −0.011 | −0.017 | 4 of 6 | 15.08% → 15.43% |
| A: aimed at actual waits (recorded delays, no cap) | −0.158 | −0.068 | 6 of 6 | 15.08% → 15.09% |
| A: actual waits + 5 min per missed connection | −0.168 | −0.088 | 6 of 6 | 15.09% → 15.07% |
| A: actual waits + 15 min per missed connection | −0.158 | −0.080 | 6 of 6 | 15.09% → 14.98% |
| C: an offset per period, actual + 5 min, jumps ≤ 2 min | −0.252 | −0.108 | 6 of 6 | 15.08% → 15.06% |
| C: the same, jumps ≤ 5 min | −0.300 | −0.148 | 6 of 6 | 15.09% → 15.00% |

Minutes per measured connection reached. Aiming at actual waits makes scheduled waits worse (+0.8% to +1.3%) and strands 120 to 220 more riders over the six test days.

**A: actual waits and missed connections** (`-objective actual -miss-penalty N`). The search scores each offset on the tune days' recorded delays. Its set is the connections measured at every offset difference (881,033 of 1,097,621 measured at no shift). Actual waits are not capped here, because a cap lets the search push waits past it for free. A stranded rider counts as 180 min. Penalties of 0, 5, 10 and 15 min per missed connection were run. None makes the average worse, and the largest cut in misses on the test days is 0.1 point.

**B: rider weights** (`-weights`). Route-to-route transfer counts are not published. The weights are a proxy built from the agency's open data (CC0): bus boardings and alightings by trip and stop, Fall 2025; rail by period and station, Fall 2019, the latest CC0 rail release, scaled per line to Fall 2025 with the monthly ridership by line. For a transfer from A onto B at a station in a period, the weight is A's alightings there times B's share of the station's boardings, spread over that period's connections. It treats every alighting rider at a station as a possible transfer, so it is a rough stand-in, not a count. On weighted minutes, the best test-day gain is −0.04 (actual waits, penalty 0), against −0.15 on the tune days, and unweighted waits get slightly worse. The weights change which routes move: weighted and equal-weight runs agree on only 15 to 16 of 153 offsets.

**C: an offset per route and period** (`-periods`, `-jump`). Five weekday periods, from the agency's Service Delivery Policy (December 2025, Table 1), merged: before 9:00, 9:00 to 13:30, 13:30 to 16:00, 16:00 to 18:30, after 18:30. A trip's period is its start time. The search's tables are approximate at period boundaries, where neighbouring trips move by different amounts. The reported results score every trip at its own offset, which is exact. With no cap on the jump between periods, the search exploits that approximation and the test days get worse. So the cap is part of the result; the no-cap ceiling is at least the best capped one. Jumps of up to 2 min: −0.108 on the test days; up to 5 min: −0.148; up to 10 min: −0.088, where the tables are 1% off.

**D: all three together** (periods, proxy weights, actual waits with a 5-minute miss penalty). Weighted, test days: −0.052 (jumps ≤ 2 min), −0.060 (≤ 5), −0.015 (≤ 10), against −0.20 to −0.23 on the tune days.

Reading: for Boston bus routes on these 12 November weekdays, with these levers, no ceiling reaches the bar. The largest gain on days the search has not seen is 0.15 minutes per measured connection, with no vehicle limits.


## Single trips

Published retiming moves single trips by a minute or two, not whole routes. `rotr-opt trips` measures the most that could gain, as a ceiling: no vehicle limits, so **none of these is a valid timetable**.

```
rotr-opt trips -gtfs ... -tune DATES -test DATES -tiers hub,street -rare [-objective buffer] [-positions] LOGS
```

- Every bus trip may move as a whole by −3 to +3 whole minutes. Running times do not change. Rail does not move.
- Kept even here, because they are part of the idea: the gap between neighbouring trips of a route and direction changes by at most 2 minutes; a move is rejected if it strands more riders or loses a last connection of the day.
- A trip is named across days by route, direction, first stop and scheduled start (trip ids change from one weekly timetable to the next).
- Every trip is a free variable, so fitting noise is the main risk. A move is kept only if it lowers the objective in total and on at least two thirds of the tune days.
- Objectives: plain (average actual wait on the tune days), and buffered (a wait under 3 minutes beyond the walk earns nothing, and each missed connection costs 5 minutes).
- Each connection keeps a window of departures wide enough that no set of moves can make the rider use one outside it, so scoring is exact. Every run rescores the test days with the wait calculator on departures shifted trip by trip; all runs agreed on every connection.

**Minneapolis.** Tuned on 31 Monday-to-Thursday days, 8 September to 29 October 2026; tested on 19, 2 November to 3 December without Thanksgiving. One fall timetable throughout (weekly edits of a few trips). Predicted times: 60% of tune-day visits, 72% of test-day visits. Minutes per connection reached:

| Scope | Objective | Tune | Test | Test days better (range) | Missed, test | Stranded, test |
|---|---|---|---|---|---|---|
| Onto routes every 15 min or less often, hub and street | plain | −0.166 | **−0.108** | 19 of 19 (−0.136 to −0.090) | 6.44% → 6.46% | 19,278 → 17,466 |
| the same | buffered | −0.163 | −0.103 | 19 of 19 (−0.133 to −0.085) | 6.44% → 6.40% | 19,278 → 17,471 |
| Hub tier, every route | plain | −0.154 | −0.101 | 19 of 19 (−0.118 to −0.080) | 8.21% → 8.20% | 9,698 → 8,919 |
| the same | buffered | −0.152 | −0.100 | 19 of 19 (−0.122 to −0.079) | 8.21% → 8.07% | 9,698 → 8,974 |
| Whole network, hub and street | plain | −0.123 | −0.078 | 19 of 19 | 8.41% → 8.40% | 19,279 → 17,415 |

Connections with predicted times on the test days: 5.96 M (slow scope), 3.53 M (hub tier). Scheduled waits fall 0.2% to 0.4%.

With positioned times added (MIXED: positions read closer to the arrival, predictions to the departure; a larger set, 8.84 M and 5.27 M test connections), the test-day gain is −0.18 (slow, plain), −0.17 (slow, buffered), −0.16 (hub, plain) and −0.16 (hub, buffered), with misses at most 0.23 points lower. Not comparable to the rows above.

**Controls.** Twenty sets of random allowed moves make waits worse: +0.05 to +0.14 min on the test days. The other controls change only what the search sees on the tune days; every one is scored on the same real test days (slow scope, plain objective, predicted times):

| Tune-day delays the search saw | Test | Missed, test | Stranded, test | Scheduled, test | Trips moved |
|---|---|---|---|---|---|
| Real | −0.108 | 6.44% → 6.46% | 19,278 → 17,466 | −0.42% | 1,117 |
| Swapped at random between trips of a route and direction | −0.073 | 6.44% → 6.48% | 19,278 → 18,058 | −0.36% | 806 |
| Each route's mean delay removed (per route, direction and period of the day) | −0.086 | 6.44% → 6.50% | 19,278 → 18,250 | −0.45% | 1,103 |
| The same, per stop as well | −0.087 | 6.44% → 6.50% | 19,278 → 18,594 | −0.53% | 1,035 |
| None: every vehicle on time (the timetable alone) | −0.108 | 6.44% → 6.98% | 19,278 → 19,699 | −1.99% | 2,505 |

Periods by trip start: before 9:00, 9:00 to 13:30, 13:30 to 16:00, 16:00 to 18:30, after 18:30. The mean delay removed is about 2.5 min (median group +152 s). The last row matching the first to the third decimal is a coincidence: per-day changes and riders reached differ, and both runs pass the exact rescore.

So the gain is not a route's typical lateness. A search that sees only the timetable finds all of it on unseen days: it lines up slow connections that the timetable itself leaves badly placed, and about a third of its scheduled gain (0.33 min) survives real delays. What the real delays add is in the side effects: the same average with half the moves, half a point fewer missed connections and 2,200 fewer stranded riders. This corrects the reading in 0.5.0, which took the shuffled control as a sign of a running-time correction. Running times are tested on their own next.

Broken down by hub: [Minneapolis, per hub](hubs-minneapolis.md). The single-trip gain is spread thinly over most hubs; one hub saves a minute.

**Reading.** For Minneapolis on these dates, single-trip moves of up to 3 minutes, with no vehicle limits, gain at most 0.11 minutes per connection on days the search had not seen (0.18 with positions mixed in), and cut missed connections by at most 0.14 points. That is below the bar (0.25 min, or 1 point fewer misses). Stranded riders fall in every run on real delays, and rise when the search sees the timetable alone. The vehicle rule was not added, and Boston and New York were not run.
