# New York

Subway and bus, November 2026, from the MTA's live feeds as archived by [gtfsrt.io](https://gtfsrt.io). Times are `predicted`: the last prediction before a stop was passed (see [live feeds](live-feed.md)), not recorded arrivals.

The data was obtained from the MTA. The MTA does not endorse ROTR and makes no claim about the accuracy of the data or of anything derived from it here.

```
rotr feed nyc-subway 2026-11-01..2026-11-30 -o nyc-subway-2026-11.tsv.gz
rotr feed nyc-bus 2026-11-01..2026-11-30 -o nyc-bus-2026-11.tsv.gz
```

## Against an independent record

[subwaydata.nyc](https://subwaydata.nyc) publishes subway arrival times worked out from the same feed by the same method. It is another inference from the same predictions, not ground truth, so agreement checks the code, not the method.

16 to 22 November 2026, every trip and stop both have (1,375,759):

| ROTR minus subwaydata.nyc | |
|---|---|
| Median | 0 s |
| p90 of the absolute difference | 5 s |
| Within 30 s | 98.0% |
| Only in ROTR | 1.8% of trip-stops on either side |
| Only in subwaydata.nyc | 0.9%, after leaving out their times that were still in the future when the stop left the feed, and platform ids that differ only in the direction letter |

## Matching the timetable

| | Trips in the feed | Matched to the timetable | No scheduled time |
|---|---|---|---|
| Subway | 242,170 | 72.5% | 27.5% |
| Bus | 1,448,837 | 98.6% | 1.4% |

The MTA runs much of the subway on a supplemented timetable for planned work. The archive keeps only the base timetable, so 27.5% of subway trains match no trip in it. They stay in the log with no scheduled time. **Scheduled subway waits below are from the base timetable only.** Those trains still count as departures a rider can catch.

## Waits at transfers

Every day of November 2026. Station transfers are subway to subway (no bus stop has a parent station in the MTA timetable). The bus timetable marks no stations, so it gets the hub tier: stops within 150 m of timing points of two or more routes (2,154 hub stops; subway stations are in a separate timetable, so they do not make bus stops hubs). Street transfers are any other two routes within 250 m.

| | Station | Hub (bus) | Street |
|---|---|---|---|
| Connections with predicted times | 7,263,158 (31.8% of scheduled) | 22,962,634 (50.4%) | 74,085,435 (44.9%) |
| Scheduled wait | 5.15 min | 10.67 min | 10.64 min |
| Actual wait | 5.77 min | 11.85 min | 11.89 min |
| Missed connections | 17.9% | 18.1% | 17.9% |
| Onto routes every 15 min or less often (every scheduled connection) | 10.5% | 56.1% | 48.4% |

**Correction (0.6.2):** up to 0.6.1 ROTR ignored New York transfer rules that name a station and lost the direction of trains without a timetable trip, so about half of the subway station connections were missing. The table above is from 0.6.2; the station column read 3,839,152 connections, 5.34 and 5.79 min, 15.7% missed.

19.9% of scheduled station connections are dropped by the 60-minute limit (Boston: 5.2%). Checked on 18 November: they are onto routes that call at a stop only part of the day, such as late-night locals (2, 4, A, D, E, N), peak-direction expresses (FX, 6X, 7X, Z) and a few W trips. A route seen at a stop that day counts as a possible transfer there, so the share is large; the averages are not affected.

Settings as in [waits](waits.md): ready = arrival + walk + 30 s; waits over 60 min dropped.

## Retiming

One offset per bus route, subway fixed, scored on station and street transfers (`rotr-opt run -street`, 0.4.0, before the hub tier). Offsets chosen on 2, 3, 4, 5, 16 and 17 November, tested on 18, 19, 23, 24, 25 and 30 November, as for Boston. 345 bus routes, 7.2 million connections a day.

| Test days | Strict vehicle rule | No vehicle limits (reference only) |
|---|---|---|
| Scheduled wait | 8.769 to 8.749 min (-0.23%) | 8.769 to 8.726 min (-0.49%) |
| Actual wait, predicted connections | 11.18 to 11.13 min | 11.21 to 11.09 min |
| Missed connections | 18.58% to 18.69% | 18.61% to 18.76% |
| Stranded riders, six days | 43,133 to 47,298 | 40,750 to 45,687 |

The actual wait leaves stranded riders out. With each counted as a 60-minute wait, the strict timetable saves 0.046 min, not 0.056. It does not meet the [bar](roadmap.md). The figures of this section are from 0.4.0 and were not run again with the 0.6.2 fixes, which affect them. Scored on all transfers, hub ones too, 0.6.2 saves 0.053 min ([three cities](retiming.md)).

Boston with the same rule and days: -0.11% (strict) and -0.49% (no limits) of scheduled wait.
