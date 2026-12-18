"""Read a GTFS timetable: which trips run on a date, and when they reach each stop."""
import csv
import datetime
import io
import os
import zipfile

DAYS = ("monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday")


def read(path, name, *cols):
    """Yield the named columns of one GTFS file as tuples. path is a zip or a folder."""
    if os.path.isdir(path):
        file = os.path.join(path, name)
        if not os.path.exists(file):
            return
        f = open(file, encoding="utf-8-sig", newline="")
    else:
        z = zipfile.ZipFile(path)
        if name not in z.namelist():
            return
        f = io.TextIOWrapper(z.open(name), encoding="utf-8-sig", newline="")
    with f:
        rows = csv.reader(f)
        head = next(rows)
        idx = [head.index(c) if c in head else None for c in cols]
        for row in rows:
            yield tuple(row[i] if i is not None and i < len(row) else "" for i in idx)


def seconds(t):
    """'25:15:00' -> 90900, '' -> None."""
    if not t:
        return None
    h, m, s = t.split(":")
    return int(h) * 3600 + int(m) * 60 + int(s)


def active_services(path, dates):
    """{date: set of service_ids running that day}, dates as YYYYMMDD."""
    days = {d: set() for d in dates}
    weekday = {d: datetime.date(int(d[:4]), int(d[4:6]), int(d[6:])).weekday() for d in dates}
    for row in read(path, "calendar.txt", "service_id", *DAYS, "start_date", "end_date"):
        sid, flags, start, end = row[0], row[1:8], row[8], row[9]
        for d in dates:
            if start <= d <= end and flags[weekday[d]] == "1":
                days[d].add(sid)
    for sid, d, kind in read(path, "calendar_dates.txt", "service_id", "date", "exception_type"):
        if d in days:
            (days[d].add if kind == "1" else days[d].discard)(sid)
    return days


class Trip:
    __slots__ = ("id", "routes", "direction", "service", "block", "stops", "times")

    def __init__(self, tid, route, direction, service, block):
        self.id, self.routes, self.direction, self.service, self.block = tid, [route], direction, service, block
        self.stops = []  # (stop_sequence, stop_id, arrive, depart), in order
        self.times = {}  # stop_id -> scheduled times at that stop


class Timetable:
    """The trips of one feed that run on the given dates, for the given route types."""

    def __init__(self, path, dates, route_types=("3",)):  # route_types None: every route
        self.version = next((v for v, in read(path, "feed_info.txt", "feed_version")), "")
        self.routes = {r: short for r, short, kind in read(path, "routes.txt", "route_id", "route_short_name", "route_type")
                       if route_types is None or kind in route_types}
        self.directions = {(r, name): d for r, d, name in read(path, "directions.txt", "route_id", "direction_id", "direction")}
        services = active_services(path, dates)
        wanted = set().union(*services.values())
        self.trips = {}
        for tid, route, sid, d, block in read(path, "trips.txt", "trip_id", "route_id", "service_id", "direction_id", "block_id"):
            if route in self.routes and sid in wanted:
                self.trips[tid] = Trip(tid, route, d, sid, block)
        for added, tid in read(path, "multi_route_trips.txt", "added_route_id", "trip_id"):
            if tid in self.trips:
                self.trips[tid].routes.append(added)
        for tid, seq, stop, arr, dep in read(path, "stop_times.txt", "trip_id", "stop_sequence", "stop_id", "arrival_time", "departure_time"):
            t = self.trips.get(tid)
            if t:
                t.stops.append((int(seq), stop, seconds(arr), seconds(dep)))
        for t in self.trips.values():
            t.stops.sort()
            for _, stop, arr, dep in t.stops:
                t.times.setdefault(stop, []).extend(x for x in {arr, dep} if x is not None)
        self.on = {d: [t for t in self.trips.values() if t.service in services[d]] for d in dates}
