package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Count completed changes of flank and the first shot after one. A relay
// requires two consecutive completed deliveries via the central strip.
type flankCounts struct {
	Direct, Relay, Onward, Attempts int
}
type flankTrace struct {
	from, start             float64
	target, via, at, opened int
	pending, active         bool
}

func (f *flankTrace) track(m *Match, e Event, s int, o *flankCounts) {
	switch e.Kind {
	case "bounce", "added", "post", "yellow", "red":
		return
	case "corner", "goal", "throw", "goal_kick", "foul", "offside", "half", "end":
		*f = flankTrace{}
		return
	}
	if e.Side != s {
		*f = flankTrace{}
		return
	}
	y := e.Spot[1] - Width/2
	switch e.Kind {
	case "pass", "cross", "chip":
		if !f.active || e.Actor != f.via || m.Tick-f.at > 3*Hz || math.Abs(y) > 4 {
			f.active = false
		}
		f.pending, f.from, f.target = true, y, e.Other
	case "receive":
		if !f.pending || e.Actor != f.target {
			f.pending, f.active = false, false
			return
		}
		f.pending = false
		switch {
		case changedFlank(f.from, y):
			o.Direct++
			f.opened = m.Tick
		case f.active && changedFlank(f.start, y):
			o.Relay++
			f.opened = m.Tick
		}
		f.active = math.Abs(f.from) >= 4 && math.Abs(y) <= 4
		f.start, f.at, f.via = f.from, m.Tick, e.Actor
	case "shot":
		if f.opened > 0 && m.Tick-f.opened <= 5*Hz {
			o.Attempts++
		}
		*f = flankTrace{}
		return
	default:
		f.pending, f.active = false, false
	}
	if f.opened > 0 && m.Tick-f.opened <= 5*Hz && e.Kind == "receive" && m.Tick > f.opened && m.attacking(s, e.Spot[0]) > 2*Length/3 {
		o.Onward++
	}
}

func changedFlank(a, b float64) bool {
	return math.Abs(a) >= 4 && math.Abs(b) >= 4 && a*b < 0 && math.Abs(a-b) >= 13
}

func TestFlankPanel(t *testing.T) {
	studyDir(t)
	_, v := studyPresets()
	var jobs []studyJob
	for _, a := range []int{0, 5} {
		for _, c := range []int{0, 2} {
			b := v[1]
			b[compact] = c
			for k := 216501; k < 216565; k++ {
				for s := range 2 {
					g := labSpec(k, s)
					teamAt(&g, s).Tactics = setupLab(v[a])
					teamAt(&g, 1-s).Tactics = setupLab(b)
					jobs = append(jobs, studyJob{fmt.Sprintf("width%d-press%d", v[a][width], c), k, s, g})
				}
			}
		}
	}
	runStudy(t, "flank", jobs)
}

// Change only width and opposing compactness. A wide preset also changes
// tempo and crossing preference and cannot isolate the effect of width.
func eachWidthFixture(visit func(studyJob, int, int)) {
	_, v := studyPresets()

	for _, w := range []int{2, 4} {
		for _, c := range []int{0, 2} {
			a, b := v[0], v[1]
			a[width], b[compact] = w, c
			for seed := 224601; seed < 224665; seed++ {
				for s := range 2 {
					g := labSpec(seed, s)
					teamAt(&g, s).Tactics, teamAt(&g, 1-s).Tactics = setupLab(a), setupLab(b)
					visit(studyJob{fmt.Sprintf("w%d-c%d", w, c), seed, s, g}, w, c)
				}
			}
		}
	}
}

func TestDuelWidth(t *testing.T) {
	studyDir(t)
	var jobs []studyJob
	eachWidthFixture(func(job studyJob, _, _ int) { jobs = append(jobs, job) })
	runStudy(t, "width", jobs)
}

// Follow the same completed direct switches as the width panel. Attribute
// ground gained only to a controlled touch, never to the flight of a ball
// which may be intercepted. A shot is its own outcome.
type wingTouch struct {
	Seed, Side, Width, Compact, Tick int
	X, Y, Room, Progress             float64
	ReadyLanes                       int
	Next                             string
}

func trackWidth(g Spec, seed, s, w, c int) ([]wingTouch, error) {
	m, err := studyMatch(g)
	if err != nil {
		return nil, err
	}
	var f flankTrace
	var tally flankCounts
	var touches []wingTouch
	first := 0
	for m.Stage != Finished {
		n := len(m.Events)
		m.TickOnce()
		if m.Tick > 100000 {
			return nil, fmt.Errorf("stalled fixture %d", seed)
		}
		for first < len(touches) && m.Tick-touches[first].Tick > 2*Hz {
			first++
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "added", "post", "bounce":
				continue
			}
			closed := false
			switch e.Kind {
			case "corner", "goal", "throw", "goal_kick", "foul", "offside", "half", "end":
				closed = true
			}
			for k := first; k < len(touches); k++ {
				r := &touches[k]
				switch {
				case closed:
					r.Next = "dead"
				case e.Side != s:
					r.Next = "opponent"
				case e.Kind == "shot":
					r.Next = "shot"
				}
			}
			if closed || e.Side != s || e.Kind == "shot" {
				first = len(touches)
			}
			before := tally.Direct
			f.track(m, e, s, &tally)
			if tally.Direct == before {
				continue
			}
			at := Vec{e.Spot[0], e.Spot[1]}
			_, near := m.nearest(1-s, at, -1, false)
			r := wingTouch{Seed: seed, Side: s, Width: w, Compact: c, Tick: m.Tick, X: mm(m.attacking(s, at.X)), Y: mm(at.Y), Room: mm(near), Next: "live"}
			q := &m.Players[e.Actor]
			limit := m.lineAt(s)
			for slot, i := range m.Teams[s].Slots {
				if i < 0 || slot == 0 || i == e.Actor {
					continue
				}
				peer := &m.Players[i]
				x := m.attacking(s, peer.P.X)
				if peer.Busy > m.Tick || x < r.X+3 || x > limit+.18 || peer.P.Sub(at).Size2() > 18*18 {
					continue
				}
				route := m.lead(q, peer, at)
				lane := m.passingWindow(q, peer, at, route)
				if lane.lane > 0 && lane.receive > 0 {
					r.ReadyLanes++
				}
			}
			touches = append(touches, r)
		}
		if m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == s {
			for k := first; k < len(touches); k++ {
				r := &touches[k]
				r.Progress = max(r.Progress, mm(m.attacking(s, m.Ball.P.X)-r.X))
			}
		}
	}
	return touches, nil
}

func TestDuelSwitches(t *testing.T) {
	dir := studyDir(t)
	var rows []wingTouch
	eachWidthFixture(func(job studyJob, w, c int) {
		next, err := trackWidth(job.spec, job.pair, job.side, w, c)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, next...)
	})
	buf, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "switches.json"), buf, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log(len(rows), "completed direct switches")
}
