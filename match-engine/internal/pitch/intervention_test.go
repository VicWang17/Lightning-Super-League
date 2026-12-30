package pitch

import (
	"bytes"
	"math"
	"testing"
)

func TestContestBalance(t *testing.T) {
	n := Vec{1, 0}
	a := Player{Strength: .95, Fitness: 100, V: Vec{-3, 2}}
	b := Player{Strength: .15, Fitness: 100, V: Vec{3, -1}}
	before := a.V.Size2() + b.V.Size2()
	share := shoulder(&a, &b, n)
	if share >= .5 || math.Abs(a.V.X-b.V.X) > 1e-9 || a.V.Y != 2 || b.V.Y != -1 || a.V.Size2()+b.V.Size2() >= before {
		t.Fatal("transfer or tangential momentum", a.V, b.V, share)
	}
	a.V.X = 2
	b.V.X = -1
	shoulder(&a, &b, n)
	if a.V.X != 2 || b.V.X != -1 {
		t.Fatal("dragged separating players")
	}
	if v := slideMotion(Vec{3, 4}); v.Len() >= 5 || math.Abs(v.X*4-v.Y*3) > 1e-9 {
		t.Fatal(v)
	}
	if !screened(Vec{}, Vec{1, 0}, Vec{.7, .05}) || screened(Vec{}, Vec{1, 0}, Vec{.8, .48}) {
		t.Fatal("hip screen")
	}
}

func TestContestDispute(t *testing.T) {
	for s := range 2 {
		for _, result := range []string{"own", "partner", "rival", "out", "half"} {
			m := channel(t, s)
			i := m.Ball.Owner
			j := m.Teams[1-s].Slots[2]
			p := &m.Players[j]
			p.Challenges++
			m.Ball.Plan = &Release{Receiver: i}
			m.dislodge(j, i, Vec{0, 1}, .75, .2, true)
			if m.Ball.Owner >= 0 || m.Ball.Scramble == nil || m.Ball.Plan != nil || m.Ball.Last != j || m.Teams[1-s].Stats.Tackles != 0 || m.Ball.V.Len() == 0 {
				t.Fatal("instant credit")
			}
			switch result {
			case "out":
				m.Ball.P = Vec{24, Width - .02}
				m.Ball.V = Vec{0, 11}
				m.advanceBall()
				if m.Restart == nil || m.Restart.Side != s || m.Restart.Why != "throw" {
					t.Fatal(m.Restart)
				}
			case "half":
				m.endPeriod()
			default:
				winner := j
				if result == "partner" {
					winner = m.Teams[1-s].Slots[3]
				}
				if result == "rival" {
					winner = i
				}
				m.Tick += 20
				m.Players[winner].P = m.Ball.P
				m.secureBall(touch{player: winner, kind: "control"})
				if m.Ball.Owner != winner || m.Ball.Last != winner {
					t.Fatal("wrong owner")
				}
			}
			want := 0
			if result == "own" || result == "partner" {
				want = 1
			}
			if m.Ball.Scramble != nil || m.Teams[1-s].Stats.Tackles != want || m.Teams[s].Stats.Interceptions != 0 {
				t.Fatal(result, m.Ball)
			}
		}
	}
}

func TestContestBoot(t *testing.T) {
	m := channel(t, 0)
	i := m.Ball.Owner
	p := &m.Players[i]
	p.P, p.Facing, p.V = Vec{20, 20}, Vec{1, 0}, Vec{}
	j := m.Teams[1].Slots[2]
	b := &m.Ball
	*b = Ball{Owner: -1, Intended: -1, Last: j, Launched: m.Tick, Flight: "loose", Z: Radius, Scramble: &Dispute{j, i}}
	// The back of the player's hip is not the presented foot.
	if _, ok := m.encounter(i, path{p.P.Sub(Vec{.25, 0}), Vec{-.15, 0}, Radius, 0, 0}, p.P, p.P, 1); ok {
		t.Fatal("blind trap")
	}
	b.P, b.V = p.P.Add(Vec{.42, 0}), Vec{-6, 0}
	hit, ok := m.encounter(i, path{b.P, b.V.Times(Step), Radius, 0, 0}, p.P, p.P, 1)
	if !ok || hit.kind != "boot" || !m.resolveTouch(hit, false) || b.Owner != -1 || b.V.X <= 0 || b.Scramble == nil {
		t.Fatal("missed deflection", hit, *b)
	}
	b.Last, b.V = j, Vec{-.25, 0}
	p.Busy = m.Tick
	if !m.resolveTouch(hit, false) || b.Owner != i || b.Scramble != nil || m.Teams[1].Stats.Tackles != 0 {
		t.Fatal("lost gentle touch")
	}
}

