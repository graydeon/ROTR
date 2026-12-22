# Retiming by riders, Minneapolis

Every earlier search counted all connections the same. This one counts each connection by the riders estimated to use it, and scores in riders too. **It does not pass.** The valid timetable changes almost nothing, and the ceiling reaches less than a quarter of the bar.

**Every rider number here is an estimate:** Fall 2024 stop counts and a 2022 on-board survey laid over the autumn 2026 timetable ([how](holding.md#counting-riders)). None is measured. Times are `predicted`, the live feed's last prediction before the stop.

Tuned on 31 Monday-to-Thursday days, 8 September to 29 October 2026. Scored on 19 the search had not seen, 2 November to 3 December without Thanksgiving. Hub and street transfers, every route. 56% of the transferring riders estimated for the test days are on connections with predicted times; only those are scored.

**The rider bar**, set beforehand: on the unseen days, estimated transferring riders wait 0.25 min less each, or miss 1 point fewer of their connections; at least half the tune-day gain is kept; no more riders are stranded; and it holds under both rider estimates.

## Result

Change in transfer wait per estimated rider, minutes. "Survey" and "flat" are the two rider estimates used for the score.

| Search, weighted by the survey estimate | Tune, survey | Test, survey | Test, flat | Missed, test, survey | Riders stranded a day | Rider transfer wait | Rider-hours a day | Test days better | Moved | Per connection, equal weights | Rider bar |
|---|---|---|---|---|---|---|---|---|---|---|---|
| **One offset per route, vehicle blocks kept (valid)**, real delays | −0.002 | **−0.001** | −0.002 | 10.97% → 10.97% | 11.7 → 11.7 | −0.0% | +0.3 | 14 of 19 | 1 of 123 routes | −0.000 | no |
| The same, timetable only | −0.016 | −0.002 | +0.001 | → 10.98% | → 11.7 | −0.0% | +0.4 | 10 of 19 | 3 of 123 | +0.000 | no |
| *Ceiling:* single trips ±3 min, no vehicle limits, real delays | −0.145 | −0.056 | −0.013 | → 11.01% | → 11.5 | −0.5% | +14.3 | 19 of 19 | 835 of 7,994 trips | −0.007 | no |
| *Ceiling:* the same, timetable only | −0.889 | −0.023 | +0.023 | → 12.80% | → 12.9 | −0.2% | +4.8 | 17 of 19 | 2,181 of 7,994 | +0.020 | no |

The ceiling rows are **not valid timetables**. Riders waited 11.58 min on average before (survey), 11.46 (flat). Rider-hours are over the scored connections only. No connection bar is met either.

**Riders who do not transfer** are assumed not to mind a trip moving by up to 3 minutes (up to 15 for a whole route). That is an assumption, not a finding.

## Controls

All scored with the real estimates, on the test days, searched on real delays unless noted.

| Search | Trips: tune, survey | Trips: test, survey | Trips: test, flat | Routes: test, survey | Routes: test, flat |
|---|---|---|---|---|---|
| Weighted by riders (survey) | −0.145 | −0.056 | −0.013 | −0.001 | −0.002 |
| Weighted by riders (flat) | −0.061 | −0.007 | −0.057 | not run | not run |
| Every connection the same | −0.044 | −0.000 | −0.026 | −0.001 | −0.002 |
| Every connection the same, timetable only | −0.254 | +0.013 | −0.022 | +0.003 | +0.007 |
| Weights shuffled between pairs (3 draws; routes 1) | +0.023 to +0.067 | +0.018 to +0.053 | +0.015 to +0.020 | +0.003 | +0.010 |
| Weights × 0.7 to 1.3 at random (3 draws; routes 1) | −0.143 to −0.146 | −0.054 to −0.059 | −0.014 | −0.001 | −0.002 |
| Random allowed moves, 20 draws, median | +0.139 | +0.120 | +0.103 | +0.172 | +0.139 |

- For single trips the weights do real work: they beat equal weights, survive noise, and shuffled weights make riders worse off.
- What they find depends on the estimate. A search on one estimate gains about 0.06 on that one and 0.01 on the other.
- For routes the controls say little, because the search hardly moves anything.

## Why the valid timetable barely moves

Each route was tried alone at every offset within ±15 min, with the routes its vehicles push along (3,690 moves), on the tune days' real delays:

- 3,408 do not lower rider wait at all.
- 282 do. All but 2 of them break a rule: worse on more than a third of the tune days, more connections stranded, or last connections of the day lost.
- Both allowed moves are route 323, by 1 or 2 minutes earlier.
- Adding up each route's best single move **with all of those rules ignored** comes to 703 rider-minutes a tune day, about 0.06 min per rider. Routes moved together could do better or worse than that sum; that was not searched without the rules.

So the rules hold the search down, but they are not hiding a gain near the bar in single route moves.

## Is the concentration real?

The search rests on riders using few connections. By the survey estimate half of transferring riders are on 244 of 33,524 stop and route pairs, 2.3% of connections. The flat estimate gives 355 pairs, 3.9%.

- **Without placing riders on stops:** half the survey's weighted transfers are on 111 of 991 route pairs, 7% of connections. Part of that is chance: pairs picked on half the records carry 43% of the other half's transfers, not 50%.
- **By name:** 29 of the top 30 pairs have a rail or rapid bus line on one side, under both estimates (46th St Station, Lake St / Midtown, Brooklyn Center Transit Center, Nicollet Mall). But the two estimates share only 328 of their top 824 pairs, and 11 of their top 30.
- **By place:** 89% of surveyed transferring riders got off within 400 m of a stop where the model joins their two routes.

So riders are concentrated, but which pairs carry them is known only roughly.

**Time of day.** The survey's boarding times give each period's share of transferring riders, one set for feeders on rail and rapid bus, one for local bus (244 records or more in each period). Each pair keeps its riders a day; its connections carry more or fewer by period. Rail and rapid bus connections carry 1.3 times the average from 13:30 to 18:30, local ones 0.65 after 18:30. Without time of day the results are the same (ceiling −0.058, valid −0.001).

## Earlier results, counted in riders

| Result, test days | Survey | Flat |
|---|---|---|
| Single trips, whole network, real delays (no vehicle limits) | −0.001 | −0.027 |
| Single trips, onto routes every 15+ min, real delays / timetable only | +0.000 / +0.025 | −0.017 / −0.011 |
| Single trips, hub guard, real delays / timetable only | +0.001 / +0.024 | −0.015 / +0.003 |
| One offset per route, hub guard, real delays / timetable only (valid) | +0.001 / +0.000 | +0.000 / +0.001 |
| One offset per route, 0.4.0 (valid; 13 unseen days) | +0.050 | +0.048 |

## Who gains and loses, ceiling

Per hub, real delays, survey estimate. Not a valid timetable.

| Hub (first stop) | Riders scored a day | Wait before → after | Rider-hours a day | Days better | Weeks better |
|---|---|---|---|---|---|
| 5th St & Minnesota St (downtown Saint Paul) | 1,444 | 9.91 → 9.76 | +3.5 | 19/19 | 5/5 |
| Bass Lake Rd & Northway Dr (Brooklyn Center Transit Center) | 432 | 13.43 → 13.07 | +2.6 | 15/19 | 5/5 |
| 4th St N & Hennepin Ave (downtown Minneapolis) | 3,918 | 12.07 → 12.04 | +2.1 | 19/19 | 5/5 |
| Lagoon & Hennepin Station | 519 | 7.54 → 7.46 | +0.7 | 17/19 | 5/5 |
| Mall of America Station | 166 | 14.54 → 14.34 | +0.6 | 18/19 | 5/5 |
| Louisiana Transit Center | 8 | 19.50 → 21.39 | −0.3 | 3/18 | 0/5 |
| I-35W & 98th Street Station | 101 | 7.83 → 8.01 | −0.3 | 5/19 | 1/5 |
| Franklin Ave E & Chicago Ave | 224 | 27.95 → 28.05 | −0.4 | 4/17 | 1/5 |

Hubs that gain save 16.7 rider-hours a day, hubs that lose cost 2.5. Without the ten pairs that gain most, the ceiling is −0.039 (survey) and −0.002 (flat). Those ten were recounted straight from the event log on three test days, outside the tool with an assumed walk: nine of the ten fall at most of the walks tried; the tenth (E Line to B Line at Uptown) falls at two of four. The wait levels differ, because the recount keeps connections the tool drops for missing times.

## Corrections made on the way

- **An 18-hour wait.** An actual wait was counted however long it was. Route 7 in one direction has trips at 5:00, 6:00 and 24:10 at one downtown stop, so missing the 6:00 counted as 18 hours, and about five riders a day made most of one result. Here a wait over 3 hours counts as stranded (`-long-wait 180`), which the search already charges as 180 min. Every wait counted in full, the ceiling is still −0.056 and the valid timetable −0.001 (survey). The per-connection results on the other pages count waits in full.
- **The flat estimate** put up to 13 riders on one connection from a train where about 3 transferring riders get off. It now shares out each trip's alightings. The holding rules chosen on riders were rescored with it: still undecided.

## Positioned times beside it

With times from vehicle positions added (MIXED, a larger set, not comparable to the rows above): ceiling −0.094 (survey) and −0.035 (flat), searched again on that set; valid timetable, same moves, −0.001 and −0.002.

## Not tested

Valid timetables with offsets by time of day for routes (measured later as a ceiling with no vehicle limits: [where the wait goes](where-the-wait-goes.md#how-much-of-the-timing-part-can-be-had-together)), single trips within vehicle blocks, two routes moved together except where vehicles tie them, a search without the stranding and last-connection rules, moves of more than 3 minutes for single trips, other seasons, other cities. A better count of who transfers where could change which pairs matter.

```
rotr-opt hold ... -conn-keys KEYS.tsv LOG.tsv.gz
python3 bench/connriders.py KEYS.tsv COUNTS.jsonl SURVEY.csv FEED_DIR RIDERS.tsv
rotr-opt trips ... -riders RIDERS.tsv -rider-weight riders_survey -long-wait 180 -by-kind OUT.kinds.gz LOGS
python3 bench/riderbar.py RIDERS.tsv OUT.kinds.gz [--drop 10] [--pairs] [--places]
python3 bench/riderweights.py RIDERS.tsv CONTROLS.tsv        # shuffled and noisy weights
rotr-opt trips ... -singles MOVES.tsv LOGS                    # every move alone, and the rules it breaks
```

Data from Metro Transit, a service of the Metropolitan Council (see [Minneapolis](minneapolis.md#data-and-terms)); Metro Transit does not endorse ROTR.
