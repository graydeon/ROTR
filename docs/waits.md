# Waits at transfers

`rotr-wait` (Go) reads the timetables and the event logs and reports minutes waited at transfers. Build it with Go 1.27 or later:

```
go build ./cmd/rotr-wait
rotr-wait -gtfs 20261027.zip -gtfs 20261102.zip ... events-2026-11.tsv.gz subway-2026-11.tsv.gz
```

Give every timetable in force during the period (for stops and `transfers.txt`). Scheduled and actual times come from the logs. November 2026 takes 20 seconds.

**Which stop pairs are transfers**, in tiers reported apart:

1. Station transfers: stops under one parent station, and stop pairs in `transfers.txt` (not type 3). A row that names a station holds for every stop of the station, unless a row naming the stop itself says otherwise.
2. Hub transfers, only in a timetable that marks no stations (no parent station holds stops of two or more routes). A hub stop is a rail stop, a stop within 150 m of one, or a timing point (`stop_times.timepoint` = 1) with timing points of two or more routes within 150 m. Hub stops within 150 m of each other are linked. Boston's timetable marks stations, so it has none; Minneapolis has 726 hub stops, New York's bus timetable 2,154 (by timing points alone: the subway is a separate timetable).
3. Street transfers: stops of different routes within 250 m, reduced by a corridor rule. For each pair of route patterns (the longest trip of each route and direction that day), the stops of one with a stop of the other nearby form runs. A run of three or more stops keeps its first and last stop; a run of one or two keeps its closest pair. Pairs the station or hub tier already links are left to it. A pair that `transfers.txt` marks as not possible (type 3) is no transfer in any tier. Most Boston bus times on the street are estimated between timing stops, so this tier is the weaker one.

Same-route pairs are not transfers; two branches (`Green-B`, `Green-D`) are different routes.

**The wait at one connection.** A connection is a scheduled arrival of one route, paired with each other route and direction leaving a linked stop. Ready time = arrival + the timetable's `min_walk_time` + 30 s slack. Without `min_walk_time`, arrival + `min_transfer_time` (no slack: MBTA's `min_transfer_time` is `min_walk_time` plus its own buffer, on every row that has both). Without either, arrival + the distance at 1.2 m/s (at least 60 s) + 30 s. The wait is the next departure at or after ready time, minus ready time. It is computed from scheduled times and again from actual times for the same connection.

- Bus history at mid-route stops records a departure only; it is used as the arrival. This errs toward more missed connections.
- A vehicle at its trip's first stop is not arriving; at its last stop it is not leaving. For a vehicle with no timetable trip, that is the last stop recorded of it, if timetable trips of its route and direction end there.
- Actual departures include trains with no timetable trip (`ADDED-`): they are real trains.
- A connection is measured only if the feeding vehicle was observed, and if every scheduled departure of the other route at that stop, from 30 minutes before the promised one up to the vehicle caught, was observed. Otherwise the rider might have caught a vehicle the log does not show, so the connection is counted as not measured. No result uses a line marked `missing`.
- Missed: the promised vehicle left before the rider was ready, so the rider ends up on a later one.
- Stranded: no later vehicle that service day. Counted apart, not averaged in.
- A scheduled wait over 60 minutes is not counted as a connection (it is a route that is not running yet, or a peak-only route at midday).
- Results that touch an estimated time (of the feeding, the promised or the caught vehicle) are kept apart from fully measured ones. Every connection counts the same; there is no ridership weighting.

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
