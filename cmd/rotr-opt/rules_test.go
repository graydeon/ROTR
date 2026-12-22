package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graydeon/rotr/internal/wait"
)

func TestWriteRules(t *testing.T) {
	dir := t.TempDir()
	put := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	head := "stop\tfrom_route\tto_route\tperiod\tdays_fired\tholds\thold_s\tconnections\tgain_s\n"
	stats := put("pairs", "")
	put("pairs60", head+"S1\t10\t20\t0\t12\t15\t600\t40\t9000\n")
	put("pairs120", head+"S1\t10\t20\t0\t13\t16\t900\t40\t9900\nS2\t11\t21\t4\t2\t2\t90\t9\t-180\n")
	// two maximum holds: each rule takes the evidence of its own; extra columns are ignored
	rs := put("rules.tsv", "stop\tfrom_route\tto_route\tperiod\tmax_hold_s\textra\nS1\t10\t20\t0\t60\tx\nS2\t11\t21\t4\t120\tx\n")
	var b strings.Builder
	if err := writeRules(&b, rs, stats, "testville", "2026-01-06,2026-01-05"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# Holding rules, testville: 2 rules\n", "2 tune days, 2026-01-05 to 2026-01-06", "first-order estimate", "riders already on board is not counted", "counts as 180 min",
		"\nS1\t10\t20\tbefore 09:00\t60\t12\t15\t150.0\t10.0\t15.00\nS2\t11\t21\tafter 18:30\t120\t2\t2\t-3.0\t1.5\t-2.00\n",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in\n%s", want, b.String())
		}
	}
	// statistics with rider estimates: 600 s held delaying 3,000 rider-seconds, 9,000 rider-seconds of wait saved
	put("r60", head[:len(head)-1]+"\trider_wait_saved_s\trider_delay_s\n"+"S1\t10\t20\t0\t12\t15\t600\t40\t9000\t9000\t3000\n")
	b.Reset()
	if err := writeRules(&b, put("r.tsv", "h\nS1\t10\t20\t0\t60\n"), filepath.Join(dir, "r"), "testville", "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ESTIMATED, not measured", "\trider_min_net\n", "\t15.00\t5.0\t150.0\t50.0\t100.0\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "is not counted") {
		t.Errorf("rider table still says riders are not counted:\n%s", b.String())
	}
	if err := writeRules(&b, put("bad.tsv", "h\nS9\t1\t2\t0\t60\n"), stats, "x", "d"); err == nil {
		t.Error("a rule without evidence was written")
	}
	// the names match the periods the rules were learned with
	for hm, name := range map[int32]string{539: "before 09:00", 540: "09:00-13:30", 810: "13:30-16:00", 960: "16:00-18:30", 1110: "after 18:30"} {
		if got := timeOfDay[wait.Period(hm*60)]; got != name {
			t.Errorf("minute %d: %s, want %s", hm, got, name)
		}
	}
}
