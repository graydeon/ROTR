package wait

import (
	"os"
	"testing"
)

const logHead = "service_date\troute\tdirection\ttrip\tstop\tposition\tsched_arrive\tsched_depart\tactual_arrive\tactual_depart\tquality\tagency_trip\n"

// readLog reads the first day of a log made of the given lines.
func readLog(t *testing.T, rows string) ([]Line, error) {
	t.Helper()
	p := t.TempDir() + "/log.tsv"
	if err := os.WriteFile(p, []byte(logHead+rows), 0o644); err != nil {
		t.Fatal(err)
	}
	lr, err := OpenLog(p)
	if err != nil {
		return nil, err
	}
	defer lr.Close()
	return lr.ReadDay(nil, NewNames(), NewNames(), NewNames())
}

func TestUnknownDirection(t *testing.T) {
	for _, x := range []struct {
		in   string
		want int8
	}{{"0", 0}, {"1", 1}, {"", -1}, {"Outbound", -1}} {
		lines, err := readLog(t, "2026-11-18\tr\t"+x.in+"\t\ts\t2\t\t\t130\t130\tpredicted\tk\n")
		if err != nil || len(lines) != 1 {
			t.Fatal(err, len(lines))
		}
		if lines[0].Dir != x.want {
			t.Errorf("direction %q read as %d, want %d", x.in, lines[0].Dir, x.want)
		}
	}
}

// A train with no timetable trip runs s1 to s3, its lines out of order in the log: it can be caught at s1
// and s2, not at s3, where it ends, as the timetable's trips do. A train last recorded at s2 went on from
// there. A detour stop of a trip that is in the timetable is not its end.
func TestRunEnds(t *testing.T) {
	lines, err := readLog(t, "2026-11-18\tr\t0\t\ts3\t\t\t\t300\t300\tpredicted\tx\n"+
		"2026-11-18\tr\t0\t\ts1\t\t\t\t100\t100\tpredicted\tx\n"+
		"2026-11-18\tr\t0\t\ts2\t\t\t\t200\t200\tpredicted\tx\n"+
		"2026-11-18\tr\t0\tt\ta\t1\t10\t10\t10\t10\tmeasured\ty\n"+
		"2026-11-18\tr\t0\tt\ts3\t2\t90\t90\t90\t90\tmeasured\ty\n"+
		"2026-11-18\tr\t0\t\ts2\t\t\t\t250\t250\tpredicted\tz\n"+
		"2026-11-18\tr\t0\t\td\t\t\t\t50\t50\tmeasured\ty\n")
	if err != nil {
		t.Fatal(err)
	}
	_, act, _ := departures(lines, []int32{2})
	got := map[int32]bool{}
	for _, ds := range act {
		for _, d := range ds {
			got[d.t] = true
		}
	}
	for at, want := range map[int32]bool{10: true, 50: true, 90: false, 100: true, 200: true, 250: true, 300: false} {
		if got[at] != want {
			t.Errorf("departure at %d: %v, want %v", at, got[at], want)
		}
	}
}
