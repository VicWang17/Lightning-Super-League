package pitch

import (
	"bytes"
	"math"
	"testing"
)

func TestRelayPivot(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		b := &m.Ball
		i := b.Owner
		p := &m.Players[i]
		sign := m.SideSign(s)
		p.P = m.spot(s, 52, 20)
		p.Facing = Vec{sign, 0}
		p.V = Vec{}
		b.P = p.P.Add(p.Facing.Times(.4))
		m.replant(p)
		ready := b.PlantUntil - m.Tick
		p.V = Vec{-2 * sign, 2.5}
		m.replant(p)
		if ready < 1 || b.PlantUntil-m.Tick <= ready {
			t.Fatal("same reset for balanced and off-balance player")
		}
		slots := m.Teams[1-s].Slots
		for _, j := range slots {
			m.Players[j].P = m.spot(s, 60, 8)
		}
		j, k := slots[1], slots[2]
		m.Players[j].P = p.P.Add(Vec{-.28 * sign, 0})
		m.Players[k].P = b.P.Add(Vec{0, .78})
		if who, _ := m.freeFoot(i, j, .68); who != k {
			t.Fatal("screened marker chosen instead of exposed shoulder", who)
		}
		m.Players[k].Busy = m.Tick + 1
		if who, _ := m.freeFoot(i, j, .68); who != -1 {
			t.Fatal("poked through body or used busy leg", who)
		}
		m.Players[k].Busy = 0
		m.Players[k].P = b.P.Add(Vec{0, 1})
		if who, _ := m.freeFoot(i, j, .68); who != -1 {
			t.Fatal("extended challenge range", who)
		}
		p.Decision = m.Tick
		p.V = Vec{}
		m.carry(p.P)
		if b.Owner != i || b.Plan != nil || len(m.Events) > 0 && m.Events[len(m.Events)-1].Tick == m.Tick {
			t.Fatal("kicked during recovery")
		}
		m.trap(k)
		if b.PlantUntil != 0 {
			t.Fatal("new owner inherited reset")
		}
	}
}

func TestRelayChange(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		slots := m.Teams[s].Slots
		from, via, old, free := slots[2], slots[4], slots[3], slots[5]
		b := &m.Ball
		at := m.spot(s, 26, 21)
		for _, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 53, 8)
		}
		for _, j := range slots {
			m.Players[j].P = m.spot(s, 10, 36)
		}
		m.Players[via].P = at
		m.Players[old].P = m.spot(s, 29, 14)
		m.Players[free].P = m.spot(s, 29, 28)
		b.V = Vec{m.SideSign(s) * 10, 0}
		b.P = m.spot(s, 21, 21)
		c := &ShoulderCheck{From: from, Via: via, Third: old, Point: m.Players[old].P, Started: m.Tick - 7, Seen: m.Tick - 5}
		m.relayChange(c, at, .5)
		if c.Third != old || c.Seen == 0 {
			t.Fatal("discarded viable runner")
		}
		m.Players[m.Teams[1-s].Slots[2]].P = c.Point
		m.relayChange(c, at, .05)
		if c.Third != old {
			t.Fatal("replanned after ball already arrived")
		}
		m.Players[free].Busy = m.Tick + 15
		m.relayChange(c, at, .5)
		if c.Third != old {
			t.Fatal("busy player took over")
		}
		m.Players[free].Busy = 0
		m.relayChange(c, at, .5)
		if c.Third != free || c.Seen != 0 || c.Started != m.Tick {
			t.Fatalf("no fresh scan: %+v", c)
		}
		b.Check = c
		if m.quickRelay(via) {
			t.Fatal("new runner inherited sight of previous player")
		}
	}
}

func TestRelayGuard(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		slots := m.Teams[s].Slots
		far, near := &m.Players[slots[1]], &m.Players[slots[2]]
		m.Ball.P = m.spot(s, 23, 35)
		m.Players[m.Ball.Owner].P = m.Ball.P
		prev, a := far.Target, near.Target
		m.guardBuildUp(s)
		if math.Abs(far.Target.Y-Width/2) >= math.Abs(prev.Y-Width/2) || near.Target != a {
			t.Fatal("lost return angle", far.Target, near.Target)
		}
		far.Target = prev
		mid := &m.Players[slots[3]]
		mid.P = m.spot(s, 17, 25)
		mid.Target = mid.P
		m.guardBuildUp(s)
		if prev != far.Target {
			t.Fatal("duplicate cover")
		}
		m.Events = []Event{{Side: 1 - s, Tick: m.Tick, Kind: "tackle"}}
		if !m.justLost(s) || m.justLost(1-s) {
			t.Fatal("wrong team recovering")
		}
		m.Events = append(m.Events, Event{Side: 1 - s, Tick: m.Tick, Kind: "pass"})
		if !m.justLost(s) {
			t.Fatal("opponent passing cancelled recovery")
		}
		m.Tick += 3*Hz + 1
		if m.justLost(s) {
			t.Fatal("stale loss")
		}
		m.Events = append(m.Events, Event{Side: 1 - s, Tick: m.Tick, Kind: "intercept"}, Event{Tick: m.Tick, Kind: "offside"})
		if m.justLost(s) {
			t.Fatal("loss survived a whistle")
		}
	}
}

