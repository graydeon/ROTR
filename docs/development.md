# Development

## Test

```
python -m unittest discover tests
go test ./...
```

The Go tests also check the hub rule on a hand-made timetable; that the single-trip model agrees with the calculator under random trip moves, and that rider weights and long waits count as they do by hand, on the Orient Heights hour; vehicle handoffs and how far routes may move, on a hand-made timetable; that the optimizer's route-pair tables give the same score as the retimed departure lists, on the Orient Heights hour; and that a move pushes linked routes by the least they must. They also check the wait split on two made-up routes, every 12 and every 30 minutes, where every part is known on paper, and that the joint search finds the best of all offsets tried one by one there.

Runs on one real day of one route (Silver Line SL3, 2026-11-12) and checks that times keep increasing past midnight, that every matched line has the scheduled time Boston recorded for that trip and stop, that an unobserved trip still appears, and that a made-up trip is flagged rather than matched.

The subway test does the same on the Blue Line, 2026-11-04, and also checks every arrival and departure against the Parquet file and that each ADDED row is either written unmatched or dropped as a repeat. It is skipped without pyarrow.

## Versions

Version numbers are `0.MINOR.PATCH` until the event log format and the commands are frozen, which will be 1.0.0.

- **MINOR** goes up when ROTR can do something it could not do before: a new command, a new city, a new kind of result. 0.1.0 was the Boston bus adapter, 0.2.0 the subway adapter and the wait calculator, 0.3.0 the optimizer, 0.4.0 the live-feed adapter, 0.5.0 vehicle positions and the hub tier, 0.6.0 holding rules and rider estimates.
- **PATCH** goes up for fixes and corrections to what already exists, including a corrected number in a published result.
- A change that breaks the event log format or a command's options is a MINOR bump before 1.0.0, and is called out in the release notes.

The README is brought up to date in the same commit as every version bump; a stale README blocks the tag.

Pushing a tag `vX.Y.Z` publishes that version to PyPI.
