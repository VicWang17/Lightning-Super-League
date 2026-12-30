package pitch

import (
	"bytes"
	"testing"
)

func TestRebuildCharge(t *testing.T) {
	for s := range 2 {
		for _, depth := range []float64{9.5, 10, 10.01} {
			m := channel(t, s)
			i, j := m.Teams[1-s].Slots[2], m.Ball.Owner
			p, q := &m.Players[i], &m.Players[j]
			q.P = m.spot(s, Length-depth, Width/2)
			p.Facing = q.Facing
			p.P = q.P.Sub(q.Facing.Times(.44))
			m.Ball.P = q.P.Add(q.Facing.Times(.32))
			var origin positions
			for k := range m.Players {
				origin[k] = m.Players[k].P
			}
			origin[i] = p.P.Sub(p.Facing.Times(.36))
			c := m.contactCall(&origin)
			if c.reason != "charge" || c.victim != j || c.offender != i || c.at <= 0 || c.at >= 1 {
				t.Fatal("rear impact", s, c)
			}
			m.Ball.Owner = -1
			m.Ball.Flight = "pass"
			if m.contactCall(&origin).reason != "" {
				t.Fatal("off-ball foul")
			}
			m.Ball.Flight = "loose"
			for _, last := range []int{i, j} {
				m.Ball.Last = last
				if d := m.contactCall(&origin); d.reason != "second" || d.offender != i || d.victim != j {
					t.Fatal("last toucher bias", s, d)
				}
			}
			m.Ball.P = q.P.Add(q.Facing.Times(3))
			if m.contactCall(&origin).reason != "" {
				t.Fatal("foul away from ball")
			}
			m.Ball.Owner = j
			m.Ball.P = q.P
			origin[j] = q.P.Sub(p.Facing.Times(.36))
			if m.contactCall(&origin).reason != "" {
				t.Fatal("parallel travel")
			}
			origin[j] = q.P
			p.P = q.P.Sub(q.Facing.Times(.57))
			origin[i] = p.P.Sub(p.Facing.Times(.05))
			if m.contactCall(&origin).reason != "" {
				t.Fatal("light bump")
			}
			m.whistle(c)
			why, delay := "free", 4*Hz
			if depth <= 10 {
				why, delay = "penalty", 7*Hz
			}
			if m.Teams[1-s].Stats.Fouls != 1 || m.Restart == nil || m.Restart.Side != s || m.Restart.Why != why || m.Restart.TakeAt != m.Tick+delay {
				t.Fatal("restart", s, depth, m.Restart)
			}
		}
	}
}

func TestRebuildSupportFoot(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j := m.Teams[1-s].Slots[2], m.Ball.Owner
		p, q := &m.Players[i], &m.Players[j]
		p.P = q.P.Sub(q.Facing.Times(.8))
		q.FootPhase = .5
		a := Challenge{Defender: i, Aim: q.P.Add(q.Facing.Times(.1)), Slide: true}
		m.Ball.P = q.P.Sub(q.Facing.Times(.4))
		if m.trip(j, &a) {
			t.Fatal("played ball first")
		}
		m.Ball.P = q.P.Add(q.Facing.Times(.36))
		a.Slide = false
		if m.trip(j, &a) {
			t.Fatal("standing brush")
		}
		a.Slide = true
		if !m.trip(j, &a) || m.Restart == nil || m.Restart.Why != "free" || m.Teams[1-s].Stats.Fouls != 1 {
			t.Fatal("slide through boot")
		}
	}
}

