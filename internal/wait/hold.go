package wait

// Holding, a ceiling experiment: a bus about to leave waits for a late feeder whose rider was
// promised that departure, if the rider is ready within H seconds of when the bus would leave.
// The hold passes rigidly to every later stop of the trip (no recovery). A held bus is not slowed
// further by the riders it picks up: a first-order estimate.

// HoldReq is a rider a bus may wait for: the feeder's arrival line, the departure line the
// timetable promised, the time from arrival to ready (walk and slack), and the longest hold for
// it (0: the H given to Holds).
type HoldReq struct{ Feeder, Dep, Walk, H int32 }

// Predictor gives a feeder line's predicted arrival as the live feed stood at time t, false if
// the feed had none by then.
type Predictor func(feeder, t int32) (int32, bool)

// Holds runs the rule on one day's lines. canHold says which departure lines may wait (buses
// with actual times). dep is each line's departure shift, arr its arrival shift (the shift its
// trip carries from earlier stops), seconds. Holds cascade (a held bus may make another wait);
// the rule is applied until nothing changes, at most 50 passes; iters is the passes used. bind is,
// per line, the request that set the hold made there (-1: none).
//
// With pred, the bus knows only the prediction as it stood when it would leave: it holds if the
// rider is predicted ready within H, and then waits until the rider is actually ready or H has
// passed, whichever comes first (a hold may be wasted). Without pred, arrivals are known exactly.
// A feeder's own carried hold is added to its prediction.
func Holds(lines []Line, reqs []HoldReq, H int32, canHold func(int32) bool, pred Predictor) (dep, arr, bind []int32, iters int) {
	dep, arr, bind = make([]int32, len(lines)), make([]int32, len(lines)), make([]int32, len(lines))
	for i := range bind {
		bind[i] = -1
	}
	by := map[int32][]int32{}
	for i, r := range reqs {
		if canHold(r.Dep) {
			by[r.Dep] = append(by[r.Dep], int32(i))
		}
	}
	// lines of each trip in stop order
	trips := map[int32][]int32{}
	for i, l := range lines {
		if l.Trip >= 0 {
			trips[l.Trip] = append(trips[l.Trip], int32(i))
		}
	}
	order := make([][]int32, 0, len(trips))
	for _, ls := range trips {
		for i := 1; i < len(ls); i++ { // insertion sort by position: lines mostly come in order
			for j := i; j > 0 && lines[ls[j]].Pos < lines[ls[j-1]].Pos; j-- {
				ls[j], ls[j-1] = ls[j-1], ls[j]
			}
		}
		order = append(order, ls)
	}
	for iters = 1; iters <= 50; iters++ {
		changed := false
		for _, ls := range order {
			var D int32
			for _, li := range ls {
				if arr[li] != D {
					arr[li], changed = D, true
				}
				l := lines[li]
				b := int32(-1)
				if ad := or(l.AD, l.AA); ad != None {
					leave := ad + arr[li]
					for _, ri := range by[li] {
						r := reqs[ri]
						h := H
						if r.H > 0 {
							h = r.H
						}
						f := lines[r.Feeder]
						aa := or(f.AA, f.AD)
						if aa == None || !Observed(f.Q) {
							continue
						}
						ready := aa + arr[r.Feeder] + r.Walk
						until := ready
						if pred != nil {
							p, ok := pred(r.Feeder, leave)
							if !ok {
								continue
							}
							if late := p + arr[r.Feeder] + r.Walk - leave; late <= 0 || late > h {
								continue
							}
							until = min(ready, leave+h)
						} else if late := ready - leave; late <= 0 || late > h {
							continue
						}
						if until-ad > D {
							D, b = until-ad, ri
						}
					}
				}
				if dep[li] != D {
					dep[li], changed = D, true
				}
				bind[li] = b
			}
		}
		if !changed {
			return
		}
	}
	iters = -1 // did not settle
	return
}

// PromisedWalk is Promised with the time from arrival to ready on the promised departure's link.
func (d *DayData) PromisedWalk(cn *Conn) (int32, int32) {
	f := d.Lines[cn.Feeder]
	var p dep
	pi, pw := int32(-1), int32(0)
	for _, ln := range cn.Links {
		dd := d.Sched[rds{cn.To, ln.to}]
		if i := first(dd, or(f.SA, f.SD)+ln.walk); i >= 0 && (pi < 0 || dd[i].t < p.t) {
			p, pi, pw = dd[i], dd[i].line, ln.walk
		}
	}
	return pi, pw
}

// Rare reports whether a connection is onto a route every Frequent or less often at the promised departure.
func (d *DayData) Rare(cn *Conn, frequent int32) bool { return d.rare(cn, frequent) }

// IsBus reports whether a route (interned id) is a bus route (route_type 3).
func (c *Calc) IsBus(route int32) bool { return c.routeType[c.Routes.Name(route)] == "3" }

// ToRD is the departing route and direction of a connection.
func (cn *Conn) ToRD() (route int32, dir int8) { return cn.To.route, cn.To.dir }
