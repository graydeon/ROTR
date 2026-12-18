# rotr

Route Offset Transfer Retimer.

Takes a transit network's published timetable and its recorded delays, slides whole routes a few minutes earlier or later, and cuts the time riders wait at transfers. No vehicles are added and no frequencies change.

Status: reads Boston's bus and subway history into a common event log, measures how long riders wait at transfers, and retimes bus routes within vehicle limits. First result, Boston, November 2026: one offset per route removes 0.2% of scheduled transfer waiting, and about half a second per connection against real delays. See [Retiming](#retiming).

## Roadmap

The question rotr is built to answer: how much transfer waiting can be removed without adding vehicles, and how sure can we be?

Done:

- Boston bus and subway history to a common event log.
- Scheduled and actual waits at transfers, for the whole network.
- Optimizer within vehicle limits, with random, greedy and exact comparisons and days it has not seen (see Retiming).

Next:

1. **Find where a gain could exist, before building for it.** With no vehicle limits at all, one offset per route gains about 1% on paper and about a second per connection against real delays. So the limit is not the vehicles. For each idea below, first measure the most it could gain with every limit removed, and build only what clears that bar.
2. **An offset per time of day.** One offset for the whole day cannot line up a route that runs every 10 minutes at rush hour and every 30 at night.
3. **Rider weights.** Count busy connections more than empty ones, from published ridership.
4. **Outside judge.** Plan the same trips on the original and the retimed timetable with an independent trip planner.
5. **New York and Chicago.** Their data is predictions and positions, so arrival times have to be reconstructed first. The same question may have a different answer on a different network.

Vehicle re-assignment was planned as the next step. The no-limits run shows it cannot gain more than that run did, so it waits until one of the ideas above shows a gain worth protecting.

A small gain, shown to be near the limit, counts as a result. So far that is the result for Boston.

## Contents

