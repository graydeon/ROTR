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
