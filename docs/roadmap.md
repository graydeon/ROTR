# Roadmap

ROTR is a retimer: any city's timetable and delay history in, a valid retimed timetable out, with a clear report of what changed. Ceiling tests decide which levers belong in it.

Done:

- Boston bus and subway history to a common event log; any agency's archived live feed to the same log (`rotr feed`), with vehicle positions as a separate kind of time (`--positions`). Boston, New York and Minneapolis.
- Scheduled and actual waits at transfers, in tiers: station, hub (timetables that mark no stations) and street.
- Optimizer within vehicle limits (one offset per route), with random, greedy and exact comparisons and days it has not seen.
- Ceiling tests, no vehicle limits ([retiming](retiming.md#ceiling-tests)): aiming at real delays, rider weights, an offset per time of day, all three together (Boston), and single trips moved by up to 3 minutes (Minneapolis, [results](retiming.md#single-trips)).

None has reached the bar set beforehand (0.25 min per connection on unseen days, or 1 point fewer missed connections). Each result holds for the city, dates and levers named, no more.

Next:

1. **Outside judge.** Plan the same trips on the original and the retimed timetable with an independent trip planner.
2. **Chicago.** `rotr feed` needs only its settings.
3. **Levers not yet tested:** running-time changes (most of the single-trip gain looks like one), other seasons, rider weights outside Boston.
