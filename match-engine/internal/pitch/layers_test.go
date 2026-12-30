package pitch

import "testing"

func TestLayerFollow(t *testing.T) {
	for s := range 2 {
		for _, offset := range []float64{0, 1.2} {
			m := shotFixture(t, s, offset)
			i := m.Teams[1-s].Slots[0]
			g := &m.Players[i]
			g.P = m.spot(s, Length-2.45, Width/2)
			g.Busy = m.Tick + 6
			g.animate(m.Tick-4, "save", 15)
			m.advanceBall()
			if (m.Teams[1-s].Stats.Saves == 1) != (offset == 0) || m.Ball.Owner >= 0 {
				t.Fatal("keeper still present, cannot catch or leap", s, offset, m.Ball.Flight)
			}
		}
	}
}
func TestLayerRebound(t *testing.T) {
	for s := range 2 {
		for _, kind := range []string{"parry", "deflection"} {
			m := shotFixture(t, s, 0)
			i := m.Teams[1-s].Slots[3]
			p := &m.Players[i]
			p.P = m.spot(s, Length-2.25, Width/2)
			p.Facing = Vec{-m.SideSign(s), 0}
			b := &m.Ball
			b.Last = m.Teams[1-s].Slots[0]
			b.Flight = kind
			b.V = Vec{m.SideSign(s), 0}
			b.Launched = m.Tick - 10
			m.advanceBall()
			if b.Owner >= 0 || b.P.Sub(p.P).Len() < .6 {
				t.Fatal("rebound teleported to foot", s, kind, b.Flight)
			}
		}
	}
}

func TestLayerLedger(t *testing.T) {
	for s := range 2 {
		for _, flight := range []string{"parry", "deflection"} {
			for _, slot := range []int{-1, 0, 2} {
				m := shotFixture(t, s, 0)
				i := m.Teams[1-s].Slots[max(slot, 0)]
				if slot < 0 {
					i = m.Teams[s].Slots[6]
				}
				b := &m.Ball
				b.Flight, b.Spill, b.Last, b.Launched, b.V = flight, true, m.Teams[1-s].Slots[1], m.Tick-10, Vec{}
				if flight == "parry" {
					b.Last = m.Teams[1-s].Slots[0]
				}
				m.Players[i].P = b.P
				n := len(m.Events)
				m.advanceBall()
				if b.Owner != i || b.Spill || len(m.Events) != n+1 {
					t.Fatal(s, flight, slot, b.Owner, b.Flight, m.Events[n:])
				}
				k := m.Events[n]
				if k.Kind != "receive" || k.Actor != i || k.Other != -1 || k.Technique != "rebound" {
					t.Fatal(k)
				}
				for _, team := range m.Teams {
					stats := team.Stats
					if stats.Interceptions+stats.Saves+stats.Completed+stats.OnTarget != 0 {
						t.Fatal(stats)
					}
				}
			}
		}
	}
}
func TestLayerLine(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		p := &m.Players[i]
		dir := Vec{m.SideSign(s), 0}
		m.Events = []Event{{Kind: "receive", Side: s, Actor: i, Other: m.Teams[s].Slots[2], Tick: m.Ball.Launched, Flight: "pass"}}
		p.V = dir.Times(4)
		if m.turnOut(i, 2) <= 2 || p.Target.Sub(p.P).Dot(dir) < 2 {
			t.Fatal("lost free stride", s, p.Target)
		}
		team := &m.Teams[1-s]
		for j, y := range []float64{0, -1, 1} {
			m.Players[team.Slots[1+j]].P = p.P.Add(dir.Times(1.3)).Add(Vec{0, y})
		}
		if m.turnOut(i, 2) != 2 {
			t.Fatal("ran through a crowd", s)
		}
		trail, lead := &m.Players[team.Slots[1]], &m.Players[team.Slots[2]]
		trail.P = p.P.Sub(dir.Times(2))
		lead.P = p.P.Add(dir.Times(3))
		m.Players[team.Slots[3]].P = p.P.Add(dir.Times(7))
		team.StepUntil = m.Tick + 9
		m.Events = append(m.Events, Event{Kind: "poke", Tick: m.Tick - 1, Side: 1 - s})
		m.behindPress()
		if team.StepUntil != 0 || lead.Target.Sub(p.P).Dot(dir) <= 0 || trail.Target.Sub(p.P).Dot(dir) <= 0 || trail.Target.Y == p.P.Y {
			t.Fatal("no stagger", s, p.P, trail.Target, lead.Target)
		}
	}
}

func TestLayerSweep(t *testing.T) {
	for _, a := range []float64{.4, 1, 1.8} {
		for _, b := range []float64{-.15, .31, .61, .83, 1.2} {
			for _, speed := range []float64{.27, .79, 1.75} {
				for _, rate := range []float64{0, .27, .12} {
					d, v := Vec{a, b}, Vec{-speed, 0}
					u, hit := expandingEntry(d, v, .35, rate)
					first := 2.
					for k := 0; k <= 10000; k++ {
						dt := float64(k) / 1e4
						if d.Add(v.Times(dt)).Len() <= .35+rate*dt {
							first = dt
							break
						}
					}
					if (first <= 1) != (hit && u <= 1) || first <= 1 && (u > first+1e-8 || u < first-.000101) {
						t.Fatal(d, v, rate, first, u, hit)
					}
				}
			}
		}
	}
}
func TestLayerGuard(t *testing.T) {
	for s := range 2 {
		for _, y := range []float64{-.8, .8} {
			m := shotFixture(t, s, y)
			i := m.Teams[1-s].Slots[0]
			g := &m.Players[i]
			g.P = m.spot(s, Length-2.45, Width/2)
			g.Busy = m.Tick + 9
			g.animate(m.Tick-8, "dive", 20)
			g.V = Vec{0, 2}
			m.advanceBall()
			if (m.Teams[1-s].Stats.Saves == 1) != (y > 0) || m.Ball.Owner >= 0 {
				t.Fatal(s, y, m.Ball.Flight)
			}
		}
	}
}

