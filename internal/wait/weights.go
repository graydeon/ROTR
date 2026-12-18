package wait

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Ridership is average weekday boardings and alightings by station, route, direction and period
// (0: before 9:00, 1: to 13:30, 2: to 16:00, 3: to 18:30, 4: after). Green Line branches share
// "Green": the rail counts do not split them.
type Ridership map[rkey][2]float64

type rkey struct {
	station, route string
	dir, period    int
}

// Period is the weekday period of a time in seconds since the start of the service day.
func Period(t int32) int {
	switch m := t / 60; {
	case m < 540:
		return 0
	case m < 810:
		return 1
	case m < 960:
		return 2
	case m < 1110:
		return 3
	}
	return 4
}

func rname(s string) string {
	if strings.HasPrefix(s, "Green-") {
		return "Green"
	}
	return s
}

// ReadRidership reads lines of station, route, direction, period, ons, offs.
func ReadRidership(path string) (Ridership, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := Ridership{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		x := strings.Split(sc.Text(), "\t")
		d, _ := strconv.Atoi(x[2])
		p, _ := strconv.Atoi(x[3])
		on, _ := strconv.ParseFloat(x[4], 64)
		off, _ := strconv.ParseFloat(x[5], 64)
		k := rkey{x[0], rname(x[1]), d, p}
		v := r[k]
		r[k] = [2]float64{v[0] + on, v[1] + off}
	}
	return r, sc.Err()
}

// Weigh sets d.W, a proxy count of riders for each eligible connection, times 1000: riders
// alighting from the feeder's route at its station in the period, times the share of the station's
// boardings (feeder's route left out) that board the departing route and direction, spread evenly
// over that cell's connections of the day. A rough stand-in for transfer counts, which are not
// published. It returns the connections weighted and the riders they carry.
func (c *Calc) Weigh(d *DayData, r Ridership, limit int32) (weighted int, riders float64) {
	tot := map[[2]any]float64{} // station, period -> ons
	own := map[rkey]float64{}   // station, route, period (dir -1) -> ons of both directions
	for k, v := range r {
		tot[[2]any{k.station, k.period}] += v[0]
		own[rkey{k.station, k.route, -1, k.period}] += v[0]
	}
	type cell struct {
		a, b   string
		da, db int8
		sa     string
		p      int
	}
	w := make([]float64, len(d.Conns))
	cells := map[cell][]int{}
	for i := range d.Conns {
		cn := &d.Conns[i]
		if !d.Eligible(cn, limit) {
			continue
		}
		f := d.Lines[cn.Feeder]
		p := Period(or(f.SA, f.SD))
		a, b := rname(c.Routes.Name(f.Route)), rname(c.Routes.Name(cn.To.route))
		sa := c.StopNs.Name(c.station[f.Stop])
		sb := c.StopNs.Name(c.station[cn.Links[0].to])
		off := r[rkey{sa, a, int(f.Dir), p}][1]
		on := r[rkey{sb, b, int(cn.To.dir), p}][0]
		den := tot[[2]any{sb, p}] - own[rkey{sb, a, -1, p}]
		if off <= 0 || on <= 0 || den <= 0 {
			continue
		}
		w[i] = off * on / den
		k := cell{a, b, f.Dir, cn.To.dir, sa, p}
		cells[k] = append(cells[k], i)
	}
	d.W = make([]int64, len(d.Conns))
	for _, is := range cells {
		for _, i := range is {
			v := w[i] / float64(len(is))
			d.W[i] = int64(v*1000 + 0.5)
			riders += v
			weighted++
		}
	}
	return
}

// Weight is a connection's weight: 1000 times its riders, or 1000 when the day is unweighted.
func (d *DayData) Weight(i int) int64 {
	if d.W == nil {
		return 1000
	}
	return d.W[i]
}
