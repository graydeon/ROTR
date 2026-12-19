# Holding, Minneapolis

Can buses waiting a little for late connecting riders cut transfer waits? This page tests the ceiling: every bus knows exactly when each feeder will arrive. **A ceiling is not a result.** A rule that only knows the live feed's predictions comes next.

Data: Metro Transit's live feed (predicted times, see [Minneapolis](minneapolis.md)), 19 test days, Mon to Thu, 2 Nov to 3 Dec 2026, without Thanksgiving. Times are the feed's last prediction before each stop was passed, not recorded arrivals. Results with positioned times mixed in are given beside them, never in the headline.

## The rule

A bus about to leave holds for a late feeder if two things are true. The timetable promised that rider this departure. The rider is ready (arrival + walk + 30 s) within H seconds of when the bus would leave. The hold carries rigidly to every later stop of the trip, with no recovery. Holds can cascade: a held bus arrives later and can make another bus wait. Rail never holds. `rotr-opt hold` runs it. The calculator rescores every connection of every tier on the test days, in both directions: riders onto held buses, and riders off them who now arrive later.

**First-order estimate.** A held bus is not slowed further by the extra riders it picks up. It does not bunch with the bus behind it, and its next trip is not delayed. There is no ridership data, so **the cost to riders already on board is not counted** in any number on this page. Connections are counted, not riders.

## Ceiling, test days

Protected: hub transfers (3.53 million connections with actual times over the 19 days).

| H | Wait change, protected | Missed, protected | Stranded | Wait change, all transfers | Holds a day | Trips held a day | Vehicle-minutes of hold a day | Holds over 60 s |
|---|---|---|---|---|---|---|---|---|
| 60 s | −0.41 min (15.60 → 15.18) | 8.2% → 6.1% | 9,698 → 7,242 | −0.21 | 3,321 | 2,253 | 1,855 | 6.6% |
| 120 s | −0.67 | 8.2% → 4.6% | → 5,003 | −0.34 | 5,269 | 3,106 | 5,894 | 50.7% |
| 180 s | −0.81 | 8.2% → 3.9% | → 3,663 | −0.41 | 6,545 | 3,600 | 10,668 | 64.5% |

Protected: connections onto routes every 15 min or less often, hub and street (5.96 million connections).

| H | Wait change, protected | Missed, protected | Stranded | Wait change, all transfers | Holds a day | Trips held a day | Vehicle-minutes of hold a day | Holds over 60 s |
|---|---|---|---|---|---|---|---|---|
| 60 s | −0.41 min (17.92 → 17.50) | 6.4% → 4.4% | 19,278 → 13,842 | −0.33 | 4,440 | 2,317 | 2,482 | 6.6% |
| 120 s | −0.61 | 6.4% → 3.0% | → 9,319 | −0.49 | 6,734 | 2,951 | 7,470 | 50.2% |
| 180 s | −0.68 | 6.4% → 2.3% | → 7,133 | −0.54 | 8,126 | 3,301 | 13,194 | 64.2% |

Better on 19 of 19 days in every row. Every cascade settled. Positioned times mixed in give the same picture: hub scope −0.42, −0.66 and −0.79 min; slow scope −0.41, −0.59 and −0.62.

Scale of the cost: a test weekday has about 7,150 bus trips and 330,000 scheduled bus trip-minutes. At H = 180 s, holds add about 3% to that and touch half the trips. At H = 60 s, they add about 0.6%.

**Per hub** (H = 180 s, hub scope, 153 hubs with 20+ connections a day): 110 hubs save 0.5 min or more, steadily, carrying 94% of hub connections. 50 save 1 min or more (14%). 2 small hubs lose 0.25 min or more. At H = 60 s: 33 hubs save 0.5 min or more (9% of hub connections) and none saves 1 min.

**Checked by hand.** Holds printed by `-show` were traced to the log lines. Example from 3 Nov: a C Line bus due at 06:12 arrives at 06:16:23 and its rider is ready at 06:18:09. The route 10 bus, already 13 s late from an earlier hold, would have left at 06:15:10. It waits 179 s, inside H = 180.

**Reading.** With perfect knowledge, holding is the first lever in this project whose ceiling clears the bar: from H = 60 s on, both in wait and in missed connections. The cost is large and only partly counted. Riders on board are not counted at all. What a rule that only knows predictions keeps of it is the open question.

Data from Metro Transit, a service of the Metropolitan Council (see [Minneapolis](minneapolis.md#data-and-terms)); Metro Transit does not endorse ROTR.