func TestLayerMiss(t *testing.T) {
	for side := range 2 {
		for n := int64(1); n <= 64; n++ {
			// At ground level a centered ball fits between the shins.
			// Against the trunk the same centered path must hit.
			for _, probe := range [][3]float64{{0, Radius, 0}, {.20, Radius, 1}, {0, .92, 1}, {.64, Radius, 0}} {
				offset, z, blocks := probe[0], probe[1], probe[2] == 1
				m := match(t, n)
				m.Tick = 99
				m.Restart = nil
				for i := range m.Players {
					m.Players[i].P = Vec{9, 6}
				}
				k, j := m.Teams[1-side].Slots[0], m.Teams[1-side].Slots[1]
				m.Players[j].P = m.spot(side, 62.4, 21+offset)
				m.Players[j].Facing = Vec{-m.SideSign(side), 0}
				m.Players[k].P = m.spot(side, 63.6, 21)
				m.Ball = Ball{P: m.spot(side, 61.85, 21), Z: z, V: Vec{24 * m.SideSign(side), 0}, Last: m.Teams[side].Slots[7], Intended: -1, Owner: -1, Flight: "shot", Launched: 98}
				start := len(m.Events)
				m.advanceBall()
				if len(m.Events) <= start {
					t.Fatal("lost contact", n, side, offset)
				}
				e := m.Events[start]
				if blocks && (e.Actor != j || e.Kind != "deflection") || !blocks && (e.Actor != k || e.Kind != "save" || m.Teams[1-side].Stats.Saves != 1) {
					t.Fatal("order", side, n, offset, m.Events[start:])
				}
			}
		}
	}
}

func TestLayerGather(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		p := &m.Players[i]
		m.Ball = Ball{P: p.P.Add(Vec{.68 * m.SideSign(s), 0}), Z: Radius, Owner: -1, Intended: -1, Last: m.Teams[1-s].Slots[0], Launched: m.Tick - 9, Flight: "parry", Spill: true}
		m.resolveTouch(touch{kind: "control", player: i, height: Radius, rangeTo: .68}, false)
		if !m.Ball.Spill || m.Ball.Gather == nil || m.Ball.Owner != -1 {
			t.Fatal("premature control", m.Ball)
		}
		raw, _ := m.Save()
		other, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		for range 20 {
			m.TickOnce()
			other.TickOnce()
		}
		a, _ := m.Save()
		b, _ := other.Save()
		if string(a) != string(b) {
			t.Fatal("gather replay drift")
		}
		older, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		older.Version = "pitch/20"
		bad, _ := older.Save()
		if _, err = Recover(bad); err == nil {
			t.Fatal("accepted a future recovery")
		}
		older.Version = Version
		older.trap(i)
		older.Ball.Spill = true
		bad, _ = older.Save()
		if _, err = Recover(bad); err == nil {
			t.Fatal("recovered twice")
		}
		m = shotFixture(t, s, 0)
		i = m.Teams[s].Slots[7]
		p = &m.Players[i]
		p.P = m.Ball.P
		m.Ball.Flight = "deflection"
		m.Ball.Spill = true
		m.Ball.Last = m.Teams[1-s].Slots[2]
		m.Ball.V.X = 35 * m.SideSign(s)
		m.resolveTouch(touch{player: i, kind: "control", height: Radius, rangeTo: .7}, false)
		if !m.Ball.Spill || m.Ball.Owner >= 0 || m.Events[len(m.Events)-1].Kind != "miscontrol" || m.Teams[s].Stats.Interceptions != 0 {
			t.Fatal("failed touch credited", m.Ball)
		}
		m.secureBall(touch{player: m.Teams[1-s].Slots[4], kind: "header", height: 1.68})
		if m.Ball.Spill || m.Teams[1-s].Stats.Interceptions != 0 {
			t.Fatal("header intercepted a spill")
		}
	}
}

func TestLayerWoodwork(t *testing.T) {
	post := Event{Kind: "post", Flight: "shot"}
	block := Event{Kind: "deflection", Flight: "post"}
	bounce := Event{Kind: "bounce"}
	if !ReboundSource([]Event{post, block, bounce}) || ReboundSource([]Event{post, bounce}) || ReboundSource([]Event{block, bounce}) || ReboundSource([]Event{post, block, {Kind: "receive"}, bounce}) {
		t.Fatal("frame and body order")
	}
}

func TestLayerWhistle(t *testing.T) {
	for _, stage := range []Stage{First, Second} {
		m := shotFixture(t, 0, 0)
		m.Stage = stage
		m.Ball.Spill = true
		m.Ball.Flight = "parry"
		m.Ball.Last = m.Teams[1].Slots[0]
		m.endPeriod()
		if m.Ball.Spill || m.Ball.Owner >= 0 || (stage == First && m.Stage != Interval) || (stage == Second && m.Stage != Finished) {
			t.Fatal("phantom recovery at whistle", stage)
		}
	}
}
