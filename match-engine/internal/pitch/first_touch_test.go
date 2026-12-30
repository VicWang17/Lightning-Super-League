package pitch

import (
	"bytes"
	"testing"
)

func TestReceivingUnderPressure(t *testing.T) {
	for s := range 2 {
		for _, technique := range []float64{.28, .96} {
			m := channel(t, s)
			i, j := m.Teams[s].Slots[1], m.Teams[s].Slots[4]
			p := &m.Players[j]
			p.Touch = technique
			p.Facing = Vec{-m.SideSign(s), 0}
			at := p.P.Add(p.Facing.Times(.74))
			m.Ball = Ball{Last: i, Intended: j, Owner: -1, P: at, V: Vec{19 * m.SideSign(s), 0}, Z: Radius, Launched: m.Tick - 15, Flight: "pass"}
			m.Teams[s].Stats.Passes++
			m.arrival(touch{player: j, kind: "control", rangeTo: .7, height: Radius})
			if m.Ball.Owner != -1 || m.Teams[s].Stats.Completed != 0 {
				t.Fatal("credited before the ball came under control")
			}
			if technique < .5 {
				if m.Ball.Flight != "loose" || m.Ball.Last != j || m.Ball.V.X*m.SideSign(s) >= 0 || m.Ball.V.Len() > 19 || p.Busy <= m.Tick {
					t.Fatal("bad rebound", m.Ball)
				}
				if m.Events[len(m.Events)-1].Kind != "miscontrol" {
					t.Fatal("missing loose touch")
				}
				// Competition for a loose ball does not confer a clearance period.
				k := m.Teams[1-s].Slots[4]
				m.Players[k].P = at.Add(p.Facing.Times(.38))
				m.advanceBall()
				if m.Ball.Owner != k || m.Teams[s].Stats.Completed != 0 || m.Teams[1-s].Stats.Interceptions != 1 {
					t.Fatal("second ball unaccounted for", m.Ball)
				}
				continue
			}
			if m.Ball.Gather == nil || m.Ball.P != at {
				t.Fatal("missing receiving stroke", m.Ball)
			}
			raw, err := m.Save()
			if err != nil {
				t.Fatal(err)
			}
			clone, err := Recover(raw)
			if err != nil {
				t.Fatal(err)
			}
			for range 4 {
				m.TickOnce()
				clone.TickOnce()
			}
			left, _ := m.Save()
			right, _ := clone.Save()
			if m.Ball.Owner != j || m.Teams[s].Stats.Completed != 1 || !bytes.Equal(left, right) {
				t.Fatal("control or replay mismatch", m.Ball)
			}
			bad, _ := Recover(raw)
			bad.Ball.Gather.From = len(bad.Players)
			broken, _ := bad.Save()
			if _, err = Recover(broken); err == nil {
				t.Fatal("unknown passer accepted")
			}
		}
	}
}

func TestFirstTimeRelay(t *testing.T) {
	for s := range 2 {
		for _, closed := range []bool{false, true} {
			m := channel(t, s)
			i, j, k := m.Teams[s].Slots[1], m.Teams[s].Slots[4], m.Teams[s].Slots[6]
			p := &m.Players[j]
			sign := m.SideSign(s)
			p.P = m.spot(s, 28, 20)
			p.Facing = Vec{sign, 0}
			m.Players[k].P = m.spot(s, 36, 20)
			m.Players[k].Target = m.Players[k].P
			for slot, n := range m.Teams[1-s].Slots {
				m.Players[n].P = m.spot(s, 52, 2+float64(slot)*5)
			}
			m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 28, 21.3)
			if closed {
				m.Players[m.Teams[1-s].Slots[2]].P = m.spot(s, 31, 20)
			}
			for _, n := range m.Teams[s].Slots {
				if n != k && n != j {
					m.Players[n].Busy = m.Tick + 2
				}
			}
			m.Ball = Ball{P: m.spot(s, 27.6, 20), V: Vec{8 * sign, 0}, Z: Radius, Flight: "pass", Last: i, Intended: j, Owner: -1, Launched: m.Tick - 13}
			m.Teams[s].Stats.Passes++
			at := m.Ball.P
			n := len(m.Events)
			m.arrival(touch{player: j, kind: "control", height: Radius, rangeTo: .25})
			if m.Teams[s].Stats.Completed != 1 || m.Events[n].Kind != "receive" {
				t.Fatal("missing receipt")
			}
			if closed {
				if m.Ball.Owner != j || m.Events[n].OneTouch || m.Teams[s].Stats.Passes != 1 {
					t.Fatal("ignored blocker")
				}
			} else if !m.Events[n].OneTouch || len(m.Events) != n+2 || m.Events[n+1].Other != k || m.Ball.Owner != -1 || m.Ball.P != at || m.Ball.Last != j || m.Teams[s].Stats.Passes != 2 {
				t.Fatalf("no direct release at contact %+v", m.Events[n:])
			}
		}
	}
}