- [Install](#install)
- [Boston bus history to the event log](#boston-bus-history-to-the-event-log)
- [Boston subway history to the event log](#boston-subway-history-to-the-event-log)
- [Waits at transfers](#waits-at-transfers)
- [Retiming](#retiming)
- [Event log](#event-log)
- [Test](#test)
- [Versions](#versions)

## Install

```
pip install rotr
```

Python 3.10 or later. No other dependencies. The subway adapter reads Parquet and needs pyarrow:

```
pip install "rotr[subway]"
```

## Boston bus history to the event log

Download a year of "MBTA Bus Arrival Departure Times" from the MBTA open data portal and unzip it. Then:

```
rotr boston MBTA-Bus-Arrival-Departure-Times_2026-11.csv -o events-2026-11.tsv.gz
```

For each service day it:

1. finds the timetable in force that day in MBTA's archive (`archived_feeds.txt`) and downloads it to `~/.cache/rotr` (change with `--cache`);
2. converts times to seconds since the start of the service day, so a bus at 00:15 after midnight is 87300;
3. matches each recorded trip as a whole to a timetable trip: same route and direction, first on the first timing stop and its scheduled time, then on how many timing stops agree within 60 seconds;
4. writes one line per timetable stop of every trip that ran that day, observed or not.

A recorded trip that does not fit exactly one timetable trip is written with an empty `trip` and counted. It is never assigned to a best guess.

Summary for November 2026 (printed to stderr; 3 minutes on one core):

```
service days        30  (2026-11-01 to 2026-11-30, 11 timetables)
rows processed      2450476
  bad time          0
  no trip id        56
  duplicates        53  (53 with conflicting times, time dropped)
  off the timetable trip  81921  (detour stops, written unmatched)
trips recorded      342183
  matched           341778  (99.9%)
  unmatched         405
    route not in the timetable        180
    no timetable trip within 60 s     2
    two timetable trips fit equally   220
    timetable trip already matched    3
timetable trips     345073  (on the recorded routes)
  observed          342066
  no observation    3007
lines written       10268329  (measured 2330554, estimated 7449049, missing 488726)
  earlier than the stop before  1363  (1363 between recorded times that already go backward)
```

What the unmatched lines are:

- Routes 191 to 194 are in the history but not in the timetable.
- Some trips run twice on identical schedules (two buses, one timetable trip each). Which bus was which cannot be told, so both are flagged.
- 3.3% of rows are at stop ids the timetable does not have (Silver Line airport stops, some detours). Those rows are kept, flagged, and their trip still matches.
- 1,363 lines have an actual time earlier than the stop before. All of them sit between two recorded times that already go backward in Boston's data (for example a departure at 18:23:35, then an arrival at the next timing stop at 18:20:35). The estimates between timing stops never reverse order on their own. These lines are kept as recorded.
- "No observation" means the history has no row for that trip. MBTA says its data is not complete for every stop or date, so this is not proof the trip did not run.

## Boston subway history to the event log

MBTA's LAMP project publishes one Parquet file per service day at `https://performancedata.mbta.com/lamp/subway-on-time-performance-v1/` (list in `index.csv`). Download the days you want, then:

```
rotr subway 2026-11-*-subway-on-time-performance-v1.parquet -o subway-2026-11.tsv.gz
```

Each row is a train at a stop: arrival (`stop_timestamp`, Unix time) and time stopped (`dwell_time_seconds`). The adapter:

1. converts times to seconds from the service day's zero (noon minus 12 hours, Boston time, so DST days are right);
2. writes a row against its timetable trip when its trip id is a timetable trip running that day, at the trip's stop in the same station (terminal track ids such as `Alewife-01` become the timetable's stop);
3. takes the departure as arrival plus dwell, or else the moment the train set off for the next stop;
4. writes rows of trips the realtime feed made up (`ADDED-...`) with an empty `trip`. LAMP attaches scheduled times to them, but they are not a real match (one Orange Line timetable trip was given to nine ADDED trips spread over a morning), so they are left out;
5. drops a flagged row when the same vehicle is already written at that station within 120 seconds under a timetable trip, and drops non-revenue trips.

Summary for November 2026 (90 seconds):

```
service days        30  (2026-11-01 to 2026-11-30, 11 timetables)
rows processed      1188728
  non-revenue       5709  (dropped)
  no arrival time   28181
  off the timetable trip  19281  (written unmatched)
trips recorded      125568
  matched           57605  (45.9%; 81.0% of revenue rows)
  unmatched         67963
    made up by the realtime feed (ADDED-)         67913
    timetable trip not running that day           8
    not in the timetable                          5
    route or direction differs from the timetable 37
  rows repeating a matched train  16309  (same vehicle and station within 120 s; dropped)
timetable trips     76339
  observed          57605
  no observation    18734
lines written       1476852  (measured 1139225, missing 337627; 227630 without a trip)
  LAMP's scheduled time equals the timetable's  939080 of 939080
  median arrival minus schedule  +63 s  (daily medians -18 to +234 s)
```

- Most ADDED trips are fragments (on 4 November, 1,333 of 1,686 have a single row). They are real trains, so their rows stay in the log as unmatched lines.
- On most days 74 to 88% of timetable stop visits are measured. On 1 November and from 7 to 15 November it is 50 to 59%: most Green Line trips those days carry ADDED ids.
- LAMP's dictionary says `parent_station` is a station name. In the files it is the station id (`place-pktrm`).

## Waits at transfers

`rotr-wait` (Go) reads the timetables and the event logs and reports minutes waited at transfers. Build it with Go 1.27 or later:

```
go build ./cmd/rotr-wait
rotr-wait -gtfs 20261027.zip -gtfs 20261102.zip ... events-2026-11.tsv.gz subway-2026-11.tsv.gz
```

Give every timetable in force during the period (for stops and `transfers.txt`). Scheduled and actual times come from the logs. November 2026 takes 20 seconds.

**Which stop pairs are transfers**, in two tiers reported apart:

1. Station transfers: stops under one parent station, and stop pairs in `transfers.txt` (not type 3).
2. Street transfers: stops of different routes within 250 m, reduced by a corridor rule. For each pair of route patterns (the longest trip of each route and direction that day), the stops of one with a stop of the other nearby form runs. A run of three or more stops keeps its first and last stop; a run of one or two keeps its closest pair. Most bus times on the street are estimated between timing stops, so this tier is the weaker one.

Same-route pairs are not transfers; two branches (`Green-B`, `Green-D`) are different routes.

**The wait at one connection.** A connection is a scheduled arrival of one route, paired with each other route and direction leaving a linked stop. Ready time = arrival + the timetable's `min_walk_time` + 30 s slack. Without `min_walk_time`, arrival + `min_transfer_time` (no slack: MBTA's `min_transfer_time` is `min_walk_time` plus its own buffer, on every row that has both). Without either, arrival + the distance at 1.2 m/s (at least 60 s) + 30 s. The wait is the next departure at or after ready time, minus ready time. It is computed from scheduled times and again from actual times for the same connection.

- Bus history at mid-route stops records a departure only; it is used as the arrival. This errs toward more missed connections.
- A vehicle at its trip's first stop is not arriving; at its last stop it is not leaving.
- Actual departures include trains with no timetable trip (`ADDED-`): they are real trains.
- A connection is measured only if the feeding vehicle was observed, and if every scheduled departure of the other route at that stop, from 30 minutes before the promised one up to the vehicle caught, was observed. Otherwise the rider might have caught a vehicle the log does not show, so the connection is counted as not measured. No result uses a line marked `missing`.
- Missed: the promised vehicle left before the rider was ready, so the rider ends up on a later one.
- Stranded: no later vehicle that service day. Counted apart, not averaged in.
- A scheduled wait over 60 minutes is not counted as a connection (it is a route that is not running yet, or a peak-only route at midday).
- Results that touch an estimated time are kept apart from fully measured ones. Every connection counts the same; there is no ridership weighting.

Settings: `-walk-speed`, `-walk-min`, `-slack`, `-radius`, `-max-wait`, `-frequent` (the gap that counts as every 15 minutes or more), `-min-station`.

Experiment: `-shift 23,32,9` also moves each listed route (both directions) later by 0 to its median gap, one minute at a time, and reports the scheduled station-transfer waits onto and off it at each offset. Only connections that exist at every offset are summed.

**November 2026, station transfers, measured** (minutes):

| | Connections | Scheduled | Actual | Difference | Missed | Stranded |
|---|---|---|---|---|---|---|
| All | 4,425,655 | 13.29 | 14.17 | +0.88 | 14.2% | 6,826 |
| Onto routes every 15 min or more | 2,822,512 | 18.14 (p90 38.50) | 19.02 (p90 40.13) | +0.88 | 8.7% | 6,210 |

Coverage: of 7,378,341 scheduled station connections, 60.1% are measured and 4.9% touch an estimated time. Not measured: 12.0% have an unobserved feeding vehicle, 17.9% a missing departure that might have come first. 5.2% are dropped by the 60-minute limit.

Street transfers, mostly estimated: 6,146,186 connections touching an estimated time, 15.31 scheduled, 16.39 actual (+1.08); 2,145,200 fully measured, 13.63 and 14.66 (+1.03). Of 11,011,896 scheduled street connections, 19.5% are measured.

Most waiting, station transfers (connection-hours in November): Nubian, Forest Hills, Malden Center, Sullivan Square, Ruggles, Wellington, Jackson Square, Quincy Center, Ashmont, Harvard.

Checks:

- For connections onto a route, the average scheduled wait should be half the gap between departures it falls in. Station tier: ratio 0.992 onto rail, 0.999 onto bus. In aggregate, no timed coordination shows up.
- `go test ./...` works one hour at Orient Heights by hand (Blue Line onto route 120, 10:00 to 11:00 on 4 November: 9 measured connections, 2 missed) and checks that a missing departure makes a connection unknown, not long.
- Same input, same output: two runs, and runs with the logs in either order, are identical to the byte.

The connections left out lean toward short waits: the measured set's average scheduled wait is 13.29 min, against 11.99 for every scheduled connection within the limit.

## Retiming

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

## Event log

Tab separated, one header line, one line per vehicle at a stop. `.gz` output is compressed.

| Field | |
|---|---|
| city | `boston` |
| service_date | The service day, not the calendar day. |
| route, direction | Timetable route id and direction id. |
| trip | Timetable trip id. Empty when the line could not be matched. |
| stop, position | Stop id and its `stop_sequence` in the trip. |
| sched_arrive, sched_depart | Seconds since the start of the service day. |
| actual_arrive, actual_depart | Same unit. Boston bus history records one time per timing stop: a departure, or an arrival at the last stop. The subway has both. |
| vehicle | Subway: LAMP's vehicle id. Bus: empty, not published. |
| quality | `measured` where recorded, `estimated` between two bus timing stops (delay interpolated by schedule), `missing` otherwise. |
| timetable_version | `feed_version` of the timetable the line was matched against. |
| agency_trip | The source's own trip id (bus `half_trip_id`, subway realtime `trip_id`), for tracing a line back. |

## Test

```
python -m unittest discover tests
go test ./...
```

The Go tests also check vehicle handoffs and how far routes may move, on a hand-made timetable; that the optimizer's route-pair tables give the same score as the retimed departure lists, on the Orient Heights hour; and that a move pushes linked routes by the least they must.

Runs on one real day of one route (Silver Line SL3, 2026-11-12) and checks that times keep increasing past midnight, that every matched line has the scheduled time Boston recorded for that trip and stop, that an unobserved trip still appears, and that a made-up trip is flagged rather than matched.

The subway test does the same on the Blue Line, 2026-11-04, and also checks every arrival and departure against the Parquet file and that each ADDED row is either written unmatched or dropped as a repeat. It is skipped without pyarrow.

## Versions

Version numbers are `0.MINOR.PATCH` until the event log format and the commands are frozen, which will be 1.0.0.

- **MINOR** goes up when rotr can do something it could not do before: a new command, a new city, a new kind of result. 0.1.0 was the Boston bus adapter, 0.2.0 the subway adapter and the wait calculator, 0.3.0 the optimizer.
- **PATCH** goes up for fixes and corrections to what already exists, including a corrected number in a published result.
- A change that breaks the event log format or a command's options is a MINOR bump before 1.0.0, and is called out in the release notes.

Pushing a tag `vX.Y.Z` publishes that version to PyPI.

## Licence

MIT. Boston data comes from the MBTA and MassDOT under their own terms.
