# Roadmap

The question rotr is built to answer: how much transfer waiting can be removed without adding vehicles, and how sure can we be?

Done:

- Boston bus and subway history to a common event log.
- Scheduled and actual waits at transfers, for the whole network.
- Optimizer within vehicle limits, with random, greedy and exact comparisons and days it has not seen (see [Retiming](retiming.md)).

Next:

1. **Find where a gain could exist, before building for it.** With no vehicle limits at all, one offset per route gains about 1% on paper and about a second per connection against real delays. So the limit is not the vehicles. For each idea below, first measure the most it could gain with every limit removed, and build only what clears that bar.
2. **An offset per time of day.** One offset for the whole day cannot line up a route that runs every 10 minutes at rush hour and every 30 at night.
3. **Rider weights.** Count busy connections more than empty ones, from published ridership.
4. **Outside judge.** Plan the same trips on the original and the retimed timetable with an independent trip planner.
5. **New York and Chicago.** Their data is predictions and positions, so arrival times have to be reconstructed first. The same question may have a different answer on a different network.

Vehicle re-assignment was planned as the next step. The no-limits run shows it cannot gain more than that run did, so it waits until one of the ideas above shows a gain worth protecting.

A small gain, shown to be near the limit, counts as a result. So far that is the result for Boston.
