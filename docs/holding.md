# Holding, Minneapolis

Can buses waiting a little for late connecting riders cut transfer waits? This page tests it twice. First the ceiling, where every bus knows exactly when each feeder will arrive: **a ceiling is not a result.** Then a [learned rule](#learned-rule-test-days) that knows only the live feed's predictions at the moment the bus would leave. On unseen days the rule prevents enough missed connections to pass the [city bar](roadmap.md). It does not pass the hub bar.

**Then riders are counted, and it stops paying.** The bar counts connections. With [estimated riders](#counting-riders), every version that holds for connections in general costs the riders on the bus and at later stops 6 to 25 times the waiting it saves (5 to 20 times with waiting counted double), and loses across the whole sensitivity range. A small rule chosen on riders (about 50 pairs, mostly waiting for trains and rapid buses) comes out slightly ahead, within the range of doubt. The rider numbers are estimates from other years' counts and a survey. None of them is measured.

Data: Metro Transit's live feed (predicted times, see [Minneapolis](minneapolis.md)), 19 test days, Mon to Thu, 2 Nov to 3 Dec 2026, without Thanksgiving. Times are the feed's last prediction before each stop was passed, not recorded arrivals. Results with positioned times mixed in are given beside them, never in the headline.

## The rule

A bus about to leave holds for a late feeder if two things are true. The timetable promised that rider this departure. The rider is ready (arrival + walk + 30 s) within H seconds of when the bus would leave, counting any hold it already carries from earlier stops, so no single hold is longer than H. The hold carries rigidly to every later stop of the trip, with no recovery. Holds can cascade: a held bus arrives later and can make another bus wait. Rail never holds. `rotr-opt hold` runs it. The calculator rescores every connection of every tier on the test days, in both directions: riders onto held buses, and riders off them who now arrive later.

**First-order estimate.** A held bus is not slowed further by the extra riders it picks up. It does not bunch with the bus behind it, and its next trip is not delayed ([counted beside the results](#the-vehicles-next-trip), not in them). In every section down to [Counting riders](#counting-riders), **the cost to riders already on board is not counted**: connections are counted, not riders.

## Ceiling, test days

Protected: hub transfers (3.53 million connections with actual times over the 19 days).

| H | Wait change, protected | Missed, protected | Stranded | Wait change, all transfers | Holds a day | Trips held a day | Vehicle-minutes of hold a day | Holds over 60 s |
|---|---|---|---|---|---|---|---|---|
| 60 s | −0.39 min (15.60 → 15.21) | 8.2% → 6.3% | 9,698 → 7,512 | −0.20 | 3,318 | 2,246 | 1,693 | 0% |
| 120 s | −0.63 | 8.2% → 4.9% | → 5,583 | −0.32 | 5,274 | 3,080 | 5,206 | 48.5% |
| 180 s | −0.77 | 8.2% → 4.2% | → 4,269 | −0.39 | 6,531 | 3,561 | 9,364 | 63.3% |

Protected: connections onto routes every 15 min or less often, hub and street (5.96 million connections).

| H | Wait change, protected | Missed, protected | Stranded | Wait change, all transfers | Holds a day | Trips held a day | Vehicle-minutes of hold a day | Holds over 60 s |
|---|---|---|---|---|---|---|---|---|
| 60 s | −0.39 min (17.91 → 17.53) | 6.4% → 4.6% | 19,278 → 14,359 | −0.31 | 4,452 | 2,312 | 2,272 | 0% |
| 120 s | −0.59 | 6.4% → 3.2% | → 10,530 | −0.47 | 6,784 | 2,933 | 6,671 | 48.2% |
| 180 s | −0.67 | 6.4% → 2.5% | → 8,383 | −0.54 | 8,134 | 3,270 | 11,598 | 62.9% |

Better on 19 of 19 days in every row. Every cascade settled. Positioned times mixed in give the same picture: hub scope −0.38, −0.61 and −0.75 min; slow scope −0.38, −0.56 and −0.63.

Scale of the cost: a test weekday has about 7,150 bus trips and 330,000 scheduled bus trip-minutes. At H = 180 s, holds add about 3% to that and touch half the trips. At H = 60 s, they add about 0.5%.

**Per hub** (H = 180 s, hub scope, 153 hubs with 20+ connections a day): 110 hubs save 0.5 min or more, steadily, carrying 94% of hub connections. 50 save 1 min or more (11%). One small hub loses 0.25 min or more. At H = 60 s: 26 hubs save 0.5 min or more (6% of hub connections), one tiny hub saves 1 min, and 2 small hubs lose 0.25 min or more.

**Checked by hand.** Holds printed by `-show` were traced to the log lines. Example from 2 Nov: a route 11 bus arrives at 06:07:17 and its rider is ready 90 s later, at 06:08:47. The route 10 bus would have left at 06:07:55. It waits 52 s.

**Reading.** With perfect knowledge, holding is the first lever in this project whose ceiling clears the bar: from H = 60 s on, both in wait and in missed connections. The cost is large and only partly counted. Riders on board are not counted at all. What a rule that only knows predictions keeps of it is the next section.

## Learned rule, test days

**Which pairs.** On the 31 tune days (Mon to Thu, 8 Sep to 29 Oct 2026), the ceiling run counts, for each stop, feeder route, departing route and time of day, the hold it caused and what its own riders gained. A pair becomes a rule if it caused holds on 11 days or more and its riders gained at least R connection-minutes per vehicle-minute of hold. H (60, 120, 180 s) and R (10, 20, 40, 80) were tried on the tune days only, 24 rule sets. The plan was to take the cheapest set that saves 0.5 min on the tune days. None does, so the largest tune-day gain was taken in each scope: H = 180 s, R = 10, the longest hold and lowest ratio tried. Only those two sets were run on the test days.

**What a bus knows.** Only the feeder's predicted arrival in the live feed as it stood when the bus would leave. It holds if the rider is predicted ready within H, then waits until the rider is ready or H has passed. Some holds are wasted. With no prediction, it does not hold.

Every connection in the scope counts below, with or without a rule.

| Scope | Rules | Wait, tune days | Wait, test days | Missed, test days | Stranded, test days | Wait, all transfers | Holds a day | Vehicle-minutes of hold a day | Holds over 60 s |
|---|---|---|---|---|---|---|---|---|---|
| Hub transfers | 1,973 | −0.331 min | −0.250 | 8.21% → 6.97% | 9,698 → 8,649 | −0.135 | 2,054 | 2,988 | 61% |
| Onto routes every 15 min or less often | 2,830 | −0.301 | −0.209 | 6.44% → 5.26% | 19,278 → 17,849 | −0.167 | 2,549 | 3,651 | 61% |

Better on 19 of 19 test days in both scopes. The cost is about 1% of scheduled bus time; riders on board are not counted.

**City bar: passed in both scopes, on missed connections** (1.25 and 1.18 points fewer; the bar is 1), keeping more than half the tune-day gain and stranding fewer riders. On wait alone neither passes: the hub scope saves 0.2498 min against a bar of 0.25. Over all transfers in the city, missed connections fall by 0.6 points, under the bar.

**Hub bar: not met.** Hub scope: 27 hubs were named on the tune days, 17 still save 0.5 min on the test days, and they carry 2.7% of hub connections (the bar is 5%). Six small hubs lose 0.25 min or more. The other scope is similar: 2.8%, nine hubs losing.

**Controls, test days**

| Rules | Hub scope: wait | Missed | Stranded | Vehicle-minutes a day | Other scope: wait | Missed | Stranded | Vehicle-minutes a day |
|---|---|---|---|---|---|---|---|---|
| Learned | −0.250 | −1.25 points | −1,049 | 2,988 | −0.209 | −1.18 | −1,429 | 3,651 |
| Learned, exact arrivals | −0.255 | −1.28 | −1,045 | 2,514 | −0.216 | −1.18 | −1,468 | 3,195 |
| Random pairs, same number | −0.221 | −1.36 | −503 | 3,517 | −0.200 | −1.19 | −847 | 3,793 |
| Only pairs the rule rejected | −0.117 | −0.94 | +444 | 2,745 | −0.066 | −0.53 | +505 | 1,771 |

The random pairs are drawn from the same eligible pairs, and 59% (hub) and 68% (other) of them are also learned rules, so that control is weak. It passes the city bar too. The rejected pairs (1,369 and 1,267) fail and strand more riders. So choosing pairs does matter, but mostly by leaving out bad ones and lowering the cost. Predictions cost little against exact arrivals: nearly the same gain for 14% to 19% more hold time.

With positioned times mixed in: hub scope −0.213 min and 1.10 points fewer missed; other scope −0.178 and 1.04. Same verdicts.

**Limits.** All of the limits above still apply. The arrivals used to judge the rule are the same feed's last predictions, not recorded arrivals, so a feed that is wrong in the same way throughout would not show here. One city, one autumn, Monday to Thursday.

## Short holds, first stops and controls

Three questions about the learned rule, all on the same 19 test days with predictions only. "Gained per minute held" is connection-minutes of wait saved in the scope per vehicle-minute of hold.

**Is a shorter hold enough?** The same method with H = 60 s and H = 90 s (R = 10 again gives the largest tune-day gain):

| Scope | H | Rules | Wait | Missed | Stranded | Vehicle-minutes of hold a day | Gained per minute held | City bar |
|---|---|---|---|---|---|---|---|---|
| Hub transfers | 60 s | 1,319 | −0.090 min | 8.21% → 7.64% | 9,698 → 9,562 | 527 | 31.7 | no |
| | 90 s | 1,851 | −0.161 | → 7.23% | → 9,397 | 1,307 | 22.9 | no (0.99 points) |
| | 180 s | 1,973 | −0.250 | → 6.97% | → 8,649 | 2,988 | 15.5 | passed |
| Routes every 15 min or less often | 60 s | 1,416 | −0.067 | 6.44% → 6.09% | 19,278 → 19,075 | 450 | 46.4 | no |
| | 90 s | 2,227 | −0.129 | → 5.76% | → 18,894 | 1,233 | 32.9 | no |
| | 180 s | 2,830 | −0.209 | → 5.26% | → 17,849 | 3,651 | 17.9 | passed |

Shorter holds gain two to three times as much per minute held, and fall under the bar. No row meets the hub bar.

**Can holds be kept to a trip's first stop, where nobody is on board?** (`-first-stop`.) No. Even the ceiling, with perfect knowledge, saves 0.03 to 0.05 min per hub connection (H = 60 to 180 s; missed 8.21% to 8.06% at best) and 0.02 in the other scope. The learned first-stop rule (130 and 162 pairs) saves 0.010 and 0.005 min. About one hold in ten of the unrestricted ceiling is at a first stop: most promised connections board a bus that is already on its way.

**Does choosing the pairs matter?** Two controls beside the H = 180 s rule:

| Rules | Hub scope: wait | Missed | Stranded | Vehicle-minutes a day | Gained per minute held | Other scope: wait | Missed | Stranded | Vehicle-minutes a day | Gained per minute held |
|---|---|---|---|---|---|---|---|---|---|---|
| Learned | −0.250 | −1.25 points | −1,049 | 2,988 | 15.5 | −0.209 | −1.18 | −1,429 | 3,651 | 17.9 |
| No learning: hold for every promised connection, up to 180 s | −0.730 | −3.88 | −5,371 | 10,256 | 13.2 | −0.636 | −3.81 | −10,593 | 12,337 | 16.2 |
| Random pairs the learner did not pick, about the same hold time | −0.234 | −1.30 | −1,988 | 3,083 | 14.1 | −0.204 | −1.48 | −4,617 | 3,937 | 16.3 |

Hardly. Holding for everyone gains 85% to 91% as much per minute held as the learned rule, and three times as much in total. Random pairs that the learner did not pick (drawn from every pair that set a hold on the tune days, 4,856 and 8,113 of them, none shared with the learned rules) pass the city bar too and strand fewer riders. The only choice that showed was the earlier one: pairs the rule rejected for a low ratio do worse. The learning step, as built, is worth about a tenth per minute held.

### The vehicle's next trip

A held trip ends late, and the same bus has another trip to run. From the timetable's vehicle blocks (`bench/nexttrip.py`), hub scope, per test day, for held trips that have a next trip and an observed arrival at their last stop:

| Run | Held trips | Hold leaves under 3 min before the next trip | of which only because of the hold | Trip ends after the next should start | of which only because of the hold |
|---|---|---|---|---|---|
| Learned, H = 60 s | 707 | 32 | 3 | 17 | 3 |
| Learned, H = 90 s | 1,063 | 59 | 9 | 33 | 7 |
| Learned, H = 180 s | 1,254 | 106 | 28 | 60 | 21 |
| No learning, H = 180 s | 2,999 | 329 | 113 | 182 | 74 |
| Learned, first stop | 93 | 26 | 5 | 17 | 5 |

This assumes the hold is carried to the end of the trip with no recovery, as the model does. The model itself still ignores it: a late next trip is not passed on to that trip's connections.

## Counting riders

Everything above counts connections: a scheduled pair of trips, whether or not anyone uses it. This section puts estimated riders on both sides. **Every rider number here is an estimate from average counts of Fall 2024 and a survey of 2022, laid over the autumn 2026 timetable, the same at every time of day. None is measured.** Metro Transit publishes no passenger counts per trip.

**Sources** ([terms](minneapolis.md#data-and-terms)): the Metropolitan Council's average weekday boardings and alightings per stop, route and direction (Fall 2024), and its 2022 on-board survey (21,278 weighted weekday records with the route ridden and the next route).

**Riders on the bus** (`bench/riders.py`). Each stop's boardings and alightings on a route and direction are shared equally among the timetable's trips there. Along each trip alightings are scaled so that it ends empty. 83% of bus trips get a load this way (125,000 boardings a day; the new E Line and other providers' routes have no counts); a hold on a trip without one is charged the average. One route 18 trip toward downtown Minneapolis, every fifth stop:

| Stop | 5 | 15 | 25 | 35 | 45 | 55 | 65 | 75 | 80 | last |
|---|---|---|---|---|---|---|---|---|---|---|
| Riders on board | 0.7 | 1.7 | 3.8 | 4.6 | 7.8 | 9.6 | 11.0 | 13.0 | 6.2 | 0 |

**Riders per connection** (`bench/connriders.py`). The survey gives the share of each route's riders who transfer next to each other route (16.4% transfer onward in all). That share of the route's counted boardings is placed where the two routes meet, by alightings times boardings there. 86% of the survey's transfers land on a connection the model has. Second estimate, for the sensitivity: a flat share of each stop's alightings (15%, 25%, 35%), split among departing routes by their boardings. Both come to about **0.04 riders per connection**. (Corrected 22 December 2026, after these tables: the flat estimate could put more riders on a connection than one trip lets off, and both estimates now vary by time of day. The two rules chosen on riders, rescored, stay undecided: +208 and +144 rider-minutes a day, −296 to +324 and −280 to +252 over the twelve cases. The other rows were not rescored.) It cannot be much more: the city has about 30,000 transfers a day and the model counts 760,000 connections.

**The sum** (`rotr-opt hold -loads -conn-riders`). Gained: each connection's change in wait times its riders, over every connection of every tier, losses included (a stranded rider counts as 60 min). Cost: minutes held times the riders on the bus, plus minutes held times the riders who board later on that trip (transfers in left out; their wait is already in the connections).

```
rotr-opt hold ... -conn-keys KEYS.tsv LOG.tsv.gz
python3 bench/riders.py COUNTS.jsonl VERSIONS.txt LOADS.tsv.gz FEED_DIR...
python3 bench/connriders.py KEYS.tsv COUNTS.jsonl SURVEY.csv FEED_DIR RIDERS.tsv
rotr-opt hold ... -loads LOADS.tsv.gz -conn-riders RIDERS.tsv -transfer-in 0.154 LOG.tsv.gz > OUT.txt
python3 bench/riderrow.py OUT.txt
```

Test days, hub transfers protected, estimated rider-minutes a day:

| Run | Vehicle-minutes of hold | Wait gained | Cost on board | Cost to later boarders | Net | Net, waiting counted double | Net, lowest to highest of 12 cases | |
|---|---|---|---|---|---|---|---|---|
| Ceiling, H = 60 s | 1,693 | 3,045 | 10,459 | 12,398 | −19,811 | −29,164 | −43,506 to −6,277 | loses |
| Ceiling, H = 180 s | 9,364 | 6,185 | 56,866 | 74,593 | −125,274 | −193,682 | −258,593 to −55,639 | loses |
| Ceiling, first stop, H = 60 s | 154 | 440 | 500 | 2,231 | −2,291 | −4,082 | −5,165 to −673 | loses |
| Learned, H = 60 s | 527 | 1,070 | 2,990 | 3,802 | −5,722 | −8,455 | −12,902 to −1,805 | loses |
| Learned, H = 90 s | 1,307 | 1,688 | 7,682 | 9,072 | −15,066 | −22,450 | −32,391 to −5,770 | loses |
| Learned, H = 180 s (passed the city bar) | 2,988 | 1,966 | 17,474 | 17,991 | −33,500 | −49,526 | −69,508 to −14,411 | loses |
| Learned, first stop | 164 | 172 | 587 | 1,257 | −1,672 | −2,757 | −3,579 to −667 | loses |
| No learning, H = 180 s | 10,256 | 5,762 | 62,042 | 82,268 | −138,548 | −215,054 | −284,660 to −62,915 | loses |
| **Chosen on riders**, H = 60 s, 49 rules | 22 | 435 | 144 | 87 | +203 | +551 | −286 to +319 | undecided |

The twelve cases: loads at half, as estimated and double, times riders per connection from the survey and from the flat 15%, 25% and 35%. A verdict that changes sign inside them is undecided. Waiting counted double is the usual planning weight for time spent waiting against time on board (Wardman, "Public transport values of time", Transport Policy 11, 2004, finds about two; the [NACTO Transit Street Design Guide](https://nacto.org/publication/transit-street-design-guide/introduction/why/reliability-matters) uses 2.5); gained wait and the later boarders' wait are doubled, time on board is not. The other scope gives the same verdict in every row.

**Reading.** A hold delays about six riders on the bus and seven who board later, to save a wait on connections that carry 0.04 riders each. Holding for connections in general costs 6 to 25 times what it gains (5 to 20 times with waiting counted double), at every H, with perfect knowledge or predictions, learned or not. The H = 180 s rule that passed the city bar is among them. First-stop holds lose too: nobody is on board, but everyone who boards later waits. Cost on board alone, leaving the later boarders out, is still nine times the gain for the H = 180 s rule.

**A rule chosen on riders** (`bench/riderrules.py`). The same learning, but a pair becomes a rule only if on the tune days its connections' estimated riders saved more wait than its holds cost (11 days or more). H = 60, 90, 120, 180 s and three ratios were run on the tune days with predictions; the largest tune-day net was H = 60 s in both scopes: 49 pairs (hub) and 65 (other). On the test days: 42 holds and 22 vehicle-minutes a day, a net of +203 rider-minutes a day (+176 in the other scope), better than zero in 7 of the 12 cases. Undecided, and small: about three rider-hours a day in a city with about 180,000 boardings. Against the connection bars it is nothing (−0.004 min). The pairs are mostly Green Line trains to the A Line and to local buses in the evening, and the B Line to the E Line: many riders step off one vehicle, and the bus that waits is not full.

**Checked.** The cost was recomputed outside the tool from the list of holds and the load file, and agrees to the decimal. The counts' weekday boardings for Metro Transit come to 171,600, against a published average weekday of 143,696 for 2024 ([Metro Transit](https://www.metrotransit.org/annual-ridership-grows-to-475-million-rides-in-2024)); the dataset leaves out unusual days and warns that it does not sum to system ridership. Halving the loads covers that gap.

**Limits of the rider count.** No time of day: an evening bus is given the same load as a rush-hour one, and evening is when a missed connection costs most. The hold is carried to the end of the trip, so the later boarders' cost is a high estimate where schedules have slack. The E Line has no counts. A rule's first mistake found here: pairs holding uncounted trips looked free until those holds were charged the average. The survey is from 2022 and the counts from 2024.

## The rules as a table

`rotr-opt rules` writes any saved rule set as a plain text table, with the tune-day evidence for each rule:

```
rotr-opt hold ... -pair-stats PAIRS. TUNE.tsv.gz
python3 bench/holdrules.py PAIRS.180 180 10 11 > RULES.tsv
rotr-opt rules -pair-stats PAIRS. -city Minneapolis -days 2026-09-08,... RULES.tsv > TABLE.tsv
```

One line per rule: stop, from route, to route, time of day, maximum hold; then the days it fired, holds, connection-minutes gained, vehicle-minutes of hold, and gained per minute held. If the pair statistics were made with rider estimates (`hold -loads -conn-riders -pair-stats`), each rule also gets the average riders a hold delays, estimated rider-minutes saved and delayed, and the net; the header then says that riders are estimated. Lines starting with `#` give the city, the tune days and the limits. The city and days are what you type; the files do not record them. Two things to know when reading a ratio: a stranded connection counts as 180 min, and a pair is credited with everything its connections gained, even where another pair's hold did it.

Data from Metro Transit, a service of the Metropolitan Council (see [Minneapolis](minneapolis.md#data-and-terms)); Metro Transit does not endorse ROTR.
