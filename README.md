# ROTR

[![PyPI](https://img.shields.io/pypi/v/rotr)](https://pypi.org/project/rotr/)
[![Release](https://github.com/graydeon/rotr/actions/workflows/release.yml/badge.svg)](https://github.com/graydeon/rotr/actions/workflows/release.yml)
[![Python 3.10+](https://img.shields.io/badge/python-3.10%2B-blue)](pyproject.toml)
[![Go](https://img.shields.io/github/go-mod/go-version/graydeon/rotr)](go.mod)
[![Licence: MIT](https://img.shields.io/github/license/graydeon/rotr)](LICENSE)

Route Offset Transfer Retimer.

A retimer for transit timetables: a city's timetable and delay history in, a retimed timetable out, so riders wait less at transfers without extra vehicles. ROTR measures the waiting from recorded or live-feed arrivals, searches for better timings, and checks every answer on days the search has not seen.

## Status

Runs on Boston (bus and subway, recorded history), New York (subway and bus) and Minneapolis (bus and light rail), both from archived live feeds.

| November 2026 | Times | Transfers shown | With times | Scheduled wait | Actual wait | Missed | One offset per route, unseen days |
|---|---|---|---|---|---|---|---|
| Boston | recorded | station | 60% | 13.3 min | 14.2 min | 14.2% | −0.11% scheduled, −0.010 min actual |
| New York | predicted | subway station | 31% | 5.3 min | 5.8 min | 15.7% | −0.23%, −0.056 min |
| Minneapolis | predicted | hub | 42% | 15.2 min | 15.7 min | 8.0% | −0.80%, −0.086 min |

Not like for like: Boston's times are recorded, the others are worked out from live predictions; station, hub and street transfers mean different things in each city's timetable; each city is missing a different share of times ("With times"). The retiming column scores station and street transfers in all three cities (0.4.0, before the hub tier), strict vehicle rule, scheduled change on every eligible connection and actual change on those with times.

So far retiming has gained little on unseen days: one offset per route (all three cities), and ceilings with no vehicle limits for real-delay targets, rider weights and time-of-day offsets (Boston) and single trips moved by up to 3 minutes (Minneapolis, at most 0.11 min per connection). None reached the bar set beforehand. These are results for those cities, dates and levers, not a verdict on retiming. Details: [retiming](https://github.com/graydeon/rotr/blob/main/docs/retiming.md).

## What it does

1. **Reads history into one event log.** One line per vehicle at a stop, the same for every city: Boston from its recorded history (`rotr boston`, `rotr subway`), other agencies from archived live feeds (`rotr feed`), optionally with vehicle positions as a separate kind of time.
2. **Measures waits at transfers.** Scheduled and actual, whole network, by tier: station, hub and street.
3. **Retimes.** One offset per bus route, allowed only if every bus can still reach its next trip; writes a valid timetable. Ceiling experiments (single trips, time-of-day offsets, rider weights) sit behind flags.

## Install

```
pip install rotr              # Python 3.10 or later, no dependencies
pip install "rotr[subway]"    # adds pyarrow, for the subway files and rotr feed
go build ./cmd/rotr-wait ./cmd/rotr-opt    # Go 1.27 or later, from a checkout
```

## Use

```
rotr boston MBTA-Bus-Arrival-Departure-Times_2026-11.csv -o events.tsv.gz
rotr subway 2026-11-*-subway-on-time-performance-v1.parquet -o subway.tsv.gz
rotr feed minneapolis 2026-11-01..2026-11-30 --positions -o msp.tsv.gz
rotr-wait -gtfs FEED.zip events.tsv.gz subway.tsv.gz
rotr-opt run -gtfs FEED.zip -blocks FEED.zip -tune DATES -test DATES \
  -retime retimed.zip events.tsv.gz subway.tsv.gz
```

Where the data comes from and what each command prints is in the docs below.

## Roadmap

1. **An independent trip planner as outside judge** of a retimed timetable.
2. **Chicago.**
3. **Running-time changes**: most of the single-trip gain in Minneapolis looks like one.

More in the [roadmap](https://github.com/graydeon/rotr/blob/main/docs/roadmap.md).

## Docs

- [Boston bus history](https://github.com/graydeon/rotr/blob/main/docs/boston-bus.md)
- [Boston subway history](https://github.com/graydeon/rotr/blob/main/docs/boston-subway.md)
- [New York](https://github.com/graydeon/rotr/blob/main/docs/new-york.md)
- [Minneapolis](https://github.com/graydeon/rotr/blob/main/docs/minneapolis.md)
- [Live feeds](https://github.com/graydeon/rotr/blob/main/docs/live-feed.md)
- [Event log format](https://github.com/graydeon/rotr/blob/main/docs/event-log.md)
- [Waits at transfers](https://github.com/graydeon/rotr/blob/main/docs/waits.md)
- [Retiming](https://github.com/graydeon/rotr/blob/main/docs/retiming.md)
- [Roadmap](https://github.com/graydeon/rotr/blob/main/docs/roadmap.md)
- [Tests and version numbers](https://github.com/graydeon/rotr/blob/main/docs/development.md)

## Licence

MIT. Boston data comes from the MBTA and MassDOT under their own terms. New York data is obtained from the MTA under its terms; the MTA makes no claim about its accuracy and does not endorse ROTR. Minneapolis data comes from Metro Transit: its timetable is public domain under the agency's metadata record ([record and disclaimer](https://github.com/graydeon/rotr/blob/main/docs/minneapolis.md#data-and-terms)); its live feed states no terms.
