package wait

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func zipFeed(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, s := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRetimeFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.zip")
	zipFeed(t, src, map[string]string{
		"trips.txt":      "trip_id,route_id\nt,R\n",
		"stop_times.txt": "trip_id,arrival_time,departure_time,stop_id,stop_sequence\nt,00:05:00,00:05:00,s,1\n",
	})
	// onto itself: the times move, the feed stays whole
	if n, err := Retime(src, src, map[string]int32{"R": 60}, map[string]bool{"t": true}); n != 1 || err != nil {
		t.Fatalf("onto itself: moved %d, %v", n, err)
	}
	got := ""
	if err := readCSV(src, "stop_times.txt", []string{"arrival_time"}, func(r []string) { got = r[0] }); err != nil || got != "00:06:00" {
		t.Errorf("onto itself: %q, %v", got, err)
	}
	// a move that cannot be made leaves the old file, and nothing half written
	before, _ := os.ReadFile(src)
	if _, err := Retime(src, src, map[string]int32{"R": -900}, map[string]bool{"t": true}); err == nil {
		t.Error("a time before 0:00 was written")
	}
	if after, _ := os.ReadFile(src); string(after) != string(before) {
		t.Errorf("the failed run changed the file: %d bytes, was %d", len(after), len(before))
	}
	if l, _ := os.ReadDir(dir); len(l) != 1 {
		t.Errorf("%d files left, want 1", len(l))
	}
}