func TestContestDelay(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		p := &m.Players[i]
		dir := Vec{m.SideSign(s), 0}
		p.P = m.spot(s, 45, Width/2)
		p.V = dir.Times(2)
		m.Ball.P = p.P.Add(dir.Times(.34))
		j := m.Teams[1-s].Slots[1]
		for k, x := range m.Teams[1-s].Slots {
			if k > 0 {
				m.Players[x].P = m.spot(s, 21, float64(k)*4)
			}
		}
		q := &m.Players[j]
		q.P = m.spot(s, 49, Width/2)
		q.Facing = dir.Times(-1)
		for k, x := range m.Teams[s].Slots {
			if k > 0 && x != i {
				m.Players[x].P = m.spot(s, 25, 4)
			}
		}
		support := &m.Players[m.Teams[s].Slots[7]]
		support.P = m.spot(s, 47, Width/2+6)
		m.coverRun()
		if q.Target.Y <= Width/2 || q.Target.Sub(m.Ball.P).Dot(dir) <= .5 {
			t.Fatal("abandoned passing lane", q.Target)
		}
		// Close support is arriving. Now the first player can step out.
		backup := &m.Players[m.Teams[1-s].Slots[2]]
		backup.P = m.Ball.P.Add(Vec{0, 1})
		if m.holdTwo(1-s, m.chaseBall(1-s, m.Ball.P), m.Ball.P) {
			t.Fatal("ignored cover")
		}
		q.P = m.Ball.P.Add(dir.Times(.53))
		m.intervene(i)
		if a := m.Ball.Attempt; a == nil || a.Defender != j || a.Slide || q.Challenges != 1 {
			t.Fatal("missed reachable touch", a)
		}
		m.pass(i, m.Teams[s].Slots[7], false, false)
		if m.Ball.Attempt != nil || q.Busy <= m.Tick || m.Teams[1-s].Stats.Tackles != 0 {
			t.Fatal("phantom tackle after release")
		}
	}
}

func TestContestSnapshot(t *testing.T) {
	m := match(t, 17311)
	seen := map[string]bool{}
	for m.Stage != Finished && len(seen) < 5 {
		m.TickOnce()
		b := m.Ball
		key := ""
		switch {
		case b.Attempt != nil:
			key = "stand"
			if b.Attempt.Slide {
				key = "slide"
			}
		case b.Scramble != nil:
			key = "poke"
			if b.Gather != nil {
				key = "gather"
			}
		case b.Flight == "clearance":
			key = "clear"
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		left, err := Recover(raw)
		if err != nil {
			t.Fatal(key, err)
		}
		if key != "clear" {
			left.Version = "pitch/18"
			bad, _ := left.Save()
			if _, err = Recover(bad); err == nil {
				t.Fatal("new action in archived state", key)
			}
			left.Version = Version
			if a := left.Ball.Attempt; a != nil {
				a.At = left.Tick
			} else {
				left.Ball.Scramble.Victim = left.Ball.Scramble.Defender
			}
			bad, _ = left.Save()
			if _, err = Recover(bad); err == nil {
				t.Fatal("malformed state", key)
			}
		}
		right, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		// Compare against a continuous continuation, including the RNG.
		m.Advance(24)
		right.Advance(24)
		x, _ := m.Save()
		y, _ := right.Save()
		if !bytes.Equal(x, y) {
			t.Fatal("diverged after recovery", key)
		}
	}
	if len(seen) != 5 {
		t.Fatal("missing replay states", seen)
	}
}