func TestRelayArchive(t *testing.T) {
	m, err := New(relaySpec(758501, 0, 4, 2))
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != Finished && m.Ball.PlantUntil == 0 {
		m.TickOnce()
	}
	if m.Ball.PlantUntil <= m.Tick {
		t.Fatal("no pivot")
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	replay, err := Recover(raw)
	if err != nil {
		t.Fatal(err)
	}
	for n := range 4 {
		broken := *m
		switch n {
		case 0:
			broken.Version = "pitch/14"
		case 1:
			broken.Ball.PlantUntil = m.Tick
		case 2:
			broken.Ball.PlantUntil = m.Tick + Hz + 1
		case 3:
			broken.Ball.Owner = -1
		}
		v, _ := broken.Save()
		if _, err := Recover(v); err == nil {
			t.Fatal("invalid pivot accepted", n)
		}
	}
	m.Advance(m.Tick + 200)
	replay.Advance(replay.Tick + 200)
	x, _ := m.Save()
	y, _ := replay.Save()
	if !bytes.Equal(x, y) {
		t.Fatal("divergence after pivot")
	}
}

func TestRelaySwitchConditions(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := &m.Players[m.Ball.Owner]
		team := m.Teams[s].Slots
		q := &m.Players[team[5]]
		q.P = m.spot(s, 24, 34)
		p.P = m.spot(s, 19, 9)
		m.Ball.P = p.P
		p.Facing = q.P.Sub(p.P).Unit()
		d := delivery{q.P, 18, 16}
		w := passWindow{.5, .7, 1.4}
		for _, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 55, 7)
		}
		for _, j := range team {
			if &m.Players[j] != p && &m.Players[j] != q {
				m.Players[j].P = m.spot(s, 30, 6)
			}
		}
		open := m.switchValue(p, q, d, w, false)
		m.Players[m.Teams[1-s].Slots[2]].P = m.spot(s, 27, 33)
		pinned := m.switchValue(p, q, d, w, false)
		m.Players[team[3]].P = m.spot(s, 21, 25)
		help := m.switchValue(p, q, d, w, false)
		m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 19, 9.6)
		p.Facing = p.Facing.Times(-1)
		rushed := m.switchValue(p, q, d, w, true)
		if open <= 0 || pinned >= open || help <= pinned || rushed >= help {
			t.Fatal("outlet, space and release time not distinguished", open, pinned, help, rushed)
		}
		m.Teams[s].Current[width] = 4
		if m.switchValue(p, q, d, w, true) != rushed {
			t.Fatal("width awarded a pass bonus")
		}
	}
}

func TestRelayRecoveryDuty(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		slots := m.Teams[s].Slots
		first, second := slots[1], slots[2]
		for _, i := range slots {
			m.Players[i].P = m.spot(s, 44, 3)
		}
		carrier := m.Teams[1-s].Slots[6]
		m.Players[carrier].P = m.spot(s, 15, 32)
		m.trap(carrier)
		m.Players[first].P = m.spot(s, 14, 31)
		q := &m.Players[second]
		q.P = m.spot(s, 13, 25)
		q.Target = q.P
		m.Events = []Event{{Side: 1 - s, Tick: m.Tick, Kind: "intercept"}}
		m.recoverCentre(s, first, second, 15)
		if q.Target != q.P {
			t.Fatal("overwrote assigned screen")
		}
		m.recoverCentre(s, first, -1, 15)
		if m.attacking(s, q.Target.X) >= 15 || math.Abs(q.Target.Y-Width/2) > 3.5 {
			t.Fatal("chased the winger")
		}
		q.Target = q.P
		q.Mark = m.Teams[1-s].Slots[7] + 1
		// A mark inside the path to the cutback can be covered by the
		// same run. Move him outside it, still in close marking range.
		m.Players[q.Mark-1].P = m.spot(s, 12, 26)
		m.recoverCentre(s, first, -1, 15)
		if q.Target == q.P {
			t.Fatal("ignored central gap when mark is also in the lane")
		}
		q.Target = q.P
		m.Players[q.Mark-1].P = m.spot(s, 12, 28)
		m.recoverCentre(s, first, -1, 15)
		if q.Target != q.P {
			t.Fatal("abandoned closer unprotected runner")
		}
	}
}

func TestRelayClosedTurn(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		b := &m.Ball
		i := b.Owner
		p := &m.Players[i]
		p.P = m.spot(s, 44, 21)
		p.Facing = Vec{m.SideSign(s), 0}
		m.trap(i)
		for k, j := range m.Teams[s].Slots {
			if j != i {
				q := &m.Players[j]
				q.P = m.spot(s, 30-float64(k), 21)
				q.Target = q.P
				q.Busy = m.Tick + Hz
			}
		}
		for _, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 61, 6)
		}
		if j, _, _ := m.choose(i, false); j >= 0 {
			t.Fatal("turned toward unavailable receiver", j)
		}
		p.Decision = m.Tick
		m.carry(p.P)
		if b.Owner != i || b.Plan != nil || m.Teams[s].Stats.Shots != 0 {
			t.Fatal("forced kick with no viable turn")
		}
		j := m.Teams[s].Slots[2]
		q := &m.Players[j]
		q.Busy = 0
		d := m.lead(p, q, b.P)
		for _, w := range []passWindow{{lane: -.161}, {receive: -.251}} {
			if !math.IsInf(m.pivotRisk(p, q, d, w), 1) {
				t.Fatal("started a turn on a closed window", w)
			}
		}
		if math.IsInf(m.pivotRisk(p, q, d, passWindow{lane: -.16, receive: -.25}), 1) {
			t.Fatal("discarded marginally playable pass")
		}
		if target, _, _ := m.choose(i, false); target != j {
			t.Fatal("ignored reopened route", target)
		}
	}
}
