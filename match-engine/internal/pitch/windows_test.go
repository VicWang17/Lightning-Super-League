package pitch

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestWindowsAreDirectional(t *testing.T) {
	m := match(t, 41)
	target := Vec{31, 21}
	c := &m.Players[m.Teams[0].Slots[1]]
	c.P, c.V = Vec{28, 21}, Vec{3, 0}
	approaching := c.arrivalAt(target, .89, m.Tick)
	c.V = Vec{-3, 0}
	departing := c.arrivalAt(target, .89, m.Tick)
	if !(approaching > 0 && approaching < departing) {
		t.Fatal(approaching, departing)
	}
	c.P, c.V = Vec{34, 21}, Vec{-3, 0}
	if math.Abs(c.arrivalAt(target, .89, m.Tick)-approaching) > 1e-10 {
		t.Fatal("end bias")
	}
	c.Busy = m.Tick + 2*Hz
	if c.arrivalAt(target, .89, m.Tick) < 2 {
		t.Fatal("busy player chosen")
	}
	m = attackCase(t, 47001, 0, 1, 3)
	p, q := &m.Players[m.Ball.Owner], &m.Players[m.Teams[0].Slots[7]]
	route := m.lead(p, q, m.Ball.P)
	read := func() passWindow { return m.passingWindow(p, q, m.Ball.P, route) }
	w := read()
	marker := &m.Players[m.Teams[1].Slots[2]]
	marker.P = route.point.Add(m.Ball.P).Times(.5)
	blocked := read()
	marker.P = route.point
	marked := read()
	if blocked.lane >= 0 || w.lane <= blocked.lane || marked.receive >= w.receive {
		t.Fatal(w, blocked, marked)
	}
	// A marked receiver is different from an open receiving point with a
	// blocked trajectory. Staying onside is checked at the kick.
	m = attackCase(t, 47001, 0, 4, 3)
	if m.weigh(m.Ball.Owner).to == m.Teams[0].Slots[7] {
		t.Fatal("selected offside assist")
	}
	t.Log(approaching, departing, w, blocked, marked)
}

// Compare the estimate against the actual movement integrator of an
// uncontested receiver. Measure the approximation, including braking.
// No ball state or scoring is derived from the estimate.
func TestArrivalEstimate(t *testing.T) {
	rng := rand.New(rand.NewSource(4197))
	m := match(t, 154)
	i := m.Teams[0].Slots[1]
	for s := range m.Teams {
		for j := range m.Teams[s].Slots {
			m.Teams[s].Slots[j] = -1
		}
	}
	m.Teams[0].Slots[1] = i
	m.Restart = nil
	m.Ball = Ball{Owner: -1, Intended: i, Last: -1}
	p := &m.Players[i]
	var errors []float64
	var reversals, correct int
	for sample := 0; sample < 4096; sample++ {
		m.Tick = 1 // hold target between decisions
		p.Accel = .336 + rng.Float64()*.456
		p.Pace = .336 + rng.Float64()*.456
		p.Fitness = 40 + rng.Float64()*60
		p.P = Vec{18, 21}
		p.Busy = 0
		p.Activity = ""
		p.V = Vec{rng.Float64()*9 - 4.5, rng.Float64()*6 - 3}
		p.Target = Vec{19 + rng.Float64()*17, 21}
		estimate := p.arrivalAt(p.Target, .89, 1)
		elapsed := 0.
		for p.Target.Sub(p.P).Len() > .89 && elapsed < 10 {
			m.move()
			elapsed += Step
		}
		if elapsed >= 10 || math.IsNaN(estimate) {
			t.Fatal(sample, estimate, elapsed)
		}
		errors = append(errors, math.Abs(elapsed-estimate))
		// Compare two equidistant chasers, one moving away.
		if sample%2 == 0 {
			initial := *p
			times := [2]float64{}
			for k := range 2 {
				*p = initial
				p.P = Vec{18, 21}
				p.V = Vec{3 * float64(1-2*k), 0}
				for p.Target.Sub(p.P).Len() > .89 && times[k] < 10 {
					m.move()
					times[k] += Step
				}
			}
			reversals++
			if times[0] < times[1] {
				correct++
			}
		}
	}
	sort.Float64s(errors)
	t.Logf("%d approaches, absolute prediction error median %.3fs P95 %.3fs max %.3fs; matched direction tests %d/%d", len(errors), errors[2048], errors[3891], errors[len(errors)-1], correct, reversals)
	if correct != reversals {
		t.Fatal("failed direction control")
	}
}

