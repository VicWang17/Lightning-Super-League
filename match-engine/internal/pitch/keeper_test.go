package pitch

import (
	"bytes"
	"math"
	"testing"
)

func shotFixture(t *testing.T, side int, y float64) *Match {
	m := laneFixture(t)
	m.Ball = Ball{P: m.spot(side, Length-3, Width/2+y), Z: Radius, V: Vec{20 * m.SideSign(side), 0}, Owner: -1, Last: m.Teams[side].Slots[7], Intended: -1, Flight: "shot", Launched: m.Tick - 6}
	for i := range m.Players {
		m.Players[i].P = Vec{32, 2}
	}
	return m
}

func TestShotCredit(t *testing.T) {
	for side := range 2 {
		for _, c := range []struct {
			y        float64
			in, wood bool
		}{
			{0, true, false}, {GoalSpan/2 + .25, false, false},
			{GoalSpan / 2, false, true}, {GoalSpan/2 - .13, true, true},
		} {
			m := shotFixture(t, side, c.y)
			b := m.Ball
			in, wood := goalPath(b, Step, m.ownEnd(1-side))
			if in != c.in || wood != c.wood || m.Ball != b {
				t.Fatal(side, c, in, wood)
			}
			g := m.Teams[1-side].Slots[0]
			m.Players[g].P = m.spot(side, Length-1.8, b.P.Y)
			m.advanceBall()
			e := m.Events[len(m.Events)-1]
			if e.Kind != "save" || (e.Flight == "shot") != in || m.Teams[side].Stats.OnTarget != int(boolf(in)) || m.Teams[1-side].Stats.Saves != int(boolf(in)) {
				t.Fatal("contact incorrectly credited", c, e)
			}
			if m.Ball.isShot() {
				t.Fatal("same shot can be credited twice")
			}
			// The same shot past an absent keeper should agree with the projection.
			m = shotFixture(t, side, c.y)
			for j := 0; j < 10 && m.Restart == nil; j++ {
				m.Tick++
				m.advanceBall()
			}
			if m.Score[side] != int(boolf(in)) || m.Teams[side].Stats.OnTarget != m.Score[side] {
				t.Fatal("unopposed goal", side, c, m.Score, m.Ball)
			}
			if in && m.Events[len(m.Events)-1].Flight != "shot" {
				t.Fatal("lost shot provenance")
			}
		}
	}
}

// The control group is the full live contact loop, with everyone out of
// the lane. Include downward strikes, bounces, both posts and both ends.
func TestShotProjection(t *testing.T) {
	n, wood, goals := 0, 0, 0
	for side := range 2 {
		base := shotFixture(t, side, 0)
		for range 2048 {
			m := *base
			m.Events = nil
			b := &m.Ball
			b.P = m.spot(side, Length-1.2-base.roll()*10, Width/2+base.spread(3.4))
			b.V = Vec{m.SideSign(side) * (6 + 19*base.roll()), base.spread(4)}
			b.Z = Radius + base.roll()*2
			b.VZ = base.spread(6)
			before := *b
			in, frame := goalPath(*b, Step, m.ownEnd(1-side))
			for tick := 0; tick < 6*Hz && m.Restart == nil; tick++ {
				if m.attacking(side, b.P.X) < Length-1 && b.V.X*m.SideSign(side) < 0 {
					break
				}
				m.Tick++
				m.advanceBall()
			}
			actual := false
			for _, e := range m.Events {
				actual = actual || e.Kind == "post"
			}
			if frame != actual || in != (m.Score[side] > 0) {
				t.Fatal(side, before, frame, actual, in, m.Score)
			}
			n++
			if frame {
				wood++
			}
			if in {
				goals++
			}
		}
	}
	if goals == 0 || wood == 0 || goals == n {
		t.Fatal("degenerate sample")
	}
	t.Logf("live vs projection %d, frame %d, in %d", n, wood, goals)
}

func TestKeeperCommitment(t *testing.T) {
	for side := range 2 {
		m := shotFixture(t, side, 1.2)
		i := m.Teams[1-side].Slots[0]
		g := &m.Players[i]
		g.P = m.spot(side, Length-1.5, Width/2)
		g.Target = g.P
		m.Ball.Launched = m.Tick - 1
		snap := *g
		for j := 1; j <= g.reactionTicks(); j++ {
			m.readShot()
			if g.V != snap.V || g.Target != snap.Target || g.pose(m.Tick) == "dive" {
				t.Fatal("read strike early")
			}
			m.Tick++
		}
		m.readShot()
		if g.pose(m.Tick) != "dive" || g.V.Y <= 0 {
			t.Fatal("missed reaction")
		}
		a := path{start: Vec{g.P.X - .5, Width/2 - 1.2}, delta: Vec{1, 0}, z: 1}
		g.Started = m.Tick - 6
		if _, ok := m.encounter(i, a, g.P, g.P, 1); ok {
			t.Fatal("saved behind direction of dive")
		}
		a.start.Y = Width/2 + 1.2
		if _, ok := m.encounter(i, a, g.P, g.P, 1); !ok {
			t.Fatal("missed leading hand")
		}
		m = shotFixture(t, side, 0)
		m.Ball.Launched = m.Tick - 1
		m.Players[i].P = m.spot(side, Length-2, Width/2)
		m.advanceBall()
		if m.Ball.Owner >= 0 || m.Ball.Flight != "parry" || m.Ball.Last != i || m.Ball.V.Len() >= 20 || m.Ball.V.X*m.SideSign(side) >= 0 {
			t.Fatal("reflex block", m.Ball)
		}
		m = shotFixture(t, side, 0)
		m.Players[i].P = m.spot(side, Length-2, Width/2)
		m.Ball.V = m.Ball.V.Times(.58)
		m.Ball.Z = 1
		m.advanceBall()
		if m.Ball.Owner != i {
			t.Fatal("easy catch missed", m.Ball)
		}
	}
}

