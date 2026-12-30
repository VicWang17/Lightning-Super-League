package pitch

import (
	"bytes"
	"math"
	"testing"
)

func TestStrideTimingAndSupport(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := m.Players[m.Ball.Owner]
		p.V = Vec{}
		p.stepFeet(false)
		if p.FootPhase != 0 || p.balance(1) != 1 {
			t.Fatal("stationary player stepping")
		}
		p.V = p.Facing.Times(2)
		quick, run := p, p
		run.V = p.Facing.Times(p.top())
		p.stepFeet(false)
		quick.stepFeet(true)
		run.stepFeet(false)
		if !(0 < p.FootPhase && p.FootPhase < quick.FootPhase && quick.FootPhase < run.FootPhase) {
			t.Fatal("cadence detached from speed or preparation")
		}
		run.FootPhase = 1
		if run.balance(1) <= run.balance(-1) {
			t.Fatal("loaded foot offers identical support")
		}
		run.FootPhase = 1.99
		for range 200 {
			run.stepFeet(false)
			if run.FootPhase < 0 || run.FootPhase >= 2 || run.carryFoot(p.Facing).Len() > .45 {
				t.Fatal("gait or control envelope", run.FootPhase)
			}
		}
	}
}
func TestStrideInterception(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Teams[1-s].Slots[2]
		p := &m.Players[i]
		from := m.spot(s, 26, 20)
		vel := Vec{m.SideSign(s), 0}
		m.Ball = Ball{P: from, V: vel.Times(19), Owner: -1, Last: m.Ball.Owner, Intended: m.Teams[s].Slots[6], Z: Radius, Launched: m.Tick - 1, Flight: "pass"}
		p.P = from.Add(vel.Times(.5)).Add(Vec{0, .58})
		p.Facing = from.Sub(p.P).Unit()
		a := path{start: from, delta: vel.Times(.95), z: Radius}
		if _, hit := m.encounter(i, a, p.P, p.P, 1); hit {
			t.Fatal("instant full stretch")
		}
		body := from.Add(vel.Times(.5))
		if h, ok := m.encounter(i, a, body, body, 1); !ok || h.at <= 0 || math.Abs(h.rangeTo-.365) > 1e-8 {
			t.Fatal("missed planted leg", h)
		}
		m.Ball.Launched -= 10
		h, ok := m.encounter(i, a, p.P, p.P, 1)
		if !ok || h.rangeTo <= .58 || h.kind != "stretch" {
			t.Fatal("prepared stretch", h)
		}
		gap := a.xy(h.at).Sub(p.P)
		if math.Abs(gap.Len()-h.rangeTo) > 1e-8 || h.normal.Dot(gap.Unit()) < .99999 {
			t.Fatal("credited closest approach", h)
		}
	}
}

func TestStridePreparationAndWeight(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j := m.Ball.Owner, m.Teams[s].Slots[6]
		p, q := &m.Players[i], &m.Players[j]
		dir := Vec{m.SideSign(s), 0}
		q.P = p.P.Add(dir.Times(18))
		q.Facing = dir.Times(-1)
		q.Target = q.P.Sub(dir.Times(3))
		q.V = dir.Times(-3)
		for k, id := range m.Teams[1-s].Slots {
			m.Players[id].P = m.spot(s, 10, 2+float64(k)*4)
		}
		m.Ball = Ball{P: q.P.Sub(dir.Times(6)), Owner: -1, Last: i, Intended: j, V: dir.Times(16), Launched: m.Tick - 8, Z: Radius, Flight: "pass"}
		old := *q
		m.approachPass()
		if q.Target.Sub(old.Target).Dot(dir) <= 0 || q.P != old.P || q.V != old.V {
			t.Fatal("failed to check stride or moved the player")
		}
		q.Target = old.Target
		q.V = dir.Times(4)
		m.approachPass()
		if q.Target != old.Target {
			t.Fatal("runner braked on through ball")
		}
		q.V = old.V
		d := delivery{q.P, 19, 19}
		soft := m.weightPass(p, q, p.P, d)
		air := m.hangTime(p, q, p.P, d)
		if air != m.loftWindow(p, q, p.P, d).flight || air <= 18./19+.23 || air > 2.15 {
			t.Fatal("flight estimate", air)
		}
		marker := &m.Players[m.Teams[1-s].Slots[1]]
		marker.P = q.P.Sub(dir.Times(1.2))
		m.approachPass()
		urgent := m.weightPass(p, q, p.P, d)
		if q.Target != old.Target || urgent.ground <= soft.ground || urgent.ground > d.ground || m.hangTime(p, q, p.P, d) >= air {
			t.Fatal("time to contest ignored", soft, urgent)
		}
		// Lateral error can alter horizontal pace but not the chosen hang time.
		marker.P = m.spot(s, 8, 11)
		m.trap(i)
		route := m.lead(p, q, m.Ball.P)
		expect := m.loftRise(m.loftWindow(p, q, m.Ball.P, route).flight)
		m.pass(i, j, true, false)
		if math.Abs(m.Ball.VZ-expect) > 1e-10 {
			t.Fatal("preview and real flight disagree")
		}
	}
}

