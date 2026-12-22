package wait

// Run reads the logs a service day at a time, merging them by date, and adds each day to c.
func Run(c *Calc, paths []string) error {
	var rs []*LogReader
	for _, p := range paths {
		r, err := OpenLog(p)
		if err != nil {
			return err
		}
		defer r.Close()
		rs = append(rs, r)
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
	var rs []*LogReader
	for _, p := range paths {
		r, err := OpenLog(p)
		if err != nil {
			return err
		}
		defer r.Close()
		rs = append(rs, r)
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
