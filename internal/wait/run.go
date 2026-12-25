package wait

import (
	"fmt"
	"os"
)

// openLogs opens every log. The same file twice would count every line twice, so it is an error.
// The readers opened so far are returned in any case, for closeLogs.
func openLogs(paths []string) ([]*LogReader, error) {
	var rs []*LogReader
	var files []os.FileInfo
	for i, p := range paths {
		f, err := os.Stat(p)
		if err != nil {
			return rs, err
		}
		for j := range files {
			if os.SameFile(files[j], f) {
				return rs, fmt.Errorf("%s and %s are the same log", paths[j], paths[i])
			}
		}
		files = append(files, f)
		r, err := OpenLog(p)
		if err != nil {
			return rs, err
		}
		rs = append(rs, r)
	}
	return rs, nil
}

func closeLogs(rs []*LogReader) {
	for _, r := range rs {
		r.Close()
	}
}

// Run reads the logs a service day at a time, merging them by date, and adds each day to c.
func Run(c *Calc, paths []string) error {
	rs, err := openLogs(paths)
	defer closeLogs(rs)
	if err != nil {
		return err
	}
	var lines []Line
	for {
		day := ""
		for _, r := range rs {
			if r.Date != "" && (day == "" || r.Date < day) {
				day = r.Date
			}
		}
		if day == "" {
			return nil
		}
		trips := NewNames()
		lines = lines[:0]
		for _, r := range rs {
			if r.Date == day {
				var err error
				if lines, err = r.ReadDay(lines, c.Routes, c.StopNs, trips); err != nil {
					return err
				}
			}
		}
		c.Day(lines, trips.Len())
	}
}

// Days reads the logs like Run and hands each service day in want (YYYY-MM-DD) to fn, with its own
// copy of the lines and the number of trips named that day.
func Days(c *Calc, paths []string, want map[string]bool, fn func(date string, lines []Line, ntrips int)) error {
	rs, err := openLogs(paths)
	defer closeLogs(rs)
	if err != nil {
		return err
	}
	for {
		day := ""
		for _, r := range rs {
			if r.Date != "" && (day == "" || r.Date < day) {
				day = r.Date
			}
		}
		if day == "" {
			return nil
		}
		trips := NewNames()
		var lines []Line
		for _, r := range rs {
			if r.Date == day {
				var err error
				if lines, err = r.ReadDay(lines, c.Routes, c.StopNs, trips); err != nil {
					return err
				}
			}
		}
		if want[day] {
			c.TripNames = trips
			fn(day, lines, trips.Len())
		}
	}
}
