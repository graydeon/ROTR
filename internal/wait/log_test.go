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
