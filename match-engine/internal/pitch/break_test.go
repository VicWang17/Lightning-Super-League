package pitch

import (
	"bytes"
	"encoding/json"
	"testing"
)

func counterLane(t *testing.T, s int) *Match {
	t.Helper()
	m := channel(t, s)
	for k, j := range m.Teams[1-s].Slots {
		x := 58.
		if k > 5 {
			x = 14
		}
		m.Players[j].P = m.spot(s, x, 4+float64(k)*4)
	}
	i := m.Ball.Owner
	p := &m.Players[i]
	p.P = m.spot(s, 26, 9)
	p.Target = m.spot(s, 32, 9)
	m.Ball.Last = m.Teams[1-s].Slots[6]
	m.trap(i)
	if !m.liveBreak() {
		t.Fatal("no turnover")
	}
	return m
}

func TestBreakDrive(t *testing.T) {
	for s := range 2 {
		m := counterLane(t, s)
		i := m.Ball.Owner
		p := &m.Players[i]
		control := m.carryingSpeed(p)
		m.driveLane(i)
		if v := m.carryingSpeed(p); v <= control || v > p.top() {
			t.Fatal("runway speed", v, control)
		}
		m.Tick++
		m.stride()
		if p.V.Len() > p.acceleration()*Step+.001 {
			t.Fatal("instant sprint")
		}
		// One stride has consumed real fitness and changed the baseline.
		control = p.top() * (.302 + .11*p.Dribble)
		p.Facing = Vec{-m.SideSign(s), 0}
		m.driveLane(i)
		if m.carryingSpeed(p) != control {
			t.Fatal("running blind")
		}
		p.Facing = Vec{m.SideSign(s), 0}
		m.Players[m.Teams[1-s].Slots[4]].P = m.Ball.P
		m.driveLane(i)
		if m.carryingSpeed(p) != control {
			t.Fatal("sprinting through a marker")
		}
		for _, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 52, 17)
		}
		m.Tick += 3
		if m.liveBreak() {
			t.Fatal("no runners left behind")
		}
		m.startBreak(s)
		if m.Ball.Break != nil {
			t.Fatal("created an unearned transition")
		}
	}
}

func TestBreakRun(t *testing.T) {
	for s := range 2 {
		m := counterLane(t, s)
		slots := m.Teams[s].Slots
		i := slots[6]
		q := &m.Players[i]
		b := &m.Ball
		b.Owner = -1
		b.Intended = slots[3]
		b.Flight = "pass"
		m.Players[b.Intended].Target = m.spot(s, 32, 12)
		q.P = m.spot(s, 33, 18)
		q.V = Vec{4 * m.SideSign(s), 0}
		q.Target = q.P
		q.RunUntil = m.Tick + 2
		m.Tick += 4
		m.followRun(s)
		if q.RunUntil <= m.Tick || m.attacking(s, q.Target.X) <= 35 {
			t.Fatal("run died during flight", q.Target)
		}
		m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 35, 3)
		for k, j := range m.Teams[1-s].Slots {
			if k > 1 {
				m.Players[j].P = m.spot(s, 19, 4)
			}
		}
		m.followRun(s)
		if m.attacking(s, q.Target.X) > m.runLimit(q, 35)+1e-7 {
			t.Fatal("offside braking room", q.Target)
		}
		q.RunUntil = b.Launched
		q.Target = q.P
		m.followRun(s)
		if q.Target != q.P {
			t.Fatal("invented a prior run")
		}
	}
}

func TestBreakWeakSide(t *testing.T) {
	for s := range 2 {
		m := counterLane(t, s)
		slots := m.Teams[s].Slots
		for k, i := range slots {
			if k != 4 {
				m.Players[i].P = m.spot(s, 14, 8)
			}
		}
		q := &m.Players[slots[5]]
		q.P = m.spot(s, 30, 27)
		q.Target = q.P
		m.joinAcross(s, slots[6], slots[3], -1, 49)
		if q.RunUntil <= m.Tick || m.attacking(s, q.Target.X) < 34 || q.Target.Y < 25 {
			t.Fatal("missed switch", q.Target)
		}
		q.RunUntil = 0
		q.Target = q.P
		m.joinAcross(s, slots[6], slots[5], -1, 49)
		if q.RunUntil != 0 {
			t.Fatal("sacrificed anchor")
		}
		m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 30.5, 18)
		m.joinAcross(s, slots[6], slots[3], -1, 49)
		if q.RunUntil != 0 {
			t.Fatal("switch across a blocked lane")
		}
		m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 52, 18)
		for k, i := range slots {
			if k > 0 && k != 4 && k != 5 {
				m.Players[i].P = m.spot(s, 31, 9)
			}
		}
		m.joinAcross(s, slots[6], slots[3], -1, 49)
		if q.RunUntil != 0 {
			t.Fatal("no rest defence")
		}
	}
}

