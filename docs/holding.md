# Holding, Minneapolis

Can buses waiting a little for late connecting riders cut transfer waits? This page tests it twice. First the ceiling, where every bus knows exactly when each feeder will arrive: **a ceiling is not a result.** Then a [learned rule](#learned-rule-test-days) that knows only the live feed's predictions at the moment the bus would leave. On unseen days the rule prevents enough missed connections to pass the [city bar](roadmap.md). It does not pass the hub bar.

Data: Metro Transit's live feed (predicted times, see [Minneapolis](minneapolis.md)), 19 test days, Mon to Thu, 2 Nov to 3 Dec 2026, without Thanksgiving. Times are the feed's last prediction before each stop was passed, not recorded arrivals. Results with positioned times mixed in are given beside them, never in the headline.

## The rule

A bus about to leave holds for a late feeder if two things are true. The timetable promised that rider this departure. The rider is ready (arrival + walk + 30 s) within H seconds of when the bus would leave, counting any hold it already carries from earlier stops, so no single hold is longer than H. The hold carries rigidly to every later stop of the trip, with no recovery. Holds can cascade: a held bus arrives later and can make another bus wait. Rail never holds. `rotr-opt hold` runs it. The calculator rescores every connection of every tier on the test days, in both directions: riders onto held buses, and riders off them who now arrive later.

**First-order estimate.** A held bus is not slowed further by the extra riders it picks up. It does not bunch with the bus behind it, and its next trip is not delayed. There is no ridership data, so **the cost to riders already on board is not counted** in any number on this page. Connections are counted, not riders.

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

## The rules as a table

`rotr-opt rules` writes any saved rule set as a plain text table, with the tune-day evidence for each rule:

```
rotr-opt hold ... -pair-stats PAIRS. TUNE.tsv.gz
python3 bench/holdrules.py PAIRS.180 180 10 11 > RULES.tsv
rotr-opt rules -pair-stats PAIRS. -city Minneapolis -days 2026-09-08,... RULES.tsv > TABLE.tsv
```

One line per rule: stop, from route, to route, time of day, maximum hold; then the days it fired, holds, connection-minutes gained, vehicle-minutes of hold, and gained per minute held. Lines starting with `#` give the city, the tune days and the limits. The city and days are what you type; the files do not record them. Two things to know when reading a ratio: a stranded connection counts as 180 min, and a pair is credited with everything its connections gained, even where another pair's hold did it.

Data from Metro Transit, a service of the Metropolitan Council (see [Minneapolis](minneapolis.md#data-and-terms)); Metro Transit does not endorse ROTR.
