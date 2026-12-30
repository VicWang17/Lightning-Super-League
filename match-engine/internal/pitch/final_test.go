package pitch

import (
	"bytes"
	"math"
	"testing"
)

func TestFinalKeeperRace(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		for side := range 2 {
			for k, j := range m.Teams[side].Slots {
				if k > 0 {
					m.Players[j].P = m.spot(s, 25, 3+float64(k))
				}
			}
		}
		i := m.Teams[s].Slots[6]
		g := &m.Players[m.Teams[1-s].Slots[0]]
		b := &m.Ball
		b.P = m.spot(s, 51, 21)
		b.Z = Radius
		m.kick(i, Vec{7 * m.SideSign(s), 0}, 0, "pass", m.Teams[s].Slots[7])
		base := g.P
		g.Target = base
		m.defendSpace(g)
		if g.Target != base {
			t.Fatal("read before reaction")
		}
		b.Launched -= 9
		m.defendSpace(g)
		if m.attacking(1-s, g.Target.X) <= 4 || !m.inArea(1-s, g.Target) {
			t.Fatal("failed to attack loose ball", g.Target)
		}
		choice := g.Target
		g.Target = base
		b.Intended = -1
		m.defendSpace(g)
		if g.Target != choice {
			t.Fatal("using intended receiver")
		}
		g.Target = base
		m.Players[i].P = m.spot(s, 53, 21)
		m.defendSpace(g)
		if g.Target != base {
			t.Fatal("late charge despite earlier contact")
		}
		m.Players[i].P = m.spot(s, 25, 7)
		b.P.Y = 5
		m.defendSpace(g)
		if g.Target != base {
			t.Fatal("left area to catch")
		}
		b.P.Y = 21
		b.Flight = "shot"
		m.defendSpace(g)
		if g.Target != base {
			t.Fatal("ignored shot reaction")
		}
	}
}

func TestFinalTurnAndRelease(t *testing.T) {
	for s := range 2 {
		for _, blocked := range []bool{false, true} {
			m := channel(t, s)
			i, j := m.Ball.Owner, m.Teams[s].Slots[5]
			p, q := &m.Players[i], &m.Players[j]
			for _, z := range m.Teams[1-s].Slots {
				m.Players[z].P = m.spot(s, 59, 5)
			}
			p.P = m.spot(s, 50, 20)
			p.Facing = Vec{m.SideSign(s), 0}
			q.P = m.spot(s, 42, 22)
			q.Target = q.P
			m.trap(i)
			if !m.shapePass(i, j, false, false) || m.Ball.Plan.StrikeAt <= m.Tick || m.Ball.Owner != i {
				t.Fatal("instant reverse")
			}
			a := m.Ball.Plan
			if blocked {
				m.Players[m.Teams[1-s].Slots[4]].P = m.spot(s, 47, 21)
			}
			for m.Tick < a.StrikeAt {
				m.Tick++
				old := p.Facing
				m.moveWithCheck()
				if old.Dot(p.Facing) < math.Cos(.20+.12*p.Touch)-1e-8 {
					t.Fatal("unbounded rotation")
				}
			}
			m.finishTurn(i, a)
			if m.Ball.Plan != nil || blocked && (m.Ball.Owner != i || m.Teams[s].Stats.Passes != 0) || !blocked && (m.Ball.Intended != j || m.Teams[s].Stats.Passes != 1) {
				t.Fatal("wrong commitment after rotation", s, blocked, m.Ball)
			}
		}
	}
}
func TestFinalSupportAndScreen(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		slots := m.Teams[s].Slots
		via, from, runner := slots[4], slots[5], slots[3]
		p := &m.Players[runner]
		if unit, _, _ := role(m.Teams[s].Shape, p.Slot); unit != 2 {
			t.Fatal("need a midfielder to check the last screen")
		}
		for k, j := range slots {
			m.Players[j].P = m.spot(s, 18, 4+float64(k))
		}
		for _, i := range m.Teams[1-s].Slots {
			m.Players[i].P = m.spot(s, 60, 4)
		}
		at := m.spot(s, 47, 21)
		m.Players[via].P = at
		m.Players[from].P = m.spot(s, 40, 21)
		p.P = m.spot(s, 48, 14)
		p.Target = p.P
		m.triangle(s, via, from, runner, at, 0)
		if p.P != p.Target {
			t.Fatal("moved anchor")
		}
		m.triangle(s, via, from, -1, at, 0)
		if p.P == p.Target || p.Target.Sub(at).Len() < 4 {
			t.Fatal("no separate outlet")
		}
		p.RunUntil = 0
		p.Target = p.P
		for _, j := range slots {
			if j != via && j != runner && j != from {
				m.Players[j].P = m.spot(s, 55, 4)
			}
		}
		m.triangle(s, via, from, -1, at, 0)
		if p.P != p.Target {
			t.Fatal("vacated last screen")
		}
	}
}
func TestFinalRestoreTurn(t *testing.T) {
	m, err := New(labSpec(97031, 0))
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != Finished && (m.Ball.Plan == nil || !m.Ball.Plan.Turning) {
		m.TickOnce()
	}
	if m.Stage == Finished {
		t.Fatal("fixture has no turn")
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	other, err := Recover(raw)
	if err != nil {
		t.Fatal(err)
	}
	stale := *m
	stale.Version = "pitch/13"
	wrong, err := stale.Save()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Recover(wrong); err == nil {
		t.Fatal("earlier replay accepted turn")
	}
	m.Advance(m.Tick + 300)
	other.Advance(other.Tick + 300)
	a, err := m.Save()
	b, e := other.Save()
	if err != nil || e != nil || !bytes.Equal(a, b) {
		t.Fatal("diverged on turn recovery")
	}
}

func TestFinalPassingSeparation(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		owner := &m.Players[m.Ball.Owner]
		q := &m.Players[m.Teams[s].Slots[5]]
		m.Ball.P = m.spot(s, 47, 18)
		axis := Vec{m.SideSign(s), 0}
		d := delivery{point: m.spot(s, 50, 18), ground: 8}
		q.Touch = .5
		q.P = m.spot(s, 48.9, 18)
		q.V = axis.Times(-3)
		closing := m.firstContactCost(owner, q, d)
		q.V = axis.Times(3)
		opening := m.firstContactCost(owner, q, d)
		q.P = m.spot(s, 47.6, 18)
		overlap := m.firstContactCost(owner, q, d)
		q.P = m.spot(s, 54, 18)
		if overlap <= closing || closing <= opening || opening != 0 || m.firstContactCost(owner, q, d) != 0 {
			t.Fatal("cost should follow actual room to play", s, overlap, closing, opening)
		}
	}
}

