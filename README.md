# rotr

Route Offset Transfer Retimer.

Takes a transit network's published timetable and its recorded delays, slides whole routes a few minutes earlier or later, and cuts the time riders wait at transfers. No vehicles are added and no frequencies change.

Status: reads Boston's bus and subway history into a common event log. The wait calculator is in progress; the optimizer comes later.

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
```

Runs on one real day of one route (Silver Line SL3, 2026-11-12) and checks that times keep increasing past midnight, that every matched line has the scheduled time Boston recorded for that trip and stop, that an unobserved trip still appears, and that a made-up trip is flagged rather than matched.

The subway test does the same on the Blue Line, 2026-11-04, and also checks every arrival and departure against the Parquet file and that each ADDED row is either written unmatched or dropped as a repeat. It is skipped without pyarrow.

## Licence

MIT. Boston data comes from the MBTA and MassDOT under their own terms.
