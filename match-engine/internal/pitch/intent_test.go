package pitch

import (
	"math"
	"testing"
)

func TestTacticsChangeDecisionsNotLegs(t *testing.T) {
	a, b := attackCase(t, 47001, 0, 1, 3), attackCase(t, 47001, 0, 1, 3)
	a.Teams[0].Current[tempo], b.Teams[0].Current[tempo] = 0, 4
	a.Teams[0].Current[press], b.Teams[0].Current[press] = 0, 4
	for _, m := range []*Match{a, b} {
		m.Tick++
		m.trap(m.Ball.Owner)
		// Freeze the common movement intent between two team updates.
		for i := range m.Players {
			m.Players[i].Target = m.Players[i].P.Add(Vec{5, 0})
		}
		m.Players[6].V = Vec{4, 0}
		m.Players[7].V = Vec{5, 0}
		m.move()
	}
	if !(a.Players[6].Decision > b.Players[6].Decision) {
		t.Fatal("tempo did not alter consideration time")
	}
	for _, i := range []int{6, 7} {
		p, q := a.Players[i], b.Players[i]
		if p.P != q.P || p.V != q.V || p.Work != q.Work || p.Fitness != q.Fitness {
			t.Fatal("instruction changed physical output", i)
		}
	}
	a.pass(6, 7, false, false)
	b.pass(6, 7, false, false)
	if a.Ball.V != b.Ball.V || a.Ball.VZ != b.Ball.VZ {
		t.Fatal("tempo changed launch", a.Ball, b.Ball)
	}
	c := attackCase(t, 47001, 0, 1, 3)
	d := c.Teams[1].Slots[1]
	c.Players[d].P = Vec{40, 21}
	point := Vec{32, 21}
	c.Teams[1].Current[press] = 0
	stay := c.closeDown(d, d, -1, point, 32)
	c.Teams[1].Current[press] = 4
	if c.closeDown(d, d, -1, point, 32) <= stay {
		t.Fatal("press did not change decision to step up")
	}
}
func TestUnpreparedGlance(t *testing.T) {
	scene := func(y, dx float64, age int) *Match {
		m := laneFixture(t)
		p := &m.Players[2]
		p.Height = 178
		p.P = Vec{20, 20}
		p.Facing = Vec{-1, 0}
		m.Ball = Ball{P: Vec{19.6, y}, Z: 1.66, V: Vec{dx, 0}, Last: 1, Intended: -1, Owner: -1, Flight: "head", Launched: m.Tick - age}
		m.advanceBall()
		return m
	}
	glance := scene(20, 12, 1)
	if glance.Ball.Flight != "deflection" || glance.Ball.Last != 2 || glance.Ball.V.X >= 0 || glance.Ball.V.Len() >= 12 || glance.Teams[0].Stats.Headers != 0 {
		t.Fatal("incidental hit", glance.Ball)
	}
	if m := scene(20.35, 12, 1); m.Ball.Flight != "head" || m.Ball.Last != 1 {
		t.Fatal("miss was counted as touch", m.Ball)
	}
	if m := scene(20, -12, 1); m.Ball.Last != 1 {
		t.Fatal("departing ball pulled backwards")
	}
	if m := scene(20, 12, 10); m.Teams[0].Stats.Headers != 1 {
		t.Fatal("lost deliberate header")
	}
	// Two different bodies may cause two genuine contacts within a step.
	m := laneFixture(t)
	for k, x := range []float64{20, 19.25} {
		p := &m.Players[k+2]
		p.P = Vec{x, 20}
		p.Height = 178
	}
	m.Ball = Ball{P: Vec{19.7, 20}, Z: 1.66, V: Vec{23, 0}, Last: 1, Intended: -1, Owner: -1, Flight: "head", Launched: m.Tick}
	start := len(m.Events)
	m.advanceBall()
	if m.Ball.Last != 3 || math.IsNaN(m.Ball.V.Len()) || len(m.Events[start:]) != 2 || m.Events[start].Kind != "deflection" || m.Events[start+1].Kind != "deflection" {
		t.Fatal("lost genuine rebound", m.Events[start:], m.Ball)
	}
}
