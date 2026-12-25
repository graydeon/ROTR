package wait

import (
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"
)

func TestNoTimetable(t *testing.T) {
	if _, err := ReadTimetables([]string{t.TempDir()}); err == nil || !strings.Contains(err.Error(), "no stops") {
		t.Error("an empty folder was read as a timetable:", err)
	}
}

// A compressed log cut anywhere is an error, wherever the cut falls.
func TestCutLog(t *testing.T) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(logHead + strings.Repeat("2026-11-18\tr\t0\tt\ts\t1\t10\t10\t10\t10\tmeasured\ty\n", 3)))
	z.Close()
	p := t.TempDir() + "/log.tsv.gz"
	for n := 0; n < b.Len(); n++ {
		if err := os.WriteFile(p, b.Bytes()[:n], 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Run(NewCalc(&Timetable{}, Default), []string{p}); err == nil {
			t.Errorf("cut to %d of %d bytes: no error", n, b.Len())
		}
	}
}

// A time that is not a whole number of seconds is an error, not midnight; a blank one stays unknown.
func TestBadNumber(t *testing.T) {
	row := "2026-11-18\tr\t0\tt\ts\t%\t10\t10\t\t\tmissing\ty\n"
	good := strings.Replace(row, "%", "1", 1)
	if l, err := readLog(t, good+strings.Replace(row, "%", "", 1)); err != nil || l[1].Pos != 0 || l[1].AA != None {
		t.Error("blank position:", l, err)
	}
	for _, bad := range []string{strings.Replace(row, "%", "1.5", 1), strings.Replace(good, "\t10\t10", "\t10:05:00\t10", 1), strings.Replace(good, "\t10\t10", "\t10\t9999999999", 1)} {
		if _, err := readLog(t, good+bad); err == nil || !strings.Contains(err.Error(), "line 3") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestSameLogTwice(t *testing.T) {
	c := NewCalc(&Timetable{}, Default)
	if err := Run(c, []string{"testdata/orient-heights.tsv", "../wait/testdata/orient-heights.tsv"}); err == nil {
		t.Error("the same log twice was counted twice")
	}
}
