# Where the wait goes

Riders who transfer in Minneapolis wait about 11.6 minutes. This page splits those minutes by cause, then measures how much of them any change of timing could remove. It is a measurement: **nothing here is a timetable**.

**Every rider number is an estimate:** Fall 2024 stop counts and a 2022 on-board survey laid over the autumn 2026 timetable ([how](holding.md#counting-riders)). None is measured. Times are `predicted`, the live feed's last prediction before the stop. Test days: 19 Mondays to Thursdays, 2 November to 3 December 2026 without Thanksgiving.

## The four parts

For every kind of connection (stop, route and direction arriving, route and direction leaving, period of the day):

- **Floor.** The walk and margin before the rider is ready. Nothing removes it.
- **Headway.** The scheduled wait left when this pair alone is timed as well as it can be: the departing route slides by the one offset, in whole minutes, that makes this pair's wait smallest, and everything else stays. It is there because of how often the two routes run.
- **Timing.** The scheduled wait as it stands, less that. The most any offset could win for this pair if no other pair existed.
- **Delay.** Actual wait less scheduled wait.

The wait on ROTR's other pages starts when the rider is ready, so the floor comes on top of the 11.6 minutes. The other three add up to it.

Minutes per transfer, test days, connections with predicted times:

| | Floor | Headway | Timing | Delay | Wait (headway + timing + delay) | Arrival to departure |
|---|---|---|---|---|---|---|
| Per estimated rider, survey | 1.99 | **7.50** | 3.66 | 0.41 | 11.58 | 13.57 |
| Per estimated rider, flat | 1.94 | **7.39** | 3.67 | 0.40 | 11.46 | 13.40 |
| Per connection, all the same | 2.21 | 9.15 | 5.99 | 0.39 | 15.53 | 17.74 |

Every scheduled connection, with or without predicted times (no delay part):

| | Floor | Headway | Timing | Scheduled wait |
|---|---|---|---|---|
| Per estimated rider, survey | 1.97 | 6.77 | 3.64 | 10.41 |
| Per estimated rider, flat | 1.93 | 6.86 | 3.77 | 10.64 |
| Per connection | 2.19 | 8.57 | 6.02 | 14.58 |

**Two thirds of the wait is headway, a third is timing, and delay is almost nothing.** The timing part is a sum of 99,193 separate bests that cannot all happen at once; see [together](#how-much-of-the-timing-part-can-be-had-together).

## By how often the two routes run

Per estimated rider (survey), connections with predicted times. Frequent: a departure every 15 minutes or better.

| From, onto | Share of riders | Floor | Headway | Timing | Delay | Wait |
|---|---|---|---|---|---|---|
| Frequent, frequent | 52.3% | 2.02 | 4.52 | 2.17 | 0.53 | 7.22 |
| Frequent, infrequent | 24.4% | 1.99 | 15.68 | 4.92 | 0.25 | 20.85 |
| Infrequent, frequent | 15.1% | 2.01 | 3.57 | 3.58 | 0.36 | 7.51 |
| Infrequent, infrequent | 8.3% | 1.79 | 9.41 | 9.54 | 0.21 | 19.15 |

A quarter of riders go from a frequent route onto an infrequent one. They do 44% of the waiting and have half of the headway part.

| The two headways | Share of riders | Headway | Timing | Wait |
|---|---|---|---|---|
| Equal | 18.3% | 3.24 | 4.60 | 8.36 |
| One a multiple of the other | 24.2% | 13.04 | 5.95 | 19.20 |
| Neither | 57.5% | 6.52 | 2.37 | 9.35 |

Headways are the median gap in the period at the stop, in whole minutes. The flat estimate gives the same picture: frequent onto infrequent 32.1% of riders and a wait of 17.80.

## Check on paper

When both routes run at even gaps, the split can be worked out from the two gaps, the first rider's wait and the number of trips. 8,715 kinds of connection are like that on all 19 days (9.1% of estimated riders). **All 8,715 agree with the paper.**

The usual rule says an offset moves the average wait only within the greatest common divisor of the two gaps. That holds when the period covers whole cycles of the two (6,085 kinds: timing 8.46 min measured, 8.46 by the rule). In a period with only a few trips one offset can also dodge the worst gaps (2,630 kinds: 6.85 measured, 4.47 by the rule).

## Two examples to follow by hand

Tuesday 17 November 2026, 9:00 a.m. to 1:30 p.m., from the published timetable. The ten pairs with most estimated riders were recounted this way in every period, straight from the published files with separate code: all 50 agree.

**Route 64 onto the Green Line, downtown Saint Paul** (6th St & Cedar St to Central Station). Nothing to win.

- The 64 arrives every 15 min: 9:07, 9:22, 9:37, 9:52. Walk and margin 2:52, so riders are ready at 9:09:52, 9:24:52, 9:39:52, 9:54:52.
- The train leaves every 12 min: 9:13, 9:25, 9:49, 10:01.
- Waits: 3:08, 0:08, 9:08, 6:08, then the same again. They lie 3 minutes apart, the greatest common divisor of 15 and 12.
- Average over the period's 18 buses 4.30 min. The best offset is none at all. Headway 4.30, timing 0.

**Green Line onto the Blue Line, Nicollet Mall Station.** Everything to win, one way.

- The Green Line arrives every 12 min: 9:07, 9:19, 9:31. Margin 1:30, so riders are ready at 9:08:30.
- The Blue Line leaves every 12 min: 9:15, 9:27, 9:39. Every rider waits 6:30.
- Six minutes earlier, every rider would wait 0:30. Headway 0.50, timing 6.00.
- Riders changing the other way, Blue to Green at the same station, wait 2:30 now and would wait 8:30. **The two ways always add up to 9 minutes** (or 21): 12 minutes less two margins of 1:30. An offset only moves the wait from one group to the other.

## How much of the timing part can be had together

The 3.7 minutes of timing are separate bests. Moving one route changes every pair it is in, so they cannot all happen. This measures what survives. **No row is a valid timetable:** no vehicle limits, and none of the rules the ROTR search keeps (no route worse on most days, no last connection lost). Rail may move too. Offsets are whole minutes; how many trips each route runs does not change.

Scheduled wait saved per estimated rider, tune days' timetable (31 Mondays to Thursdays, 8 September to 29 October 2026), minutes:

| Best offset for | Survey | Flat | Both added | Valid timetable |
|---|---|---|---|---|
| Every kind of connection alone (offsets up to 30 min) | 4.08 | 4.24 | 4.16 | no |
| Two routes and directions at one place, riders both ways | 3.61 | 3.59 | 3.57 | no |
| Two routes and directions, every place they meet | 3.33 | 2.95 | 3.06 | no |
| Two routes at one place, all directions with one offset | 2.66 | 2.80 | 2.69 | no |
| One route, direction and period, every other route still, added up | 1.59 | 1.22 | 1.19 | no |
| **Everything together** | **1.18** | **0.98** | **0.95** | no |
| Everything together, offsets up to 30 min | 1.42 | 1.25 | 1.17 | no |

- Riders going the other way between the same two directions cost little: 4.1 falls to 3.6. Most have few riders coming back at the same stop.
- Meeting many routes costs most: 3.1 to 3.3 falls to about 1.
- "Added up" counts a meeting from both sides, so it can exceed the joint result.
- In the rows "added up" and "everything together" no offset is over half the route's own headway, unless the row says up to 30 min. That reaches every way two regular routes can meet.
- The joint search moves one route, direction and period at a time until nothing improves. It is not proven the best. The main searches ran from 8 to 16 starts, which end within about 0.1 min of each other (0.2 with one offset all day). On real delays, "up to 30 min" ran twice, from the best timetable offsets (shown) and from the first row's, which ended at 0.32 and 0.25: the start matters there. "Rail stays put" ran once.

**On unseen days, actual waits.** Offsets chosen on the tune days, scored on the 19 test days with the calculator. Change in wait per estimated rider, minutes. The rider bar asks for 0.25 less under both estimates, with no more riders stranded.

| Offsets chosen on | Weighted by | Survey | Flat | Missed, survey | Stranded a day, survey / flat | Valid timetable |
|---|---|---|---|---|---|---|
| Real delays | both | **−0.29** | **−0.23** | 11.1% → 10.9% | 10 → 6 / 15 → 9 | no |
| Real delays | survey | −0.40 | −0.04 | 11.1% → 11.2% | 10 → 6 / 11 → 10 | no |
| Real delays | flat | −0.12 | −0.27 | 11.1% → 10.8% | 9 → 8 / 15 → 8 | no |
| Real delays, offsets up to 30 min | both | −0.57 | −0.53 | 11.0% → 11.4% | 11 → 5 / 15 → 7 | no |
| The same, day not shortened | both | **−0.23** | **−0.16** | 11.0% → 10.9% | 11 → 5 / 15 → 7 | no |
| First row, day not shortened | both | **−0.22** | **−0.16** | 11.1% → 10.7% | 10 → 6 / 15 → 9 | no |
| Only the shortening, nothing lined up | both | −0.26 | −0.25 | 11.0% → 11.3% | 11 → 13 / 15 → 16 | no |
| Real delays, rail stays put | both | −0.28 | −0.19 | 11.1% → 11.0% | 10 → 7 / 15 → 9 | no |
| Real delays, one offset per route and direction all day | both | **−0.12** | **−0.07** | 11.0% → 11.2% | 11 → 7 / 15 → 10 | no |
| Timetable | both | −0.22 | −0.16 | 11.1% → 13.2% | 11 → 15 / 13 → 22 | no |
| Timetable | survey | −0.29 | +0.03 | 11.1% → 13.2% | 10 → 15 / 12 → 12 | no |
| Timetable | flat | −0.10 | −0.18 | 11.1% → 12.1% | 10 → 10 / 15 → 17 | no |
| Timetable, offsets up to 30 min | both | −0.46 | −0.39 | 11.0% → 13.4% | 11 → 14 / 15 → 12 | no |
| Timetable, rail stays put | both | −0.23 | −0.17 | 11.1% → 12.9% | 11 → 16 / 15 → 22 | no |
| Timetable, one offset per route and direction all day | both | −0.13 | +0.03 | 11.0% → 12.5% | 11 → 13 / 15 → 11 | no |

**No set of offsets that keeps the headways reached the bar, even with no vehicle limits.** The set that reaches it under both estimates on real delays also shortens the day:

- Offsets that differ by period change the gap where one period meets the next. The search uses that: early trips later, late trips earlier. In the row with 0.57 and 0.53 the last period ends up about 31 minutes closer to the first, on average over routes; in the first row about 6.
- Shifting all routes alike by those period averages lines nothing up, and still saves 0.26 and 0.25. That is service pushed together, not better timing.
- Taking the averages back out leaves every meeting within a period as it was. **What is left is 0.23 and 0.16**, and 0.22 and 0.16 for the first row. These sets were not searched again under that limit, so a better one may exist.
- **One offset per route and direction all day keeps every headway exactly: 0.12 and 0.07.** Here the limit is 30 min.

The best earlier ceiling was 0.056 (single trips up to 3 min).

- **A valid timetable has to give some of this up**, to vehicles and to the rules above. How much is not measured.
- **It depends on who transfers where.** Weighted by one estimate alone and real delays, the ceiling passes on that one and gains 0.04 to 0.12 on the other.
- **The timetable alone misleads.** It promises about 1 minute, and less than a quarter of that arrives. It lines buses up with no slack, and 1 to 2 points more riders miss their connection.
- **It only serves riders it can see.** 44% of estimated riders are on connections without predicted times. The first row's offsets leave those riders' scheduled wait about where it was (scheduled wait falls 0.38 min for the riders scored, 0.20 over all of them). Counting everyone, the gain would be smaller.
- **Missing buses.** After the offsets, 1.2% of riders have a connection that can no longer be measured, because the log lacks a bus they might have caught. They are left out before and after. If they are counted as waiting for the next bus the log does have, which is too long, the first row is −0.20 and −0.15.
- **Riders who do not transfer** are assumed not to mind. That is an assumption.

**The row with 0.46 and 0.39 is not a pass either.** Its last period is about 25 minutes closer to the first. More riders miss their connection, and more are stranded under the survey estimate.

**Cross-checks.** With one offset per whole route, buses only, up to 15 min and real delays, each route's best alone adds up to 0.08 min a rider on the tune days; [the earlier page](retiming-riders.md#why-the-valid-timetable-barely-moves) found about 0.06 with vehicles pushing routes along. The published `rotr-opt trips` scorer, given one set of bus offsets from here, gives the same waits to the third decimal when the riders above are counted its way.

## What each lever was aimed at

| Lever tested so far | Part it can touch | Size of that part, survey |
|---|---|---|
| Single trips by up to 3 min; one offset per route | Timing | 3.66 min, about 1 of it together on paper |
| Holding buses for late riders | Delay | 0.41 min |
| None | Headway | 7.50 min |

## If it is counted differently

Survey estimate, connections with predicted times, minutes:

| | Headway | Timing | Delay | Wait |
|---|---|---|---|---|
| As above | 7.50 | 3.66 | 0.41 | 11.58 |
| Offsets of 10 seconds, not whole minutes | 7.11 | 4.05 | 0.41 | 11.58 |
| Offsets up to 30 min whatever the headway | 7.06 | 4.10 | 0.41 | 11.58 |
| Only the period's own departures slide | 7.71 | 3.45 | 0.41 | 11.58 |
| Waits over 3 hours counted in full, not as stranded | 7.50 | 3.66 | 0.49 | 11.65 |

- Offsets go up to half the departing route's headway, a whole cycle for a regular route.
- A connection with a scheduled wait over 60 minutes is not a connection here, so the longest waits are missing from every part.
- 56% of the riders estimated for the test days are on connections with predicted times.

## Three cities

The same split per connection, every connection the same, because rider estimates exist only for Minneapolis. Twelve weekdays: 2 to 5, 16 to 19, 23 to 25 and 30 November 2026. Connections with actual times, minutes:

| | Times | Floor | Headway | Timing | Delay | Wait | Scheduled wait, every connection: headway + timing |
|---|---|---|---|---|---|---|---|
| Minneapolis | predicted | 2.20 | 9.13 | 5.98 | 0.39 | 15.50 | 8.57 + 6.02 |
| Boston | measured | 1.92 | 9.94 | 2.84 | 0.86 | 13.64 | 9.54 + 3.11 |
| New York | predicted | 2.30 | 7.54 | 2.28 | 1.12 | 10.94 | 6.75 + 1.99 |

**The cities are not like for like.** Boston's times are recorded and only 38% of its connections have them, mostly at stations; the other two come from live feeds. Boston and New York mark stations, Minneapolis does not. The walks come from different sources. The timing part is each pair alone in every city, and was not searched jointly in Boston or New York.

Headway is the largest part in all three. The paper check holds in all three.

## Not tested

- A search by period that is not allowed to shorten the day.
- A valid timetable with offsets by period: vehicles, no route worse on most days, no last connection lost.
- How often the routes run. The headway part is measured, not what changing it would cost.
- A joint search for Boston or New York, or any other season.

## Run it again

```
go run ./bench/waitsplit -gtfs FEED... -days DATES LOGS > kinds.tsv
python3 bench/waitsplit.py kinds.tsv RIDERS.tsv
go run ./bench/waitjoint -gtfs FEED... -tune DATES -test DATES -riders RIDERS.tsv \
   -weight both -half-headway -actual -offsets OFFSETS.tsv LOGS
```

`-actual` chooses on real delays, `-all-day` keeps one offset per route and direction, `-bus-only` leaves rail where it is. `RIDERS.tsv` comes from `bench/connriders.py`.

Data from Metro Transit, a service of the Metropolitan Council (see [Minneapolis](minneapolis.md#data-and-terms)); Metro Transit does not endorse ROTR. Boston data comes from the MBTA and MassDOT under their own terms. The New York data was obtained from the MTA. The MTA does not endorse ROTR and makes no claim about the accuracy of the data or of anything derived from it here.
