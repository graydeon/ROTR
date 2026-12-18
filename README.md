# ROTR

[![PyPI](https://img.shields.io/pypi/v/rotr)](https://pypi.org/project/rotr/)
[![Release](https://github.com/graydeon/rotr/actions/workflows/release.yml/badge.svg)](https://github.com/graydeon/rotr/actions/workflows/release.yml)
[![Python 3.10+](https://img.shields.io/badge/python-3.10%2B-blue)](pyproject.toml)
[![Go](https://img.shields.io/github/go-mod/go-version/graydeon/rotr)](go.mod)
[![Licence: MIT](https://img.shields.io/github/license/graydeon/rotr)](LICENSE)

Route Offset Transfer Retimer.

How much transfer waiting can a transit network remove by sliding whole routes a few minutes earlier or later, with no extra vehicles? ROTR measures the waiting from recorded arrivals, searches for better offsets, and checks the answer on days it has not seen.

## First result: Boston, November 2026

| | |
|---|---|
| Wait at a station transfer | 13.3 min scheduled, 14.2 min actual |
| Connections missed | 14.2% |
| Removed by retiming, within vehicle limits | 0.2% of scheduled waiting; about half a second per connection against real delays |

Almost nothing can be gained by one offset per route, and an exact solver agrees on a 14-route sub-network. How that was measured and checked: [waits](https://github.com/graydeon/rotr/blob/main/docs/waits.md), [retiming](https://github.com/graydeon/rotr/blob/main/docs/retiming.md).

## What it does

1. **Reads history into one event log.** One line per vehicle at a stop, the same format for every city. Boston bus and subway from recorded history; New York subway and bus from archived live feeds ([live feeds](https://github.com/graydeon/rotr/blob/main/docs/live-feed.md)).
2. **Measures waits at transfers.** Scheduled and actual, for the whole network.
3. **Retimes routes.** One offset per bus route, allowed only if every bus can still reach its next trip. Writes a valid timetable.

## Install

```
pip install rotr              # Python 3.10 or later, no dependencies
pip install "rotr[subway]"    # adds pyarrow for the subway files
go build ./cmd/rotr-wait ./cmd/rotr-opt    # Go 1.27 or later, from a checkout
```

## Use

```
rotr boston MBTA-Bus-Arrival-Departure-Times_2026-11.csv -o events.tsv.gz
rotr subway 2026-11-*-subway-on-time-performance-v1.parquet -o subway.tsv.gz
rotr-wait -gtfs FEED.zip events.tsv.gz subway.tsv.gz
rotr-opt run -gtfs FEED.zip -blocks FEED.zip -tune DATES -test DATES \
  -retime retimed.zip events.tsv.gz subway.tsv.gz
```

Where the data comes from and what each command prints is in the docs below.

## Roadmap

Ceilings measured with no vehicle limits, for Boston bus routes on 12 November 2026 weekdays: aiming at real delays and missed connections, rider weights, an offset per time of day, and all three together. None reached the bar set beforehand ([results](docs/retiming.md#ceiling-tests)).

1. **An independent trip planner as outside judge.**
2. **New York and Chicago.**

More in the [roadmap](https://github.com/graydeon/rotr/blob/main/docs/roadmap.md).

## Docs

- [Boston bus history](https://github.com/graydeon/rotr/blob/main/docs/boston-bus.md)
- [Boston subway history](https://github.com/graydeon/rotr/blob/main/docs/boston-subway.md)
- [New York](https://github.com/graydeon/rotr/blob/main/docs/new-york.md)
- [Event log format](https://github.com/graydeon/rotr/blob/main/docs/event-log.md)
- [Waits at transfers](https://github.com/graydeon/rotr/blob/main/docs/waits.md)
- [Retiming](https://github.com/graydeon/rotr/blob/main/docs/retiming.md)
- [Roadmap](https://github.com/graydeon/rotr/blob/main/docs/roadmap.md)
- [Tests and version numbers](https://github.com/graydeon/rotr/blob/main/docs/development.md)

## Licence

MIT. Boston data comes from the MBTA and MassDOT under their own terms. New York data is obtained from the MTA under its terms; the MTA makes no claim about its accuracy and does not endorse ROTR.
