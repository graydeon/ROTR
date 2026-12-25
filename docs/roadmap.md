# Roadmap

ROTR is a retimer: any city's timetable and delay history in, a valid retimed timetable out, with a clear report of what changed. Ceiling tests decide which levers belong in it.

Done:

- Boston bus and subway history to a common event log; any agency's archived live feed to the same log (`rotr feed`), with vehicle positions as a separate kind of time (`--positions`). Boston, New York and Minneapolis.
- Scheduled and actual waits at transfers, in tiers: station, hub (timetables that mark no stations) and street.
- Optimizer within vehicle limits (one offset per route), with random, greedy and exact comparisons and days it has not seen.
- Ceiling tests, no vehicle limits ([retiming](retiming.md#ceiling-tests)): aiming at real delays, rider weights, an offset per time of day, all three together (Boston), and single trips moved by up to 3 minutes (Minneapolis, [results](retiming.md#single-trips)).
- Holding ceiling, Minneapolis ([holding](holding.md)): buses wait up to 60, 120 or 180 s for late connecting riders, with perfect knowledge of arrivals. It clears the bar at every H, at a cost of 0.5% to 3% more bus time; riders on board are not counted.
- Learned holding rule, Minneapolis ([holding](holding.md#learned-rule-test-days)): pairs chosen on tune days, buses knowing only the live feed's predictions. On unseen days it passes the city bar on missed connections (hub transfers 8.2% to 7.0%), not on wait (0.2498 min), for about 1% more bus time. It does not pass the hub bar.
- Short holds, first-stop holds and controls ([holding](holding.md#short-holds-first-stops-and-controls)): holds of 60 and 90 s gain more per minute held and fall under the bar; holding only at a trip's first stop does nothing even as a ceiling; holding for every promised connection, or for random pairs the learner did not pick, does about as well per minute held as the learned rule.
- Riders counted, as estimates ([holding](holding.md#counting-riders)): with riders on the bus from Fall 2024 stop counts and riders per connection from the 2022 on-board survey, every version that holds for connections in general costs riders 6 to 25 times the waiting it saves, the rule that passed the city bar included. A rule of about 50 pairs chosen on riders comes out slightly ahead, undecided within the range of doubt. `rotr-opt rules` prints the rider evidence per rule.
- Searches aimed at hubs, with no hub allowed to lose ([per hub](hubs-minneapolis.md#searches-aimed-at-hubs-part-1b)): neither single trips nor one offset per route meets either bar.
- Retiming weighted by estimated riders, Minneapolis ([results](retiming-riders.md)): on unseen days the valid timetable (one offset per route, vehicle blocks kept) changes estimated wait by 0.001 min per transferring rider, and the ceiling (single trips, no vehicle limits) by 0.056. Neither meets the rider bar.
- Where the transfer wait comes from, Minneapolis ([results](where-the-wait-goes.md)): of 11.6 estimated minutes a rider waits, 7.5 come from how often the two routes run, 3.7 from how they are timed if every pair could have its own best, 0.4 from delays. Timed together with no vehicle limits and no rules, one offset per route and direction all day saves 0.12 min on unseen days under the survey estimate and 0.07 under the flat one, and offsets by period save about 0.23 and 0.16 once the day is not shortened, short of the 0.25 the rider bar asks. Sets that reach it shorten the day. These are ceilings, not timetables. The same split per connection for Boston and New York.

The bar, set beforehand. A lever passes either way:

- **City:** 0.25 min less wait per connection on unseen days, or 1 point fewer missed connections, keeping at least half the tune-day gain, with no more stranded riders.
- **Hubs** (added December 2026): the hubs that count are named from the tune days only (saving 0.5 min or more per connection there, better on 2/3 of tune days and in every tune week), then checked on the unseen days. On those days they must still save 0.5 min or more, be better on 2/3 of days and in every week, and carry 5% or more of hub connections. The city average must be no worse, and no hub may lose 0.25 min or more. Hubs with fewer than 20 connections with actual times a day are left out of the counts.

- **Riders, for retiming** (added 22 December 2026): the city bar with estimated transferring riders as the unit. On unseen days they wait 0.25 min less each, or miss 1 point fewer of their connections, with at least half the tune-day gain kept and no more riders stranded, under both rider estimates (survey and flat). The connection bars stay and are reported beside it.

A holding rule must also pass a third test (added 22 December 2026):

- **Riders, for holding:** its estimated net rider-minutes on unseen days (wait saved, minus the delay to riders on the bus and to those who board later) must be above zero in every sensitivity case: loads at half, as estimated and double, with riders per connection from the survey and from a flat 15%, 25% and 35% of alightings ([how it is counted](holding.md#counting-riders)). The two bars above count connections, and a hold delays everyone already on the bus.

The learned holding rule with H = 180 s was the first lever to pass a bar on unseen days: the city bar, on missed connections. It fails the rider count in all twelve cases. The rule chosen on riders is above zero in 7 of the 12, so it does not pass either. No holding rule passes so far. Each result holds for the city, dates and levers named, no more.

Next:

1. **Outside judge.** Plan the same trips on the original and the retimed timetable with an independent trip planner.
2. **Chicago.** `rotr feed` needs only its settings.
3. **Levers not yet tested:** running-time changes (tested next; the single-trip gain turned out to be the timetable's own alignment, so little is expected), other seasons, holding or survey-based rider weights in a second city.
