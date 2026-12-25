"""A made-up subway for tests/test_feed.py, in the shape of the New York subway's archived live feed.

No row comes from an agency. One line, X, 12 stops two minutes apart, a train each way every 10 minutes
from 10:30 p.m. to 12:20 a.m. of service day 2026-11-18, all in the next UTC day's file. As in New York:
the feed gives no direction, stop sequence or vehicle; its trip ids are the tail of the timetable's, some
without the path at the end; some trains are not in the timetable; the first stop shows the scheduled time
until the train leaves; a train can leave the feed before its last stops.
"""
import json
import os

import pyarrow as pa
import pyarrow.parquet as pq

DAY, NEXT, OTHER = "20261118", "2026-11-19", "20261117"
ZERO = 1794978000  # 2026-11-18 00:00 in New York
STOPS = 12
RUN = 120  # seconds between stops
URL = "http://web.mta.info/developers/data/nyct/subway/google_transit.zip"  # the name the adapter asks for


def hms(s):
    return f"{s // 3600:02}:{s // 60 % 60:02}:{s % 60:02}"


def tail(start, way, path="01R"):
    """Trip id as New York writes it: the start in hundredths of a minute, line, direction, path."""
    return f"{start * 100 // 60:06}_X..{way}{path}"


def stop(way, i):
    return f"X{i + 1 if way == 'S' else STOPS - i:02}{way}"


def snapshots(rid, way, start, late, gone, date=DAY):
    """Rows of one train, every 30 s: its stops still ahead. Predictions are too late by a tenth of the time
    left, so only the last one is right. gone: the stop it is heading for when it leaves the feed."""
    out = []
    for now in range(start - 600, start + late + gone * RUN, 30):
        for i in range(STOPS):
            due = start + late + i * RUN
            if due < now:
                continue
            t = start if i == 0 and now < start else due + (due - now) // 10
            out.append((ZERO + now, rid, "X", None, date, None, stop(way, i), ZERO + t, ZERO + t, None, 0, None))
    return out


def write(cache):
    """The cache rotr feed would have downloaded."""
    trips, times, live = [], [], []
    for k, start in enumerate(range(81000, 87601, 600)):
        for way in "NS":
            tid = "MADEUP-Weekday-00_" + tail(start, way)
            trips.append(("X", "Weekday", tid, "10"[way == "N"]))
            times += [(tid, hms(start + i * RUN), hms(start + i * RUN), stop(way, i), str(i + 1)) for i in range(STOPS)]
            if k == 4:
                continue  # not in the feed
            live += snapshots(tail(start, way, "" if k % 3 == 1 else "01R"), way, start, (k % 4) * 45,
                              7 if k == 6 else STOPS)
    for way in "NS":  # not in the timetable; and the same train a day earlier
        live += snapshots(tail(83700, way), way, 83700, 20, STOPS)
        live += snapshots(tail(81000, way), way, 81000, 500, STOPS, OTHER)

    def table(path, cols, rows, types=None):
        os.makedirs(os.path.dirname(path), exist_ok=True)
        types = types or [pa.string()] * len(cols)
        pq.write_table(pa.table({c: pa.array([r[i] for r in rows], t) for i, (c, t) in enumerate(zip(cols, types))}), path)

    digest = "v1:" + "0123456789abcdef" * 4
    gtfs = os.path.join(cache, "schedules", digest.replace(":", "-"))
    for name, cols, rows in (
            ("agency", "agency_id agency_name agency_url agency_timezone",
             [("made-up", "Made-up Subway", "http://example.org", "America/New_York")]),
            ("calendar", "service_id monday tuesday wednesday thursday friday saturday sunday start_date end_date",
             [("Weekday", *"1111100", "20261101", "20270515"), ("Sunday", *"0000001", "20261101", "20270515")]),
            ("calendar_dates", "service_id date exception_type", [("Sunday", "20261126", "1"), ("Weekday", "20261126", "2")]),
            ("trips", "route_id service_id trip_id direction_id",
             trips + [("X", "Sunday", "MADEUP-Sunday-00_" + tail(81000, "S"), "1")]),
            ("stop_times", "trip_id arrival_time departure_time stop_id stop_sequence",
             times + [("MADEUP-Sunday-00_" + tail(81000, "S"), "22:30:00", "22:30:00", "X01S", "1")]),
            ("routes", "route_id agency_id route_short_name route_type", [("X", "made-up", "X", "1")]),
            ("stops", "stop_id stop_name stop_lat stop_lon location_type parent_station",
             [(f"X{i:02}{w}", f"Stop {i}", f"{i / 100:.2f}", "0.00", "", f"X{i:02}") for i in range(1, STOPS + 1) for w in "NS"]),
            ("transfers", "from_stop_id to_stop_id transfer_type min_transfer_time", []),
            ("feed_info", "feed_publisher_name feed_start_date feed_end_date feed_version",
             [("Made-up Subway", "20261101", "20270515", "made-up-1")])):
        table(os.path.join(gtfs, name + ".parquet"), cols.split(), rows)
    open(os.path.join(gtfs, "directions.parquet.404"), "w").close()

    cols = ("feed_timestamp trip_id route_id direction_id start_date stop_sequence stop_id arrival_time "
            "departure_time vehicle_id schedule_relationship stop_schedule_relationship").split()
    s, u4, i4, i8 = pa.string(), pa.uint32(), pa.int32(), pa.int64()
    types = [pa.uint64(), s, s, u4, s, u4, s, i8, i8, s, i4, i4]
    for day, rows in (("2026-11-18", []), (NEXT, sorted(live, key=lambda r: r[0]))):
        table(os.path.join(cache, "rt", "trip_updates", day, "made-up.parquet"), cols, rows, types)

    for name, data in (
            ("inventory.json", [dict(base64url="made-up", agency_id="mta", system_id="subway-x",
                                     feed_type="trip_updates", date_max="2026-12-16")]),
            ("schedules.json", [dict(schedule_url=URL, base64url="made-up", versions=[dict(
                _feed_digest=digest, date_retrieved="2026-10-29T05:43:51Z", feed_start_date="20261101")])])):
        with open(os.path.join(cache, name), "w") as f:
            json.dump(data, f)
