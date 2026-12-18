# Event log

Tab separated, one header line, one line per vehicle at a stop. `.gz` output is compressed.

| Field | |
|---|---|
| city | `boston` |
| service_date | The service day, not the calendar day. |
| route, direction | Timetable route id and direction id. |
| trip | Timetable trip id. Empty when the line could not be matched. |
| stop, position | Stop id and its `stop_sequence` in the trip. |
| sched_arrive, sched_depart | Seconds since the start of the service day. |
| actual_arrive, actual_depart | Same unit. Boston bus history records one time per timing stop: a departure, or an arrival at the last stop. The subway has both. |
| vehicle | Subway: LAMP's vehicle id. Bus: empty, not published. |
| quality | `measured` where recorded, `estimated` between two bus timing stops (delay interpolated by schedule), `predicted` from a live feed (the last prediction before the stop was passed; see [live feeds](live-feed.md)), `missing` otherwise. Reports keep `predicted` apart from `measured`. |
| timetable_version | `feed_version` of the timetable the line was matched against. |
| agency_trip | The source's own trip id (bus `half_trip_id`, subway realtime `trip_id`), for tracing a line back. |
