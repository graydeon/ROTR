# Minneapolis

Metro Transit (Minneapolis and Saint Paul), bus and light rail, from its live feed as archived by [gtfsrt.io](https://gtfsrt.io). Times are `predicted` (see [live feeds](live-feed.md)), and with `--positions` also `positioned`. None is a recorded arrival.

## Data and terms

Data from Metro Transit, a service of the Metropolitan Council.

- **Timetable (GTFS):** public domain. The agency's metadata record says, under access constraints, that the dataset is public domain under the Minnesota Government Data Practices Act (Minnesota Statutes Chapter 13). The record asks that anyone passing the data on include the record and its disclaimer. A copy is kept beside the test fixture: [tests/fixture/feed/msp/metro-transit-gtfs-metadata.html](https://github.com/graydeon/rotr/blob/main/tests/fixture/feed/msp/metro-transit-gtfs-metadata.html) (from the Minnesota Geospatial Commons, archived 2025-05-20).
- **Live feed (GTFS-realtime):** Metro Transit states no terms for it.
- **Stop boardings and alightings** (Metropolitan Council, "Transit Stops Boardings and Alightings", Minnesota Geospatial Commons id `us-mn-state-metc-trans-stop-boardings-alightings`, read 2026-12-21): public domain under the same Act, with the same disclaimer. Average weekday boardings and alightings per stop, route and direction, with the scheduled trips there; the most recent data are for Fall 2024, from automatic passenger counters on buses and fare systems on rail, with unusual days left out. Its record says it shows stop-level patterns only and cannot be summed to route or system ridership.
- **On-board survey** (Metropolitan Council, "Travel Behavior Inventory (TBI) 2022 Transit On Board Survey", id `us-mn-state-metc-society-tbi-transit-onboard2022`, read 2026-12-21): public domain under the same Act, with the same disclaimer. 21,278 weekday records from April to December 2022, weighted to riders: the route ridden, the stops boarded and left, and the routes ridden before and after.

ROTR uses the last two only for the [rider estimates](holding.md#counting-riders) on the holding page and in [retiming by riders](retiming-riders.md). Neither is redistributed here.

The record's disclaimer, in full:

> NOTICE: The Geographic Information System (GIS) Data to which this notice is attached are made available pursuant to the Minnesota Government Data Practices Act (Minnesota Statutes Chapter 13). THE GIS DATA ARE PROVIDED TO YOU AS IS AND WITHOUT ANY WARRANTY AS TO THEIR PERFORMANCE, MERCHANTABILITY, OR FITNESS FOR ANY PARTICULAR PURPOSE. The GIS Data were developed by the Metropolitan Council for its own internal business purposes. The Metropolitan Council does not represent or warrant that the GIS Data or the data documentation are error-free, complete, current, or accurate. You are responsible for any consequences resulting from your use of the GIS Data or your reliance on the GIS Data. You should consult the data documentation for this particular GIS Data to determine the limitations of the GIS Data and the precision with which the GIS Data may depict distance, direction, location, or other geographic features. If you transmit or provide the GIS Data (or any portion of it) to another user, it is recommended that the GIS Data include a copy of this disclaimer and this metadata.

Metro Transit does not endorse ROTR.

```
rotr feed minneapolis 2026-11-01..2026-11-30 -o minneapolis-2026-11.tsv.gz
rotr feed minneapolis 2026-11-18 --positions -o msp.tsv.gz
```

Trips matched to the timetable: 100.0% in November. About a fifth of stop visits are marked "no data" in the feed (University of Minnesota campus routes entirely). Positions fill most of them: on 18 November, predicted 72.0% of visits, with positions 85.9%.

## Transfers

The timetable marks no stations (its 30 parent stations each serve one route), so ROTR uses the hub tier: rail stops and stops within 150 m of one, and timing points with timing points of two or more routes within 150 m. 726 hub stops; the rule finds 46 of the 47 stops named "Transit Center". Street transfers (within 250 m, corridor rule) are the second tier. See [waits](waits.md).

**November 2026, every day, predicted times:**

| | Hub | Street |
|---|---|---|
| Connections with predicted times | 4,615,222 (41.5% of scheduled) | 5,033,157 (44.9%) |
| Scheduled wait | 15.21 min | 15.04 min |
| Actual wait | 15.65 min | 15.55 min |
| Missed connections | 8.0% | 8.5% |
| Onto routes every 15 min or less often (every scheduled connection) | 81.8% | 80.8% |

## Retiming

**One offset per bus route** (0.4.0, street transfers before the hub tier existed; strict vehicle rule; tuned 2, 3, 4, 5, 16, 17 November, tested 18, 19, 23, 24, 25, 30 November): scheduled wait 14.68 to 14.57 min (−0.80%), actual 15.62 to 15.53 min (−0.086) on predicted connections (53% of eligible), missed 8.06% to 8.18%, stranded 3,848 to 4,248 over the six days. The actual wait leaves stranded riders out; with each counted as a 60-minute wait the gain is 0.076. On hub transfers the same offsets are 0.011 min worse ([per hub](hubs-minneapolis.md)), and 0.05 min worse per estimated rider ([by riders](retiming-riders.md#earlier-results-counted-in-riders)). Chosen and scored on all transfers, hub ones too, 0.6.1 saves 0.042 min ([three cities](retiming.md)). Neither meets the [bar](roadmap.md).

**Single trips, ceiling** (`rotr-opt trips`): see [retiming](retiming.md#single-trips). The most found on days the search had not seen is 0.11 min per connection, below the bar. A search that sees only the timetable, no delays, finds the same 0.11.

**By riders:** [retiming by riders](retiming-riders.md). Weighting connections by estimated riders does not reach the rider bar: 0.001 min per transferring rider for a valid timetable, 0.056 for the ceiling.

**Where the wait goes:** [the split](where-the-wait-goes.md) into walk, headway, timing and delay, and what all timing changes together could save at most.

**Per hub:** [Minneapolis, per hub](hubs-minneapolis.md). Single-trip moves spread a small gain over most hubs; one offset per route trades between hubs, saving a minute or more at 9 and losing a quarter of a minute or more at 33.