func TestFinalCoverReadsFlight(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		for side := range 2 {
			for k, j := range m.Teams[side].Slots {
				p := &m.Players[j]
				p.P = m.spot(s, 25, 3+float64(k))
				p.V = Vec{}
				p.Mark = 0
			}
		}
		slots := m.Teams[1-s].Slots
		first, spare := &m.Players[slots[1]], &m.Players[slots[2]]
		first.P, spare.P = m.spot(s, 54, 28), m.spot(s, 57, 23)
		first.Target, spare.Target = first.P, spare.P
		runner := m.Teams[s].Slots[7]
		m.Players[runner].P = m.spot(s, 55, 27)
		m.Ball.P = m.spot(s, 51, 28)
		m.Ball.Z = Radius
		m.kick(m.Teams[s].Slots[5], Vec{8 * m.SideSign(s), 0}, 0, "pass", runner)
		m.trackDelivery(1 - s)
		if first.P != first.Target || spare.P != spare.Target {
			t.Fatal("anticipated unseen kick")
		}
		m.Ball.Launched -= 3
		m.trackDelivery(1 - s)
		intercept, cut := first.Target, spare.Target
		if intercept == first.P || cut == spare.P || cut.Y > Width/2+3 || cut.Sub(intercept).Len() < 3 {
			t.Fatal("expected separate challenge and inside cover", intercept, cut)
		}
		first.Target, spare.Target = first.P, spare.P
		m.Ball.Intended = -1
		m.trackDelivery(1 - s)
		if first.Target != intercept || spare.Target != cut {
			t.Fatal("read hidden receiver")
		}
		first.Target, spare.Target = first.P, spare.P
		danger := m.Teams[s].Slots[6]
		other := &m.Players[danger]
		spare.P = m.spot(s, 60, 19)
		other.P = spare.P
		spare.Target = spare.P
		spare.Mark = danger + 1
		m.trackDelivery(1 - s)
		if spare.Target != spare.P {
			t.Fatal("left a closer marked attacker unguarded")
		}
	}
}