func TestStrideLossCover(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		j := m.Teams[1-s].Slots[7]
		m.Players[j].P = m.spot(s, 9, 12)
		m.trap(j)
		for k, i := range m.Teams[s].Slots {
			p := &m.Players[i]
			p.P = m.spot(s, 13+float64(k), 10+float64(k))
			p.Target = p.P
		}
		var initial positions
		for i := range m.Players {
			initial[i] = m.Players[i].P
		}
		m.emit("intercept", 1-s, j, m.Teams[s].Slots[4], "")
		m.guardLoss()
		changed := 0
		for k, i := range m.Teams[s].Slots {
			p := m.Players[i]
			if p.P != initial[i] || p.V != (Vec{}) {
				t.Fatal("recovery teleported")
			}
			if p.Target != p.P {
				if k == 0 || p.Target.Sub(p.P).X*m.SideSign(s) >= 0 {
					t.Fatal("bad recovery target")
				}
				changed++
			}
			m.Players[i].Target = p.P
		}
		if changed != 2 {
			t.Fatal("expected two distinct players", changed)
		}
		m.Tick += 3*Hz + 1
		m.guardLoss()
		for _, i := range m.Teams[s].Slots {
			if m.Players[i].Target != initial[i] {
				t.Fatal("stale loss")
			}
		}
	}
}

func TestStrideSnapshot(t *testing.T) {
	m := match(t, 17311)
	for m.Stage != Finished && !(m.Ball.delivery() && m.Ball.Intended >= 0 && m.Players[m.Ball.Intended].FootPhase > 0) {
		m.TickOnce()
	}
	if m.Stage == Finished {
		t.Fatal("no moving receiver")
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Recover(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []float64{-1, 2} {
		broken, _ := Recover(raw)
		broken.Players[m.Ball.Intended].FootPhase = v
		z, _ := broken.Save()
		if _, err := Recover(z); err == nil {
			t.Fatal("invalid step accepted")
		}
	}
	broken, _ := Recover(raw)
	broken.Version = "pitch/16"
	z, _ := broken.Save()
	if _, err := Recover(z); err == nil {
		t.Fatal("new phase on an archived player")
	}
	m.Advance(240)
	restored.Advance(240)
	left, _ := m.Save()
	right, _ := restored.Save()
	if !bytes.Equal(left, right) {
		t.Fatal("divergent steps")
	}
}

func TestStrideCoverHandoff(t *testing.T) {
	for s := range 2 {
		for _, scene := range []string{"occupied", "marked", "flight"} {
			m := channel(t, s)
			j := m.Teams[1-s].Slots[7]
			m.Players[j].P = m.spot(s, 12, Width/2)
			m.trap(j)
			for k, i := range m.Teams[s].Slots {
				p := &m.Players[i]
				p.P = m.spot(s, 15+float64(k), 12+float64(k))
				if k == 1 {
					p.P = m.spot(s, 13, Width/2)
				}
				if k == 2 && scene == "occupied" {
					p.P = m.spot(s, 7, Width/2)
				}
				if k > 1 && scene == "marked" {
					p.Mark = m.Teams[1-s].Slots[k-1] + 1
				}
				p.Target = p.P
			}
			m.emit("intercept", 1-s, j, m.Teams[s].Slots[4], "")
			if scene == "flight" {
				m.Ball.Owner, m.Ball.Flight, m.Ball.V = -1, "pass", Vec{0, 14}
			}
			m.guardLoss()
			for k, i := range m.Teams[s].Slots {
				p := m.Players[i]
				if (p.Target != p.P) != (k == 1 && scene != "flight") {
					t.Fatalf("%s: lost defensive assignment, slot %d", scene, k)
				}
			}
		}
	}
}