func TestRebuildChronology(t *testing.T) {
	for _, at := range []float64{.05, .9} {
		m := channel(t, 0)
		i, j := m.Teams[1].Slots[1], m.Ball.Owner
		m.Ball = Ball{Owner: -1, Last: i, Flight: "loose", Z: Radius, P: Vec{27, .1}, V: Vec{0, -12}}
		m.collision = impactCall{i, j, at, m.Ball.P, "second"}
		m.follow(nil, nil)
		if m.Restart == nil || (m.Restart.Why == "free") != (at < .1) || (m.Teams[1].Stats.Fouls == 1) != (at < .1) || m.collision.reason != "" {
			t.Fatal("exit vs contact", at, m.Restart)
		}
	}
}
func TestRebuildBoot(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j := m.Teams[1-s].Slots[1], m.Ball.Owner
		p := &m.Players[j]
		p.Busy = m.Tick + 7
		foot := p.P.Add(p.carryFoot(p.Facing))
		m.Ball = Ball{Owner: -1, Last: i, Flight: "loose", Z: Radius, P: foot, V: p.Facing.Times(10), Scramble: &Dispute{i, j}}
		a := path{start: foot, delta: p.Facing.Times(.5), z: Radius}
		if _, ok := m.liveEncounter(j, a, p.P, p.P, 1); ok {
			t.Fatal("repeated impact while separating")
		}
		a.start = foot.Sub(a.delta)
		h, ok := m.liveEncounter(j, a, p.P, p.P, 1)
		if !ok || h.kind != "planted" || h.at <= 0 || h.at >= 1 {
			t.Fatal("missed boot", h)
		}
		m.resolveTouch(h, false)
		if m.Ball.Owner >= 0 || p.Busy != m.Tick+7 || m.Ball.V.Dot(p.Facing) >= 0 || m.Ball.Scramble == nil {
			t.Fatal("passive deflection", m.Ball)
		}
	}
}
func TestRebuildLoad(t *testing.T) {
	m := channel(t, 0)
	p := &m.Players[m.Ball.Owner]
	v := p.Facing.Times(5)
	reach := m.pokingDistance(p, v, 1)
	p.commitLeg(.6)
	cut := p.cutStep(v, 1).Len()
	p.commitLeg(.6)
	if cut >= 1 || p.cutStep(v, 1).Len() >= cut || m.pokingDistance(p, v, 1) >= reach || p.Load > 1 {
		t.Fatal("repeated efforts")
	}
	run := *p
	run.V = v
	run.regainBase()
	p.regainBase()
	if run.Load <= p.Load {
		t.Fatal("recovery during chase")
	}
	for range 3 * Hz {
		p.regainBase()
	}
	if p.Load != 0 || m.pokingDistance(p, v, 1) != reach {
		t.Fatal("residual debt")
	}
}
func TestRebuildSnapshot(t *testing.T) {
	m, err := New(labSpec(173340, 0))
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != Finished {
		m.TickOnce()
		for i, p := range m.Players {
			if p.Load == 0 {
				continue
			}
			raw, err := m.Save()
			if err != nil {
				t.Fatal(err)
			}
			clone, err := Recover(raw)
			if err != nil || clone.Players[i].Load != p.Load {
				t.Fatal("missing load", err)
			}
			for _, bad := range []float64{-.01, 1.1, p.Load} {
				broken, _ := Recover(raw)
				broken.Players[i].Load = bad
				if bad == p.Load {
					broken.Version = "pitch/19"
				}
				b, e := broken.Save()
				if e == nil {
					if _, e = Recover(b); e == nil {
						t.Fatal("invalid load accepted", bad)
					}
				}
			}
			for range 24 {
				m.TickOnce()
				clone.TickOnce()
				a, e1 := m.Save()
				b, e2 := clone.Save()
				if e1 != nil || e2 != nil || !bytes.Equal(a, b) {
					t.Fatal("recovery drift", m.Tick)
				}
			}
			return
		}
	}
	t.Fatal("no load")
}
func TestRebuildRace(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		m.Ball = Ball{Owner: -1, Last: m.Teams[1-s].Slots[2], P: m.spot(s, 20, 21), Z: Radius, Flight: "loose"}
		r := m.Teams[s].Slots
		p, q := &m.Players[r[1]], &m.Players[r[2]]
		p.P = m.spot(s, 20, 21.35)
		p.Busy = m.Tick + 2*Hz
		q.P = m.spot(s, 21, 21)
		keeper := m.Players[r[0]].Target
		m.raceForLoose(s)
		if q.Target != m.Ball.P || m.attacking(s, p.Target.X) >= 20 || p.Target.Sub(q.Target).Len() < 2 || m.Players[r[0]].Target != keeper {
			t.Fatal("chaser and cover", s, p.Target, q.Target)
		}
	}
}

func TestRebuildExit(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		r := m.Teams[s].Slots
		via, from := r[1], r[0]
		m.Ball.P = m.Players[from].P
		at := m.Players[via].P
		for k, i := range r {
			if k > 2 {
				m.Players[i].Busy = m.Tick + 3*Hz
			}
		}
		m.Players[r[2]].P = m.spot(s, 23, 17)
		a := delivery{point: at}
		w := passWindow{flight: .65, receive: 1.2}
		free := m.exitTime(from, via, a, w)
		m.Players[m.Teams[1-s].Slots[2]].P = m.spot(s, 18, 13.5)
		closed := m.exitTime(from, via, a, w)
		if free <= closed || free <= 0 {
			t.Fatal("cover shadow", s, free, closed)
		}
	}
}

func TestRebuildShape(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		r := m.Teams[1-s].Slots
		a, b, c := &m.Players[r[1]], &m.Players[r[2]], &m.Players[r[3]]
		at := m.spot(s, 51, 21)
		m.Players[m.Ball.Owner].P = at
		m.Ball.P = at
		a.P, b.P, c.P = m.spot(s, 51.6, 21), m.spot(s, 52, 22), m.spot(s, 52, 20)
		a.Target, b.Target, c.Target = at, at, at
		mark := m.Teams[s].Slots[7]
		m.Players[mark].P = m.spot(s, 53, 16)
		c.Mark = mark + 1
		team := &m.Teams[1-s]
		team.StepUntil = m.Tick + 18
		m.Events = []Event{{Tick: m.Tick - 12, Kind: "poke"}, {Tick: m.Tick - 1, Kind: "receive"}}
		m.repairBlock()
		if team.StepUntil != 0 || team.Reorganize < m.Tick+4 || m.attacking(s, b.Target.X) < 53 || c.Target.Sub(m.Players[mark].P).Len() > 2.5 {
			t.Fatal("missing screen or deserted mark", s, a.Target, b.Target, c.Target, team.StepUntil)
		}
		for _, e := range []Event{{Tick: m.Tick, Kind: "pass"}, {Tick: m.Tick, Kind: "foul"}, {Tick: m.Tick - 2*Hz - 1, Kind: "poke"}} {
			m.Events = []Event{{Tick: m.Tick - 2*Hz - 2, Kind: "poke"}, e}
			team.StepUntil = m.Tick + 18
			b.Target = at
			m.repairBlock()
			if b.Target != at || team.StepUntil != m.Tick+18 {
				t.Fatal("obsolete scramble", s, e)
			}
		}
	}
}
