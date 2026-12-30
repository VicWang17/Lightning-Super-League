package pitch

import (
	"math"
	"math/rand"
	"testing"
)

// Direction and preparation affect the available action, never the
// physical size of an unprepared player's head. Mirror both approaches.
func TestHeaderOrientation(t *testing.T) {
	for _, sign := range []float64{-1, 1} {
		for _, tc := range []struct {
			age    int
			facing float64
			busy   bool
			want   string
		}{
			{6, -1, false, "header"}, {6, 1, false, "deflection"},
			{12, 1, false, "header"}, {12, -1, true, "deflection"},
		} {
			m := laneFixture(t)
			p := &m.Players[2]
			p.P, p.Height, p.Head, p.Facing = Vec{20, 20}, 178, .6, Vec{sign * tc.facing, 0}
			if tc.busy {
				p.Busy = m.Tick + 5
			}
			m.Ball = Ball{P: Vec{20 - .45*sign, 20}, Z: 1.66, V: Vec{12 * sign, 0}, Last: 1, Owner: -1, Intended: -1, Flight: "chip", Launched: m.Tick - tc.age}
			n := len(m.Events)
			m.advanceBall()
			if len(m.Events) != n+1 || m.Events[n].Kind != tc.want || m.Events[n].Actor != 2 || m.Events[n].Flight != "chip" {
				t.Fatalf("direction %g, %+v: %v", sign, tc, m.Events[n:])
			}
		}
	}
}

// Independent distance samples (1024 per step) verify the earliest contact
// and unit normal, including a cutoff before the end of a moving trajectory.
func TestSweptGlance(t *testing.T) {
	rng := rand.New(rand.NewSource(123178))
	m := laneFixture(t)
	m.Players[2].Height = 178
	const r = .125 + Radius
	hit := 0
	for k := 0; k < 4096; k++ {
		start := Vec{23, 20}
		dx, dy := (rng.Float64()-.5)*.55, (rng.Float64()-.5)*.55
		end := Vec{23 + dx, 20 + dy}
		x, y := 22+rng.Float64()*.65, 19.55+rng.Float64()*.9
		z := 1.36 + rng.Float64()*.72
		vx, vy, vz := rng.Float64()*27, rng.Float64()*14-7, rng.Float64()*16-8
		until := .25 + .75*rng.Float64()
		a := path{Vec{x, y}, Vec{vx * Step, vy * Step}, z, vz * Step, -4.905 * Step * Step}
		touch, ok := m.glance(2, a, start, end, until)
		gap := func(u float64) float64 {
			time := u * Step
			ax, ay, az := x+time*vx-23-u*dx, y+time*vy-20-u*dy, z+time*vz-4.905*time*time-1.66
			return ax*ax + ay*ay + az*az - r*r
		}
		first := 2.
		for j := 0; j <= 1024; j++ {
			u := float64(j) / 1024 * until
			if gap(u) <= 0 {
				first = u
				break
			}
		}
		if !ok && first <= 1 {
			t.Fatalf("missed collision %d at %.5f", k, first)
		}
		if !ok {
			continue
		}
		hit++
		if touch.at < 0 || touch.at > until || math.Abs(gap(touch.at)) > 1e-5 || math.Abs(touch.normal.Size2()+touch.vertical*touch.vertical-1) > 1e-8 {
			t.Fatalf("invalid contact %d: %+v", k, touch)
		}
		if first <= 1 && math.Abs(first-touch.at) > 1./1024+1e-5 {
			t.Fatalf("wrong contact time %d: %.6f vs %.6f", k, touch.at, first)
		}
	}
	if hit == 0 || hit == 4096 {
		t.Fatal("missing coverage")
	}
	t.Logf("4096 moving trajectories, %d contacts, %d clear", hit, 4096-hit)
}