func TestShotRecovery(t *testing.T) {
	for _, rebound := range []bool{false, true} {
		m := shotFixture(t, 0, 1.37)
		if rebound {
			m.Ball.P = Vec{Length - frameRadius, Width/2 + GoalSpan/2}
			m.resolveBoundary(impact{kind: "frame", axis: Vec{-1, 0}})
			if !m.Ball.ReboundShot || m.Ball.Flight != "post" {
				t.Fatal(m.Ball)
			}
		} else {
			g := &m.Players[m.Teams[1].Slots[0]]
			g.P = Vec{Length - .4, Width / 2}
			m.readShot()
			if g.pose(m.Tick) != "dive" {
				t.Fatal("expected lateral push")
			}
		}
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		copy, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		for range 100 {
			m.TickOnce()
			copy.TickOnce()
		}
		a, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		b, err := copy.Save()
		if err != nil || !bytes.Equal(a, b) {
			t.Fatal("changed on recovery", err)
		}
	}
	m := shotFixture(t, 0, 0)
	m.Ball.ReboundShot = true
	raw, _ := m.Save()
	if _, err := Recover(raw); err == nil {
		t.Fatal("orphan post rebound accepted")
	}
}

func TestShotExecution(t *testing.T) {
	m := shotFixture(t, 0, 0)
	p := &m.Players[m.Ball.Last]
	m.Ball.P.X = Length - 9
	p.P = m.Ball.P
	p.Facing = Vec{1, 0}
	m.Ball.Owner = m.Ball.Last
	p.Finish, p.Strike = .95, .70
	good := m.shotPlan(p, 9, 2, false, false)
	p.Finish = .3
	weak := m.shotPlan(p, 9, 2, false, false)
	p.Finish = .95
	p.V = Vec{0, 4}
	p.Facing = Vec{0, 1}
	rushed := m.shotPlan(p, 9, 0, false, false)
	m.Ball.Owner = -1
	first := m.shotPlan(p, 9, 0, false, false)
	heading := m.shotPlan(p, 9, 0, false, true)
	if !(weak.scatter > good.scatter && rushed.scatter > good.scatter && first.scatter > rushed.scatter && heading.pace < first.pace) {
		t.Fatal(good, weak, rushed, first, heading)
	}
	// Sample actual launches with the same random streams and no keeper.
	m.Teams[1].Slots[0] = -1
	p.V = Vec{}
	p.Facing = Vec{1, 0}
	var sums [2]float64
	for k, skill := range []float64{.95, .30} {
		p.Finish = skill
		m.Random = 321321
		for range 1000 {
			m.Ball.Owner = m.Ball.Last
			m.strike(m.Ball.Last, false, false)
			yaw := math.Atan2(m.Ball.V.Y, m.Ball.V.X)
			sums[k] += yaw * yaw
			p.Facing = Vec{1, 0}
		}
	}
	if sums[0] >= sums[1] {
		t.Fatal("skill did not reduce dispersion", sums)
	}
	t.Log("RMS yaw in radians", math.Sqrt(sums[0]/1000), math.Sqrt(sums[1]/1000))
}

// In game 110 the celebrating runner and a defender crossed their centres
// within a single step. Separating on the new side accelerated both.
func TestPostGoalCrossing(t *testing.T) {
	m := laneFixture(t)
	m.Tick = 915
	a, b := &m.Players[4], &m.Players[m.Teams[1].Slots[1]]
	a.P, a.V, a.Target = Vec{57.578, 22.881}, Vec{4.903, 5.326}, Vec{62.742, 30.132}
	b.P, b.V, b.Target = Vec{58.067, 23.211}, Vec{-6.457, -2.089}, Vec{52, 21}
	before, otherBefore := a.P, b.P
	m.move()
	if a.P.Sub(b.P).Dot(before.Sub(otherBefore)) <= 0 || a.P.Sub(b.P).Len() < .589 || a.P.Sub(before).Len() > .6 || b.P.Sub(otherBefore).Len() > .6 {
		t.Fatal("players accelerated through each other", a.P, b.P)
	}
}

func TestPenaltyWaitingPositions(t *testing.T) {
	for s := range 2 {
		m := laneFixture(t)
		for i := range m.Players {
			m.Players[i].P = m.spot(s, Length-4, Width/2)
		}
		m.stop(s, "penalty", m.spot(s, Length-9, Width/2), 7*Hz)
		if m.Restart.TakeAt != m.Tick+7*Hz {
			t.Fatal("changed earliest restart")
		}
		for side, team := range m.Teams {
			for slot, i := range team.Slots {
				if i < 0 || i == m.Restart.Taker {
					continue
				}
				pos := m.Players[i].Target
				if slot == 0 {
					if side != s && m.attacking(side, pos.X) > .15 {
						t.Fatal("keeper left line", pos)
					}
				} else if m.inArea(1-s, pos) || m.attacking(s, pos.X) > Length-9 {
					t.Fatal("player targets the penalty lane", side, slot, pos)
				}
			}
		}
	}
}

func TestShotAcrossGoalLine(t *testing.T) {
	for side := range 2 {
		m := shotFixture(t, side, 1.12)
		g := m.Teams[1-side].Slots[0]
		p := &m.Players[g]
		p.P = m.spot(side, Length-.14, Width/2)
		m.Ball.P = m.spot(side, Length-.55, Width/2+1.12)
		m.Ball.Launched = m.Tick - 1
		m.advanceBall()
		if m.Score[side] != 1 || m.Teams[1-side].Stats.Interceptions != 0 {
			t.Fatal("keeper made a second outfield stretch on the goal line", m.Events)
		}
	}
}
