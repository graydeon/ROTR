# ROTR

[![PyPI](https://img.shields.io/pypi/v/rotr)](https://pypi.org/project/rotr/)
[![Release](https://github.com/graydeon/rotr/actions/workflows/release.yml/badge.svg)](https://github.com/graydeon/rotr/actions/workflows/release.yml)
[![Python 3.10+](https://img.shields.io/badge/python-3.10%2B-blue)](pyproject.toml)
[![Go](https://img.shields.io/github/go-mod/go-version/graydeon/rotr)](go.mod)
[![Licence: MIT](https://img.shields.io/github/license/graydeon/rotr)](LICENSE)

Route Offset Transfer Retimer.

Measures how long riders wait at transit transfers, and tests whether a fix holds up on days it has not seen. A city's timetable and delay history go in; out come the waits, a retimed timetable that needs no extra vehicles, and a score for it on unseen days. So far the savings are very small.

## Try it

One day of Boston's subway: 21 MB to download, under a minute to run. Needs Python 3.10 or later with venv, git, curl, and Go 1.27 or later (Go 1.21 or later fetches 1.27 itself).

```bash
git clone https://github.com/graydeon/ROTR && cd ROTR
python3 -m venv venv && . venv/bin/activate
pip install ".[subway]"
go build -o . ./cmd/...

curl -fO https://performancedata.mbta.com/lamp/subway-on-time-performance-v1/2026-11-18-subway-on-time-performance-v1.parquet
rotr subway 2026-11-18-subway-on-time-performance-v1.parquet --cache boston -o subway.tsv.gz
./rotr-wait -gtfs boston/20261118.zip subway.tsv.gz
```

The last command prints the waits, in minutes. The first lines of its station table (columns cut here):

```
STATION TRANSFERS
                                     connections     sched    actual     diff   missed
  measured                                22648      4.24      4.78    +0.54    25.6%
```

Counting each connection once, not each rider: the timetable promised a 4.24 minute wait and it took 4.78, and in 25.6% the promised train had left before a rider could reach it. This covers the 34% of connections with every train recorded. Further down are the stations with the most waiting. What each line means: [waits at transfers](https://github.com/graydeon/rotr/blob/main/docs/waits.md).

## Status

Runs on Boston (bus and subway, recorded history), New York (subway and bus) and Minneapolis (bus and light rail), both from archived live feeds.

**In short: ROTR produces timetables that need no extra vehicles, and on days the search has not seen they save very little.** No valid retimed timetable and no holding rule passes every bar set for it.

Waits as they stand, November 2026, every connection the same:

| | Times | Transfers shown | With times | Scheduled wait | Actual wait | Missed |
|---|---|---|---|---|---|---|
| Boston | recorded | station | 60% | 13.3 min | 14.2 min | 14.2% |
| New York | predicted | subway station | 32% | 5.2 min | 5.8 min | 17.9% |
| Minneapolis | predicted | hub | 42% | 15.2 min | 15.7 min | 8.0% |

Not like for like: Boston's times are recorded, the others are worked out from live predictions; station, hub and street transfers mean different things in each city's timetable; each city is missing a different share of times ("With times").

## Held-out results

**Retiming: one offset per bus route, a valid timetable.** Chosen on six November 2026 weekdays, scored on six others. Every kind of transfer (station, hub, street), strict vehicle rule.

| Six unseen days | Boston | New York | Minneapolis |
|---|---|---|---|
| Actual wait, riders who still catch a vehicle | 13.780 → 13.771 min (−0.010) | 11.146 → 11.093 (−0.053) | 15.555 → 15.513 (−0.042) |
| Change if each stranded rider counts as a 60-min wait (180-min) | −0.008 (−0.005) | −0.046 (−0.030) | −0.035 (−0.016) |
| Missed connections | 14.93% → 14.95% | 18.59% → 18.69% | 8.10% → 8.16% |
| Stranded: no later vehicle that day | 2,511 → 2,558 | 49,253 → 52,511 | 5,261 → 5,633 |
| Unseen days with a lower actual wait | 6 of 6 | 6 of 6 | 6 of 6 |
| Connections with times, scored | 1.6 M of 4.2 M (38%) | 24.1 M of 47.9 M (50%) | 2.4 M of 4.5 M (52%) |
| Scheduled wait, all connections (not an unseen test) | −0.11% | −0.23% | −0.77% |
| Bar: −0.25 min, or 1 point fewer missed, and no more stranded | not met | not met | not met |

The scheduled row is not a test on unseen days: both halves run essentially the same timetable, so only the actual rows are.

**Correction (0.6.2):** earlier New York figures left out about half of the subway station connections, because ROTR ignored transfer rules that name a station and lost the direction of trains without a timetable trip. Missed subway connections are 17.9%, not 15.7%. Boston's figures moved slightly with other fixes. The held-out conclusions did not change.

**What works**

- The vehicle rule: in the retimed timetable every bus can still reach its next trip, checked on every handoff.
- The average actual wait falls on every unseen day in all three cities, by up to 4 seconds a connection.
- Holding buses for late riders cuts missed connections. In Minneapolis, on 19 unseen days, a learned rule (up to 180 s, live predictions only) took hub misses from 8.2% to 7.0% and passed the city bar, which counts connections.

**Where it stops**

- **Retiming whole routes** gains far less than the bar and leaves slightly more riders missing a connection or stranded, in all three cities. The gain also depends on what is counted: offsets chosen in 0.4.0 on Minneapolis street transfers save 0.086 min there, yet make hub transfers 0.011 min worse and estimated riders' waits 0.05 min worse on 13 unseen days ([per hub](https://github.com/graydeon/rotr/blob/main/docs/hubs-minneapolis.md), [by riders](https://github.com/graydeon/rotr/blob/main/docs/retiming-riders.md)). Chosen on riders instead, the valid timetable saves 0.001 min per rider.
- **Lifting the vehicle limits** (ceilings, not valid timetables) does not reach the bar either: at most 0.15 min per connection in Boston, 0.11 for single trips moved by up to 3 minutes in Minneapolis (0.18 with vehicle positions mixed in), and 0.23 or 0.16 per estimated rider, depending on the estimate, for offsets by time of day in Minneapolis that do not shorten the day.
- **Retiming from the timetable alone** promises more than arrives. In Minneapolis, single-trip moves chosen that way save 0.33 min on paper and 0.11 on unseen days, with more missed connections and more stranded riders.
- **Broad holding costs riders more than it saves.** With riders estimated from Fall 2024 stop counts and a 2022 survey, not measured, the rule that passed the city bar saves about 2,000 rider-minutes a day and costs about 35,000. Every rule that holds for connections in general costs 6 to 25 times what it saves, and loses in every sensitivity case. A rule of 49 pairs chosen on riders is slightly ahead (+203 rider-minutes a day) and undecided: above zero in 7 of 12 cases, where the bar asks for all 12.
- **Most of the wait is not timing.** Of 11.6 estimated minutes a transferring rider waits in Minneapolis, 7.5 come from how often the two routes run, 3.7 from how they are timed, 0.4 from delays ([where the wait goes](https://github.com/graydeon/rotr/blob/main/docs/where-the-wait-goes.md)).

New York and Minneapolis figures changed in 0.6.1 because the earlier ones came from 0.4.0, which had no hub transfers ([why](https://github.com/graydeon/rotr/blob/main/docs/retiming.md)). These are results for those cities, dates and levers, not a verdict on retiming. Predicted times are a live feed's last prediction, not recorded arrivals. Details: [retiming](https://github.com/graydeon/rotr/blob/main/docs/retiming.md), [holding](https://github.com/graydeon/rotr/blob/main/docs/holding.md), [the bars](https://github.com/graydeon/rotr/blob/main/docs/roadmap.md).

## Reproduce Held-Out Evaluation

From a checkout, in bash, with Python 3.10 or later and Go 1.27 or later. Each city stands alone.

```bash
python3 -m venv venv && . venv/bin/activate
pip install ".[subway]"
go build -o . ./cmd/...

TUNE=2026-11-02,2026-11-03,2026-11-04,2026-11-05,2026-11-16,2026-11-17
TEST=2026-11-18,2026-11-19,2026-11-23,2026-11-24,2026-11-25,2026-11-30
DAYS=$(echo $TUNE,$TEST | tr , ' ')

# Boston: "MBTA Bus Arrival Departure Times 2026" (350 MB, page linked below), November only
curl -fL -o bus-2026.zip https://www.arcgis.com/sharing/rest/content/items/9d8a8cad277545c984c1b25ed10b7d3c/data
unzip -j bus-2026.zip '*_2026-11.csv'
for d in $DAYS; do
  curl -fO https://performancedata.mbta.com/lamp/subway-on-time-performance-v1/$d-subway-on-time-performance-v1.parquet
done
rotr boston MBTA-Bus-Arrival-Departure-Times_2026-11.csv --cache boston -o bus.tsv.gz
rotr subway 2026-11-*-subway-on-time-performance-v1.parquet --cache boston -o subway.tsv.gz
./rotr-opt run $(printf -- '-gtfs %s ' boston/*.zip) -blocks boston/20261102.zip \
  -tune $TUNE -test $TEST -hub -street bus.tsv.gz subway.tsv.gz > boston.txt

# New York
rotr feed nyc-subway $DAYS --cache nyc -o nyc-subway.tsv.gz
rotr feed nyc-bus $DAYS --cache nyc -o nyc-bus.tsv.gz
./rotr-opt run $(printf -- '-gtfs %s ' nyc/gtfs/*.zip) -blocks nyc/gtfs/cfe4d605c586+*.zip \
  -tune $TUNE -test $TEST -hub -street nyc-bus.tsv.gz nyc-subway.tsv.gz > nyc.txt

# Minneapolis
rotr feed minneapolis $DAYS --cache msp -o msp.tsv.gz
./rotr-opt run $(printf -- '-gtfs %s ' msp/gtfs/*.zip) -blocks msp/gtfs/8a0ad60b08de.zip \
  -tune $TUNE -test $TEST -hub -street msp.tsv.gz > msp.txt

grep 'SUMMARY.TEST' boston.txt nyc.txt msp.txt
```

The last line prints the unseen days of the [held-out results](#held-out-results): connections with times, then actual wait, missed (%) and stranded, each before and after.

| | Actual wait | Missed | Stranded | Download | Time | Peak memory |
|---|---|---|---|---|---|---|
| Boston | −0.010 min | +0.02 points | +47 | 0.6 GB | 6 min | 2 GB |
| New York | −0.053 min | +0.10 points | +3,258 | 30 GB | 42 min | 14 GB |
| Minneapolis | −0.042 min | +0.06 points | +372 | 9 GB | 16 min | 3 GB |

Time and memory were measured on an 8-core Ryzen 7 2700X with the files already downloaded; add the download time.

Boston's bus history is on the [MBTA open data portal](https://mbta-massdot.opendata.arcgis.com/datasets/9d8a8cad277545c984c1b25ed10b7d3c); New York and Minneapolis come from the [gtfsrt.io](https://gtfsrt.io) archive. The search is seeded: the same files give the same output. The stranded-rider changes in the table above are (wait × reached + 60 × stranded) / (reached + stranded), before and after, from the ACTUAL lines under TEST DAYS. The Minneapolis holding and rider results are not covered here: they need 50 days of feeds; their commands are in [holding](https://github.com/graydeon/rotr/blob/main/docs/holding.md) and [retiming by riders](https://github.com/graydeon/rotr/blob/main/docs/retiming-riders.md).

## What it does

1. **Reads history into one event log.** One line per vehicle at a stop, the same for every city: Boston from its recorded history (`rotr boston`, `rotr subway`), other agencies from archived live feeds (`rotr feed`), optionally with vehicle positions as a separate kind of time.
2. **Measures waits at transfers.** Scheduled and actual, whole network, by tier: station, hub and street.
3. **Retimes.** One offset per bus route, allowed only if every bus can still reach its next trip; writes a valid timetable. Ceiling experiments (single trips, time-of-day offsets, rider weights) sit behind flags.
4. **Tests holding rules.** Which bus should wait for which late feeder, learned on some days and scored on others, in connections and, given rider estimates, in rider-minutes (`rotr-opt hold`). Writes the rules as a table with the evidence for each (`rotr-opt rules`).

## Install

`rotr`, which writes the event logs, is on PyPI. `rotr-wait` and `rotr-opt`, which read them, are built from a checkout.

```
pip install rotr              # Python 3.10 or later, no dependencies: rotr boston
pip install "rotr[subway]"    # adds pyarrow, for rotr subway and rotr feed
go build -o . ./cmd/...       # Go 1.27 or later: writes ./rotr-wait and ./rotr-opt
```

## Use

```
rotr boston MBTA-Bus-Arrival-Departure-Times_2026-11.csv -o events.tsv.gz
rotr subway 2026-11-*-subway-on-time-performance-v1.parquet -o subway.tsv.gz
rotr feed minneapolis 2026-11-01..2026-11-30 --positions -o msp.tsv.gz
rotr-wait -gtfs FEED.zip events.tsv.gz subway.tsv.gz
rotr-opt run -gtfs FEED.zip -blocks FEED.zip -tune DATES -test DATES \
  -retime retimed.zip events.tsv.gz subway.tsv.gz
rotr-opt hold -gtfs FEED.zip -days DATES -rules RULES.tsv -pred PREDICTIONS.tsv.gz \
  -loads LOADS.tsv.gz -conn-riders RIDERS.tsv msp.tsv.gz
rotr-opt rules -pair-stats PAIRS. -city Minneapolis -days DATES RULES.tsv > TABLE.tsv
```

`FEED.zip` is the timetable `rotr` downloaded into its cache (`~/.cache/rotr`, or `--cache`): `YYYYMMDD.zip` for Boston, `gtfs/*.zip` there for the other cities. If the days span several timetables, repeat `-gtfs` for each. One day of Minneapolis is about 1.2 GB to download, since each day also needs the next day's file.

Where the data comes from and what each command prints is in the docs below.

## Roadmap

1. **An independent trip planner as outside judge** of a retimed timetable.
2. **Chicago.**
3. **Levers not yet tested:** running-time changes, other seasons, holding or rider weights from a survey in a second city.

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
- [Retiming by riders, Minneapolis](https://github.com/graydeon/rotr/blob/main/docs/retiming-riders.md)
- [Where the wait goes](https://github.com/graydeon/rotr/blob/main/docs/where-the-wait-goes.md)
- [Holding, Minneapolis](https://github.com/graydeon/rotr/blob/main/docs/holding.md)
- [Minneapolis, per hub](https://github.com/graydeon/rotr/blob/main/docs/hubs-minneapolis.md)
- [Roadmap](https://github.com/graydeon/rotr/blob/main/docs/roadmap.md)
- [Tests and version numbers](https://github.com/graydeon/rotr/blob/main/docs/development.md)

## Licence

MIT. Boston data comes from the MBTA and MassDOT under their own terms. New York data is obtained from the MTA under its terms; the MTA makes no claim about its accuracy and does not endorse ROTR. Minneapolis data comes from Metro Transit: its timetable is public domain under the agency's metadata record ([record and disclaimer](https://github.com/graydeon/rotr/blob/main/docs/minneapolis.md#data-and-terms)); its live feed states no terms. The rider estimates use the Metropolitan Council's stop boardings and alightings and its 2022 on-board survey, both public domain under the same record's terms; neither is redistributed here.
