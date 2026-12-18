# Boston bus history to the event log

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
