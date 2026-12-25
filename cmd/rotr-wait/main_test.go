package main

import (
	"os"
	"os/exec"
	"testing"
)

// With ROTR_WAIT set the test program is rotr-wait itself.
func TestMain(m *testing.M) {
	if os.Getenv("ROTR_WAIT") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// A report that cannot be written, as on a full disk, is an error.
func TestFullDisk(t *testing.T) {
	const dir = "../../internal/wait/testdata/"
	for path, ok := range map[string]bool{"/dev/null": true, "/dev/full": false} {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			t.Skip(err)
		}
		cmd := exec.Command(os.Args[0], "-gtfs", dir+"gtfs", dir+"orient-heights.tsv")
		cmd.Env = append(os.Environ(), "ROTR_WAIT=1")
		cmd.Stdout = f
		if err := cmd.Run(); (err == nil) != ok {
			t.Errorf("to %s: %v", path, err)
		}
		f.Close()
	}
}
