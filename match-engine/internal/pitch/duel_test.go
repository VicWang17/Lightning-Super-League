package pitch

import (
	"bytes"
	"math"
	"testing"
)

func TestDuelRelay(t *testing.T) {
	for s := range 2 {
		m := shotFixture(t, s, 0)
		at := func(x, y float64) Vec { return m.spot(s, x, Width/2+y) }
		a, b, c := m.Teams[s].Slots[1], m.Teams[s].Slots[2], m.Teams[s].Slots[3]
		p, q, r := &m.Players[a], &m.Players[b], &m.Players[c]
		for _, i := range m.Teams[s].Slots {
			m.Players[i].P = at(10, 10)
		}
		for _, i := range m.Teams[1-s].Slots {
			m.Players[i].P = at(56, 16)
		}
		p.P, q.P, r.P = at(23, 9), at(22, 0), at(29, -10)
		m.Ball.P, m.Ball.Owner = p.P, a
		j := m.Teams[1-s].Slots[2]
		m.Players[j].P = at(25, 9)
		w := passWindow{.45, .72, .38}
		if m.relayRoom(p, q, q.P, w) <= 0 {
			t.Fatal("missed the far exit")
		}
		if m.relayRoom(p, q, q.P, passWindow{-.1, .72, .38}) != 0 || m.relayRoom(p, q, q.P, passWindow{.4, -.1, .38}) != 0 {
			t.Fatal("forced blocked first leg")
		}
		m.Players[j].P = at(25.5, -5)
		m.Players[m.Teams[1-s].Slots[1]].P = at(25, 9)
		if m.relayRoom(p, q, q.P, w) != 0 {
			t.Fatal("imaginary continuation")
		}
	}
}
func TestDuelBody(t *testing.T) {
	for s := range 2 {
		m := shotFixture(t, s, 0)
		j := m.Teams[1-s].Slots[2]
		p := &m.Players[j]
		p.Facing = Vec{-m.SideSign(s), 0}
		p.P = m.spot(s, Length-2.35, Width/2)
		p.Busy = m.Tick + 10
		for _, c := range []struct {
			name        string
			y, z, until float64
			hit         bool
		}{
			{"between planted feet", 0, Radius, 1, false},
			{"shin before recovery", .2, .42, 1, true},
			{"other shin", -.2, .42, 1, true},
			{"outside", .4, .42, 1, false},
			{"torso", 0, 1.01, 1, true},
			{"after boundary", 0, 1.01, .2, false},
			{"above head", 0, 2.8, 1, false},
		} {
			a := path{m.Ball.P.Add(Vec{0, c.y}), Vec{m.SideSign(s), 0}, c.z, 0, 0}
			h, ok := m.encounter(j, a, p.P, p.P, c.until)
			if ok != c.hit || ok && (h.kind != "deflection" || h.at <= 0 || h.at > c.until || h.normal.Dot(a.delta) >= 0) {
				t.Fatalf("side %d %s %+v", s, c.name, h)
			}
		}
		m.Ball.Z = 1
		n := len(m.Events)
		m.advanceBall()
		if len(m.Events) != n+1 || m.Events[n].Kind != "deflection" || m.Ball.Last != j || m.Ball.Owner != -1 || m.Ball.V.X*m.SideSign(s) >= 0 || m.Teams[s].Stats.OnTarget != 0 || m.Teams[1-s].Stats.Interceptions != 0 {
			t.Fatal("body was ignored or counted as control", m.Events[n:], m.Ball)
		}
	}
}

func TestDuelBlock(t *testing.T) {
	for s := range 2 {
		m := shotFixture(t, s, 0)
		i := m.Teams[1-s].Slots[1]
		p := &m.Players[i]
		p.Facing = Vec{-m.SideSign(s), 0}
		h := touch{kind: "stretch", player: i, normal: p.Facing, rangeTo: .2}
		m.Ball.V = Vec{5 * m.SideSign(s), 0}
		m.Ball.Launched = m.Tick - Hz
		if m.repel(h) {
			t.Fatal("should have time to cushion")
		}
		m.Ball.V = Vec{21 * m.SideSign(s), 3}
		m.Ball.Launched = m.Tick - 2
		h.rangeTo = .84
		if !m.repel(h) || m.Teams[1-s].Stats.Interceptions != 1 || m.Ball.Owner != -1 || m.Ball.V.X*m.SideSign(s) >= 0 || m.Ball.V.Y < 2.9 || m.Ball.V.Len() > 21 || p.Busy <= m.Tick || m.Events[len(m.Events)-1].Kind != "block" {
			t.Fatal("hard stretch retained or killed the tangent", m.Ball)
		}
	}
}

