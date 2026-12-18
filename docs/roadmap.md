# Roadmap

The question ROTR is built to answer: how much transfer waiting can be removed without adding vehicles, and how sure can we be?

Done:

- Boston bus and subway history to a common event log.
- Any agency's archived live feed to the same log (`rotr feed`); New York subway and bus checked against [subwaydata.nyc](https://subwaydata.nyc). See [New York](new-york.md).
- Scheduled and actual waits at transfers, for the whole network.
- Optimizer within vehicle limits, with random, greedy and exact comparisons and days it has not seen (see [Retiming](retiming.md)).

Measured (ceilings, no vehicle limits; see [Retiming](retiming.md#ceiling-tests)):

- Aiming at real delays and missed connections: at most 0.09 min per connection on days the search had not seen.
- Rider weights from a ridership proxy: at most 0.04 weighted minutes.
- An offset per time of day: at most 0.15 min, with jumps of up to 5 minutes between periods.
- All three together: at most 0.06 weighted minutes.

None reached the bar set before the tests (0.25 min per connection, or 1 point fewer missed connections), for Boston bus routes on 12 November 2026 weekdays.

Next:

1. **Outside judge.** Plan the same trips on the original and the retimed timetable with an independent trip planner.
2. **Chicago.** Its data is predictions and positions too; `rotr feed` needs only its settings.
3. **Levers not tested here:** per-trip changes, running times, street transfers, other seasons.

Vehicle re-assignment was planned as the next step. The no-limits run shows it cannot gain more than that run did, so it waits until some lever shows a gain worth protecting.

A small gain, shown to be near the limit, counts as a result. So far that is the result for Boston.