type skillProbe struct {
	Short, Long, PKDirect, CornerError, RunMargin float64
}

// Off-line counterfactuals, not new player fields. Equal budgets. Test
// substitution of skills in independent actions; do not feed into results.
func TestSkillAlternatives(t *testing.T) {
	dir := studyDir(t)
	results := map[string]skillProbe{}
	scale := func(v int) float64 { return .6 + .024*float64(v-12) }
	for _, test := range []struct {
		name                  string
		spd, acc, pk, fk, run int
	}{
		{"merged", 12, 12, 12, 12, 12}, {"specialistA", 16, 8, 16, 8, 12}, {"specialistB", 8, 16, 8, 16, 12},
		{"run8", 12, 12, 12, 12, 8}, {"run16", 12, 12, 12, 12, 16},
	} {
		var out skillProbe
		const n = 4096
		m := attackCase(t, 47001, 0, 1, 3)
		p := &m.Players[6]
		q := &m.Players[7]
		p.Pace, p.Accel = scale(test.spd), scale(test.acc)
		p.V = Vec{}
		out.Short = p.arrivalAt(p.P.Add(Vec{3, 0}), .89, 0)
		out.Long = p.arrivalAt(p.P.Add(Vec{26, 0}), .89, 0)
		// One candidate replaces the execution input solely for the designated
		// kick, preserving the real angular error and flight. No keeper.
		p.Finish, p.Strike = scale(test.pk), scale(test.pk)
		p.Cross = scale(test.fk)
		q.P, q.V = Vec{57, 21}, Vec{}
		rng := rand.New(rand.NewSource(742))
		for k := 0; k < n; k++ {
			m.Events = nil
			m.Random = rng.Uint64()
			m.Ball = Ball{P: Vec{55, 21}, Z: Radius}
			m.shoot(6, true)
			if unopposed(m.Ball) == "goal" {
				out.PKDirect++
			}
			m.Ball = Ball{P: Vec{63.8, .2}, Z: Radius}
			m.pass(6, 7, true, true)
			// Perpendicular miss against the intended target plane.
			u := m.Ball.V.Unit()
			d := q.P.Sub(m.Ball.P)
			out.CornerError += math.Abs(u.X*d.Y - u.Y*d.X)
			// Candidate off-ball reading only advances recognition of a cue.
			// The defender, starting marks and acceleration are identical.
			runner := *p
			runner.Busy = 0
			runner.P = Vec{30, 21}
			mark := rng.Float64()*8 + 3
			run := runner.arrivalAt(runner.P.Add(Vec{mark, 0}), .85, 0)
			defender := runner.arrivalAt(runner.P.Add(Vec{mark + rng.Float64()*4 - 1, 0}), .85, 0)
			reaction := .20 + (12-float64(test.run))*.025
			if run+reaction < defender {
				out.RunMargin++
			}
		}
		out.RunMargin /= n
		out.CornerError /= n
		out.PKDirect /= n
		results[test.name] = out
		t.Log(test.name, out)
	}
	if !(results["run8"].RunMargin < results["merged"].RunMargin && results["merged"].RunMargin < results["run16"].RunMargin && results["specialistA"].Short > results["specialistB"].Short && results["specialistA"].Long < results["specialistB"].Long) {
		t.Fatal(results)
	}
	b, e := json.MarshalIndent(results, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "alternatives.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
}
