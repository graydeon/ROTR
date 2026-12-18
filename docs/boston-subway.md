# Boston subway history to the event log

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