func TestBreakThird(t *testing.T) {
	for s := range 2 {
		m := counterLane(t, s)
		slots := m.Teams[s].Slots
		from, via, j := m.Ball.Owner, slots[3], slots[6]
		for _, i := range slots {
			m.Players[i].P = m.spot(s, 6, 6)
		}
		at := m.spot(s, 29, 12)
		m.Players[from].P = m.spot(s, 22, 12)
		m.Players[via].P = at
		q := &m.Players[j]
		q.P = m.spot(s, 34, 17)
		q.RunUntil = m.Tick + 5
		mark := &m.Players[m.Teams[1-s].Slots[2]]
		mark.P = m.spot(s, 33, 18)
		mark.V = Vec{-4 * m.SideSign(s), 2}
		m.Ball.V = Vec{13 * m.SideSign(s), 0}
		who, goal := m.slipMarker(from, via, at, .35)
		if who != j || goal.Sub(q.P).Len() < 1 || mark.arrivalAt(goal, .88, m.Tick) <= q.arrivalAt(goal, .72, m.Tick) {
			t.Fatal("no separation", who, goal)
		}
		q.Busy = m.Tick + 4
		if who, _ := m.slipMarker(from, via, at, .35); who >= 0 {
			t.Fatal("busy runner")
		}
	}
}

func TestBreakState(t *testing.T) {
	m, err := New(labSpec(94707, 0))
	if err != nil {
		t.Fatal(err)
	}
	for m.Tick < 30000 && (m.Ball.Break == nil || m.Ball.Break.Drive <= .4) {
		m.TickOnce()
	}
	if m.Ball.Break == nil || m.Ball.Break.Drive <= .4 {
		t.Fatal("missing active carry")
	}
	for _, obj := range []any{m.Frame(), m.Info()} {
		data, err := json.Marshal(obj)
		if err != nil || bytes.Contains(data, []byte("Drive")) {
			t.Fatal("leaked private decision", err)
		}
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	clone, err := Recover(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*Match){
		func(a *Match) { a.Version = "pitch/12" },
		func(a *Match) { a.Ball.Break.Started = a.Tick + 1 },
		func(a *Match) { a.Ball.Break.Started = a.Tick - 12*Hz },
		func(a *Match) { a.Ball.Break.Side ^= 1 },
		func(a *Match) { a.Ball.Break.Drive = 1.1 },
		func(a *Match) { a.Ball.Owner = len(a.Players) },
	} {
		a := *m
		r := *a.Ball.Break
		a.Ball.Break = &r
		bad(&a)
		data, err := a.Save()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Recover(data); err == nil {
			t.Fatal("accepted invalid counter state")
		}
	}
	m.Advance(m.Tick + 500)
	clone.Advance(clone.Tick + 500)
	a, err := m.Save()
	b, e := clone.Save()
	if err != nil || e != nil || !bytes.Equal(a, b) {
		t.Fatal("changed play on restore")
	}
	m = counterLane(t, 0)
	m.stop(0, "throw", Vec{26, 0}, 3*Hz)
	if m.Ball.Break != nil {
		t.Fatal("break survived dead ball")
	}
}

func TestBreakOutlet(t *testing.T) {
	for s := range 2 {
		m := counterLane(t, s)
		b := &m.Ball
		p := &m.Players[b.Owner]
		b.Launched = m.Tick - 6
		p.Decision = m.Tick + 50
		for k, i := range m.Teams[s].Slots {
			if k != 4 {
				m.Players[i].P = m.spot(s, 7, 33)
			}
		}
		marker := &m.Players[m.Teams[1-s].Slots[5]]
		marker.P = m.spot(s, 25, 12)
		marker.V = b.P.Sub(marker.P).Unit().Times(2)
		m.readOutlet(b.Owner)
		if p.Decision != m.Tick+50 {
			t.Fatal("no usable forward pass")
		}
		q := &m.Players[m.Teams[s].Slots[6]]
		q.P = m.spot(s, 36, 15)
		q.Target = q.P
		m.readOutlet(b.Owner)
		if p.Decision >= m.Tick+50 || p.Decision <= m.Tick || b.Plan != nil || b.Owner < 0 {
			t.Fatal("expected earlier reassessment, no forced kick", p.Decision, m.Tick)
		}
	}
}
