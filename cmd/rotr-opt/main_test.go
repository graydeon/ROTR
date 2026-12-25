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
