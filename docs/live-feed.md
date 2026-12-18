# Live feeds to the event log

Most cities publish no record of when vehicles really arrived, only a live feed of predictions and positions (GTFS-realtime). `rotr feed` turns an agency's archived live feed into the same event log the Boston adapters write.

```
pip install "rotr[subway]"        # needs pyarrow
rotr feed nyc-subway 2026-11-16..2026-11-22 -o nyc-subway.tsv.gz
rotr feed nyc-bus 2026-11-18 -o nyc-bus.tsv.gz
rotr feed minneapolis 2026-11-18 --positions -o msp.tsv.gz
```

Agencies so far: `nyc-subway`, `nyc-bus`, `minneapolis`. Adding one is a few lines of settings in `rotr/feed.py` (feed name in the archive, timetable address, time zone).

## Where the data comes from

[gtfsrt.io](https://gtfsrt.io) (Jarvus Innovations) archives the live feeds of about two dozen US agencies as one Parquet file per feed and day, and keeps every version of each agency's timetable it has seen. `rotr feed` downloads what a day needs into the cache (`--cache`): the files of that date and the next in UTC, and the timetable in force (the last version retrieved on or before the day). A day of New York bus is about 1.3 GB.

Only the archive's data is used, not its code. Each agency's data stays under its own terms: New York's is obtained from the MTA, which makes no claim about its accuracy; Minneapolis's timetable is public domain (see [Minneapolis](https://github.com/graydeon/rotr/blob/main/docs/minneapolis.md)), and its live feed states no terms.

## How a time is worked out

The feed lists, for each trip, its upcoming stops with a predicted time, refreshed every 15 to 30 seconds. A stop leaves the list once the vehicle has passed it. The adapter keeps, for each trip and stop, the last prediction before it left the list.

- That time counts only if it was due: no more than 60 seconds after the stop was last seen. A stop that leaves while still predicted further ahead was skipped, or the trip was cut short.
- A stop the feed marks skipped or no data, and every stop of a trip it marks canceled, gets no time.
- A first stop whose time equals the timetable's to the second gets no time: the feed repeats the scheduled departure until the vehicle leaves.

These lines are marked `predicted` in the log, never `measured`. They are an inference from predictions, not a recorded arrival. `rotr-wait` and `rotr-opt` say which kind they read.

**Vehicle positions** (`--positions`). Many stops have no prediction (Minneapolis marks about a fifth of its stops "no data"). With `--positions`, a visit with no predicted time gets the time of the first vehicle position within 50 m of the stop the vehicle reports. Not at a trip's first stop (the vehicle waits there before it leaves), and not at a stop the trip visits twice. These lines are marked `positioned`, a third kind. `rotr-wait` and `rotr-opt` read them as missing unless given `-positions`, and then say the result is MIXED.

Where both exist, Minneapolis, 16 to 20 November 2026, 762,465 visits: the predicted time is later than the position time by a median of 16 s (p10 0 s, p90 61 s); 72.6% are within 30 s, 89.9% within 60 s, 96.4% within 2 minutes. A position time is closer to the arrival, a predicted time to the departure. On 18 November positions fill 48,242 of 97,438 visits that had no predicted time (72.0% to 85.9% of all visits).

Every timetable trip running that day gets a line at each of its stops, observed or not. A realtime trip that matches no timetable trip is written with an empty `trip` and no scheduled time.

## What it prints

```
service days        1  (2026-11-18 to 2026-11-18, 1 timetables)
feed rows read      178146306  (3493 snapshots; 0 day files missing)
realtime trips      54422
  matched           53976  (99.2%)
  not in the timetable          446
timetable trips     55159
  observed          53976
  no observation    1183
stops in the feed   1667610
  reached           1506500
  never due         161110  (last prediction more than 60 s after it left the feed)
  first stop equal to the timetable  5761  (written missing: the feed repeats the schedule there)
lines written       1745316  (predicted 1500739, missing 244577; 1070 without a trip)
  median arrival minus schedule  +121 s
```

(New York bus, 18 November 2026; some lines left out.)
