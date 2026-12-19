# Roadmap

ROTR is a retimer: any city's timetable and delay history in, a valid retimed timetable out, with a clear report of what changed. Ceiling tests decide which levers belong in it.

Done:

- Boston bus and subway history to a common event log; any agency's archived live feed to the same log (`rotr feed`), with vehicle positions as a separate kind of time (`--positions`). Boston, New York and Minneapolis.
- Scheduled and actual waits at transfers, in tiers: station, hub (timetables that mark no stations) and street.
- Optimizer within vehicle limits (one offset per route), with random, greedy and exact comparisons and days it has not seen.
- Ceiling tests, no vehicle limits ([retiming](retiming.md#ceiling-tests)): aiming at real delays, rider weights, an offset per time of day, all three together (Boston), and single trips moved by up to 3 minutes (Minneapolis, [results](retiming.md#single-trips)).
- Holding ceiling, Minneapolis ([holding](holding.md)): buses wait up to 60, 120 or 180 s for late connecting riders, with perfect knowledge of arrivals. It clears the bar at every H, at a cost of 0.6% to 3% more bus time; riders on board are not counted. A rule that knows only predictions is next.
- Searches aimed at hubs, with no hub allowed to lose ([per hub](hubs-minneapolis.md#searches-aimed-at-hubs-part-1b)): single trips meet neither bar; one offset per route is still running.

The bar, set beforehand. A lever passes either way:

- **City:** 0.25 min less wait per connection on unseen days, or 1 point fewer missed connections, keeping at least half the tune-day gain, with no more stranded riders.
- **Hubs** (added December 2026): the hubs that count are named from the tune days only (saving 0.5 min or more per connection there, better on 2/3 of tune days and in every tune week), then checked on the unseen days. On those days they must still save 0.5 min or more, be better on 2/3 of days and in every week, and carry 5% or more of hub connections. The city average must be no worse, and no hub may lose 0.25 min or more. Hubs with fewer than 20 connections with actual times a day are left out of the counts.

Only the holding ceiling has reached a bar so far, and a ceiling is not a result. Each result holds for the city, dates and levers named, no more.

Next:

1. **Outside judge.** Plan the same trips on the original and the retimed timetable with an independent trip planner.
2. **Chicago.** `rotr feed` needs only its settings.
3. **Levers not yet tested:** running-time changes (tested next; the single-trip gain turned out to be the timetable's own alignment, so little is expected), other seasons, rider weights outside Boston.
