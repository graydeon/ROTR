package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// With ROTR_OPT set the test program is rotr-opt itself, so tests can look at its exit code and messages.
func TestMain(m *testing.M) {
	if os.Getenv("ROTR_OPT") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

func rotrOpt(args ...string) (string, error) {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "ROTR_OPT=1")
	b, err := cmd.CombinedOutput()
	return string(b), err
}

const testdata = "../../internal/wait/testdata/"

func TestHoldMissingDay(t *testing.T) {
	out, err := rotrOpt("hold", "-gtfs", testdata+"gtfs", "-days", "2026-11-04,2026-11-05", testdata+"orient-heights.tsv")
	if err == nil || !strings.Contains(out, "no lines for 2026-11-05") {
		t.Errorf("%v: %s", err, out)
	}
	if out, err = rotrOpt("hold", "-gtfs", testdata+"gtfs", "-days", "2026-11-04", testdata+"orient-heights.tsv"); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}

// Offsets that cannot be written, as on a full disk, are an error.
func TestFullDisk(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip(err)
	}
	log := t.TempDir() + "/log.tsv"
	rows := "service_date\troute\tdirection\ttrip\tstop\tposition\tsched_arrive\tsched_depart\tactual_arrive\tactual_depart\tquality\n"
	for _, r := range []string{"X\t0\tx1\tb\t1\t28800\t28800\t28800\t28800", "X\t0\tx1\ta\t2\t30600\t30600\t30600\t30600",
		"Y\t0\ty1\ta\t1\t31200\t31200\t31200\t31200", "Y\t0\ty1\tb\t2\t33000\t33000\t33000\t33000"} {
		rows += "2026-11-03\t" + r + "\tmeasured\n"
	}
	if err := os.WriteFile(log, []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, ok := range map[string]bool{t.TempDir() + "/off.tsv": true, "/dev/full": false} {
		out, err := rotrOpt("run", "-gtfs", testdata+"blocks", "-blocks", testdata+"blocks", "-tune", "2026-11-03", "-offsets", path, log)
		if (err == nil) != ok {
			t.Errorf("offsets to %s: %v: %s", path, err, out)
		}
	}
}

func TestHoldsFullDisk(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip(err)
	}
	prefix := t.TempDir() + "/holds"
	if err := os.Symlink("/dev/full", prefix+"60"); err != nil {
		t.Fatal(err)
	}
	if out, err := rotrOpt("hold", "-gtfs", testdata+"gtfs", "-H", "60", "-holds", prefix, testdata+"orient-heights.tsv"); err == nil {
		t.Errorf("no error: %s", out)
	}
}