func TestDuelCover(t *testing.T) {
	for s := range 2 {
		m := shotFixture(t, 1-s, 0)
		goal := m.spot(s, 0, Width/2)
		at := func(x, y float64) Vec { return m.spot(s, x, Width/2+y) }
		b := at(8, 0)
		m.Ball.Owner, m.Ball.P = m.Ball.Last, b
		m.Players[m.Ball.Owner].P = b
		m.Players[m.Ball.Owner].Facing = Vec{m.SideSign(s), 0}
		lead, cover := m.Teams[s].Slots[1], m.Teams[s].Slots[2]
		m.Players[lead].P, m.Players[cover].P = at(9.1, 0), at(5.8, 1.5)
		out := m.guardGoal(s, b)
		press, shield, who := m.protectShot(s, lead, b, 8)
		if who != cover || shield.Sub(goal).Len() >= press.Sub(goal).Len() || press.Sub(goal).Len() >= 8 {
			t.Fatal("wrong side of ball", who, press, shield)
		}
		m.Players[lead].P = at(6.8, 0)
		if _, _, who = m.protectShot(s, lead, b, 8); who >= 0 || m.guardGoal(s, b).Sub(goal).Len() >= out.Sub(goal).Len() {
			t.Fatal("unnecessary double or keeper charge")
		}
		m.Players[lead].P = at(9.1, 0)
		runner := m.Teams[1-s].Slots[6]
		m.Players[runner].P = at(5, 4)
		m.Players[cover].Mark = runner + 1
		if _, _, who = m.protectShot(s, lead, b, 8); who >= 0 {
			t.Fatal("abandoned the unmarked far runner")
		}
		g := &m.Players[m.Teams[s].Slots[0]]
		g.P, g.V = at(.5, 0), Vec{m.SideSign(s) * 3, 0}
		if m.setForFinish(g, b).Sub(goal).Len() >= out.Sub(goal).Len() {
			t.Fatal("no braking room")
		}
		m.Players[lead].P = at(8.75, 0)
		m.Players[m.Ball.Owner].P = at(8.4, 0)
		if !m.jockey(lead, m.Ball.Owner, .75) || m.jockey(lead, m.Ball.Owner, .45) {
			t.Fatal("foot exposure")
		}
	}
}

func TestDuelMouth(t *testing.T) {
	for s := range 2 {
		m := shotFixture(t, s, 0)
		at := func(x, y float64) Vec { return m.spot(s, Length-x, Width/2+y) }
		from := at(9, 0)
		empty, _ := m.readMouth(s, from, 0, 20)
		g := &m.Players[m.Teams[1-s].Slots[0]]
		g.P = at(.8, 0)
		set, _ := m.readMouth(s, from, 0, 20)
		if empty.clear != 1 || set.clear <= 0 || set.clear >= 1 || math.Abs(set.edge) > 1e-10 {
			t.Fatal("no distinct edges", empty, set)
		}
		q := &m.Players[m.Teams[1-s].Slots[1]]
		q.P = at(4, 1.02)
		covered, _ := m.readMouth(s, from, 0, 20)
		q.Busy = m.Tick + 10
		spent, _ := m.readMouth(s, from, 0, 20)
		if covered.edge >= 0 || covered.clear >= set.clear || spent.clear < covered.clear {
			t.Fatal("failed to read screen", covered, spent)
		}
		q.P = at(11, 0)
		rear, _ := m.readMouth(s, from, 0, 20)
		if rear != set {
			t.Fatal("chaser blocks the goal", rear, set)
		}
	}
}

func TestDuelPenalty(t *testing.T) {
	for side := range 2 {
		var both [3]int
		for seed := 1; seed <= 100; seed++ {
			m := shotFixture(t, side, 0)
			m.Random = uint64(seed) * 0x9e3779b97f4a7c15
			m.Ball.P = m.spot(side, Length-9, Width/2)
			j := m.Teams[1-side].Slots[0]
			g := &m.Players[j]
			g.P = m.spot(side, Length-.14, Width/2)
			g.Reaction = .55
			m.Ball.V.Y = -12
			saved := m.Random
			m.preparePenalty(1 - side)
			first := g.V
			g.V, g.Busy, g.Started, g.Duration, g.Activity = Vec{}, 0, 0, 0, ""
			m.Random = saved
			m.Ball.V.Y = 12
			m.preparePenalty(1 - side)
			if g.V != first || g.V.X != 0 {
				t.Fatal("read the kick or left line")
			}
			if g.V.Y == 0 {
				both[1]++
				continue
			}
			if g.V.Y < 0 {
				both[0]++
			} else {
				both[2]++
			}
			if both[0]+both[2] != 1 {
				continue
			}
			m.Ball.Launched = m.Tick
			raw, err := m.Save()
			if err != nil {
				t.Fatal(err)
			}
			copy, err := Recover(raw)
			if err != nil {
				t.Fatal(err)
			}
			for range 40 {
				m.TickOnce()
				copy.TickOnce()
			}
			a, err := m.Save()
			if err != nil {
				t.Fatal(err)
			}
			b, err := copy.Save()
			if err != nil || !bytes.Equal(a, b) {
				t.Fatal("dive diverged", err)
			}
		}
		if min(both[0], both[1], both[2]) == 0 {
			t.Fatal("no choice", both)
		}
	}
}
