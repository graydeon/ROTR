package wait

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// None marks an empty time.
const None = -1 << 31

// Quality of a log line. Predicted (a live feed's last prediction before the stop was passed)
// is used like Measured; reports name which of the two they read. Positioned (the first vehicle
// position near the stop) is read as Missing unless UsePositions is set.
const (
	Measured int8 = iota
	Estimated
	Missing
	Predicted
	Positioned
)

// Kinds names the qualities, by value.
var Kinds = [...]string{"measured", "estimated", "missing", "predicted", "positioned"}

// UsePositions makes positioned lines count as observed. Off, they are read as missing and counted in
// PositionedIgnored, so a run never mixes them in without saying so.
var (
	UsePositions      bool
	PositionedIgnored int64
)

// Line is one line of the event log: a vehicle at a stop.
type Line struct {
	Route, Stop, Trip int32 // interned; Trip is -1 when the line has no timetable trip
	Dir, Q            int8
	Last              bool // the last stop recorded of a vehicle run with no timetable trip
	Pos               int32
	SA, SD, AA, AD    int32 // seconds since the start of the service day, or None
}

// Names interns the strings of the logs so a day of lines stays small.
type Names struct {
	ids  map[string]int32
	list []string
}

func NewNames() *Names { return &Names{ids: map[string]int32{}} }

func (n *Names) ID(b []byte) int32 {
	if id, ok := n.ids[string(b)]; ok {
		return id
	}
	s := string(b)
	n.ids[s] = int32(len(n.list))
	n.list = append(n.list, s)
	return n.ids[s]
}

func (n *Names) Lookup(s string) (int32, bool) { id, ok := n.ids[s]; return id, ok }
func (n *Names) Name(id int32) string          { return n.list[id] }
func (n *Names) Len() int                      { return len(n.list) }

// LogReader reads one event log, a service day at a time. Each log must be in date order,
// as the adapters write it.
type LogReader struct {
	name  string
	sc    *bufio.Scanner
	c     io.Closer
	col   map[string]int
	next  []byte // the first line of the next day, already read
	Date  string
	Lines int
}

func OpenLog(path string) (*LogReader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		if r, err = gzip.NewReader(f); err != nil {
			return nil, err
		}
	}
	lr := &LogReader{name: path, sc: bufio.NewScanner(r), c: f, col: map[string]int{}}
	lr.sc.Buffer(make([]byte, 1<<20), 1<<20)
	if !lr.sc.Scan() {
		if err := lr.sc.Err(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return nil, fmt.Errorf("%s: empty", path)
	}
	for i, h := range strings.Split(lr.sc.Text(), "\t") {
		lr.col[h] = i
	}
	for _, c := range []string{"service_date", "route", "direction", "trip", "stop", "position",
		"sched_arrive", "sched_depart", "actual_arrive", "actual_depart", "quality"} {
		if _, ok := lr.col[c]; !ok {
			return nil, fmt.Errorf("%s: no column %s", path, c)
		}
	}
	lr.advance()
	if err := lr.sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return lr, nil
}

func (lr *LogReader) advance() {
	lr.next, lr.Date = nil, ""
	if lr.sc.Scan() {
		lr.next = append([]byte(nil), lr.sc.Bytes()...)
		lr.Date = string(field(lr.next, lr.col["service_date"]))
	}
}

func (lr *LogReader) Close() error { return lr.c.Close() }

// ReadDay appends the lines of the reader's current day to out and moves to the next day.
func (lr *LogReader) ReadDay(out []Line, routes, stops, trips *Names) ([]Line, error) {
	day := lr.Date
	c := lr.col
	cols := [...]int{c["route"], c["direction"], c["trip"], c["stop"], c["position"],
		c["sched_arrive"], c["sched_depart"], c["actual_arrive"], c["actual_depart"], c["quality"]}
	run, hasRun := c["agency_trip"]
	type end struct{ line, t int32 }
	last := map[string]end{} // each vehicle run's latest line, by its id in the feed
	var f [10][]byte
	for lr.next != nil && lr.Date == day {
		splitInto(lr.next, cols[:], f[:])
		l := Line{Route: routes.ID(f[0]), Stop: stops.ID(f[3]), Trip: -1}
		l.Dir = direction(f[1])
		if len(f[2]) > 0 {
			l.Trip = trips.ID(f[2])
		}
		for i, x := range [...]*int32{&l.Pos, &l.SA, &l.SD, &l.AA, &l.AD} {
			b := f[4+i]
			if len(b) == 0 {
				if i > 0 {
					*x = None
				}
				continue
			}
			v, err := strconv.ParseInt(string(b), 10, 32)
			if err != nil {
				return out, fmt.Errorf("%s line %d: %q is not a whole number", lr.name, lr.Lines+2, b)
			}
			*x = int32(v)
		}
		switch string(f[9]) {
		case "measured":
			l.Q = Measured
		case "estimated":
			l.Q = Estimated
		case "missing":
			l.Q = Missing
		case "predicted":
			l.Q = Predicted
		case "positioned":
			l.Q = Positioned
			if !UsePositions {
				l.Q, l.AA, l.AD = Missing, None, None
				PositionedIgnored++
			}
		default:
			return out, fmt.Errorf("%s: quality %q", lr.name, f[9])
		}
		if id := field(lr.next, run); hasRun && len(id) > 0 {
			t := or(or(l.AD, l.AA), or(l.SD, l.SA))
			if e, ok := last[string(id)]; !ok || t >= e.t {
				last[string(id)] = end{int32(len(out)), t}
			}
		}
		out = append(out, l)
		lr.Lines++
		if !lr.sc.Scan() {
			lr.next, lr.Date = nil, ""
			break
		}
		lr.next = append(lr.next[:0], lr.sc.Bytes()...)
		if d := field(lr.next, c["service_date"]); string(d) != day {
			if string(d) < day {
				return out, fmt.Errorf("%s: %s after %s, the log must be in date order", lr.name, d, day)
			}
			lr.Date = string(d)
		}
	}
	for _, e := range last {
		out[e.line].Last = out[e.line].Trip < 0
	}
	return out, lr.sc.Err()
}

func field(b []byte, i int) []byte {
	for ; i > 0; i-- {
		j := bytes.IndexByte(b, '\t')
		if j < 0 {
			return nil
		}
		b = b[j+1:]
	}
	if j := bytes.IndexByte(b, '\t'); j >= 0 {
		return b[:j]
	}
	return b
}

// splitInto puts the columns cols of a tab separated line into out.
func splitInto(b []byte, cols []int, out [][]byte) {
	var all [24][]byte
	n := 0
	for n < len(all) {
		j := bytes.IndexByte(b, '\t')
		if j < 0 {
			all[n] = b
			n++
			break
		}
		all[n] = b[:j]
		b = b[j+1:]
		n++
	}
	for i, c := range cols {
		out[i] = nil
		if c < n {
			out[i] = all[c]
		}
	}
}

// direction is -1 when the log does not give 0 or 1, so that a train of unknown direction is not taken
// for one of direction 0.
func direction(b []byte) int8 {
	if len(b) == 1 && (b[0] == '0' || b[0] == '1') {
		return int8(b[0] - '0')
	}
	return -1
}

// Observed is true for a time read from the vehicle's record or inferred from a live feed (measured,
// predicted, or positioned when UsePositions is set), as opposed to estimated or missing. Reports say
// which kinds a run held.
func Observed(q int8) bool { return q == Measured || q == Predicted || q == Positioned }