// A and B are clear when their pair is first inspected. C then nudges
// A into B. A second check is needed even if no pair shared a participant
// in the first sweep.
func TestCrowdAfterSinglePush(t *testing.T) {
	m := channel(t, 0)
	m.Tick = 201
	a, b, c := m.Teams[0].Slots[1], m.Teams[0].Slots[2], m.Teams[1].Slots[1]
	for j, x := range map[int]float64{a: 20, b: 19.4, c: 20.15} {
		p := &m.Players[j]
		p.P = Vec{x, 20}
		p.Target = p.P
	}
	m.move()
	for _, i := range []int{b, c} {
		if gap := m.Players[a].P.Sub(m.Players[i].P).Len(); gap < .58 {
			t.Fatalf("unresolved overlap %.3f", gap)
		}
	}
}

func TestGatherContested(t *testing.T) {
	for s := range 2 {
		for _, distance := range []float64{.38, .73} {
			m := channel(t, s)
			i := m.Teams[s].Slots[4]
			j := m.Teams[1-s].Slots[3]
			at := m.Players[i].P.Add(Vec{-.72 * m.SideSign(s), 0})
			m.Ball = Ball{Owner: -1, Last: i, Intended: i, P: at, Z: Radius, Flight: "gather", Launched: m.Tick, Gather: &Gathering{From: m.Teams[s].Slots[1], Flight: "pass"}}
			m.Players[j].P = at.Add(Vec{0, distance})
			n := len(m.Events)
			for ticks := 0; ticks < 5 && m.Ball.Owner < 0; ticks++ {
				m.Tick++
				m.advanceBall()
			}
			if distance < .45 {
				if m.Ball.Owner != j || m.Teams[s].Stats.Completed != 0 || len(m.Events) != n+2 || m.Events[n].Kind != "miscontrol" || m.Events[n+1].Kind != "intercept" {
					t.Fatal("lost contact not resolved", m.Ball)
				}
			} else if m.Ball.Owner != i || m.Teams[s].Stats.Completed != 1 || len(m.Events) != n+1 {
				t.Fatal("two overlapping reaches should not reset a controlled inward touch", m.Ball)
			}
		}
	}
}

func TestOutletsMirror(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		a, b, c := m.Teams[s].Slots[1], m.Teams[s].Slots[4], m.Teams[s].Slots[5]
		for k, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 53, 2+5*float64(k))
		}
		p := &m.Players[c]
		m.Players[b].Target = m.spot(s, 26, 20)
		m.Ball = Ball{P: m.spot(s, 20, 20), V: Vec{12 * m.SideSign(s), 0}, Owner: -1, Last: a, Intended: b, Flight: "pass"}
		p.P = m.spot(s, 30, 30)
		p.Target = p.P
		m.offerThird(s, a, b)
		if p.Target.Y >= p.P.Y || m.attacking(s, p.Target.X) <= 30 {
			t.Fatal("no forward angle for third runner", p.Target)
		}
		m.trap(b)
		m.Ball.P = m.spot(s, 26, 10)
		blocker := m.Teams[1-s].Slots[3]
		m.Players[blocker].P = m.spot(s, 29, 27)
		p.Target = m.spot(s, 26, 28)
		before := p.Target
		m.holdFarSide(s, -1, -1, -1, 48)
		if p.Target.Y <= before.Y {
			t.Fatal("did not hold the free flank")
		}
		m.Players[blocker].P = p.Target
		p.Target = before
		m.holdFarSide(s, -1, -1, -1, 48)
		if p.Target != before {
			t.Fatal("kept stretching into coverage")
		}
	}
}
