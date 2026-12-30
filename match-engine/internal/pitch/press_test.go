package pitch

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

func TestPressTiming(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		p := &m.Players[i]
		sign := m.SideSign(s)
		p.P = m.spot(s, 18, 20)
		p.Target = m.spot(s, 22, 20)
		m.Ball.P = p.P
		q := &m.Players[m.Teams[s].Slots[3]]
		q.P = m.spot(s, 25, 13)
		q.Target = q.P
		j := m.Teams[1-s].Slots[5]
		r := &m.Players[j]
		r.P = m.spot(s, 22, 20)
		start := p.Target
		m.invitePress(i)
		if p.Target != start {
			t.Fatal("held up against a stationary screen")
		}
		r.V = Vec{-sign * 2, 0}
		m.invitePress(i)
		if advance := (p.Target.X - p.P.X) * sign; advance <= 0 || advance >= 2 {
			t.Fatal("failed to shorten touch", p.Target, p.P)
		}
		p.Target = start
		second := &m.Players[m.Teams[1-s].Slots[4]]
		second.P = m.spot(s, 20, 20)
		m.invitePress(i)
		if p.Target != start {
			t.Fatal("invited the second man")
		}
		second.P = m.spot(s, 41, 33)
		r.V = Vec{-3 * sign, 0}
		before := p.Decision
		c := m.chaseBall(1-s, p.P)
		m.drawPress(i, p.P, c)
		if p.Decision >= before || p.Decision <= m.Tick {
			t.Fatal("no preparation", c, p.Decision, before)
		}
		p.Decision = before
		r.V = Vec{3 * sign, 0}
		m.drawPress(i, p.P, c)
		if p.Decision != before {
			t.Fatal("pressed by a retreating defender")
		}
	}
}

func TestPressLateralCover(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := &m.Players[m.Ball.Owner]
		q := &m.Players[m.Teams[s].Slots[5]]
		from := m.spot(s, 15, 17)
		q.P = m.spot(s, 23, 28)
		r := &m.Players[m.Teams[1-s].Slots[5]]
		r.P = m.spot(s, 26, 23)
		d := delivery{q.P, 18, 16}
		w := passWindow{.52, .83, .72}
		r.V = Vec{0, 4}
		closing := m.beyondPress(p, q, from, d, w)
		r.V.Y = -4
		stranded := m.beyondPress(p, q, from, d, w)
		if stranded <= closing {
			t.Fatal("ignored momentum of recovery", closing, stranded)
		}
		r.Target = m.spot(s, 32, 22)
		if stranded != m.beyondPress(p, q, from, d, w) {
			t.Fatal("read private defensive order")
		}
		screen := &m.Players[m.Teams[s].Slots[2]]
		screen.P = from.Add(q.P.Sub(from).Times(.36))
		if m.sameShirt(p, q, from, d) < .5 {
			t.Fatal("passed straight through supporting player")
		}
		screen.V = Vec{0, 6}
		if m.sameShirt(p, q, from, d) > .1 {
			t.Fatal("did not let runner vacate lane")
		}
	}
}

func TestPressRead(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		sign := m.SideSign(s)
		a, b, c := m.Teams[s].Slots[1], m.Ball.Owner, m.Teams[s].Slots[5]
		p, q := &m.Players[b], &m.Players[c]
		p.P = m.spot(s, 16, 20)
		p.Target = p.P
		p.Facing = Vec{-sign, 0}
		q.P = m.spot(s, 23, 25)
		q.Target = q.P
		m.Ball = Ball{P: m.spot(s, 12, 20), V: Vec{12 * sign, 0}, Flight: "pass", Owner: -1, Intended: b, Last: a, Launched: m.Tick - 4}
		m.Ball.Check = &ShoulderCheck{From: a, Via: b, Third: c, Point: q.P, Started: m.Tick}
		rng := m.Random
		m.checkShoulder(s, a, b)
		if m.Ball.Check.Seen != 0 || m.readTurn(b) {
			t.Fatal("saw through back")
		}
		p.Facing = Vec{0, 1}
		m.checkShoulder(s, a, b)
		if m.Ball.Check.Seen != m.Tick || m.readTurn(b) {
			t.Fatal("scan must take time")
		}
		m.Tick += 6
		before := p.Facing
		if !m.readTurn(b) || before.Dot(p.Facing) < math.Cos(.21+.12*p.Vision)-1e-9 || m.Random != rng {
			t.Fatal("instant turn or random scan")
		}
		m.trap(b)
		p.Facing = q.P.Sub(p.P).Unit()
		if m.quickRelay(b) {
			t.Fatal("bypassed plant")
		}
		m.Tick += 10
		block := &m.Players[m.Teams[1-s].Slots[5]]
		block.P = m.Ball.P.Add(q.P.Sub(m.Ball.P).Times(.5))
		if m.quickRelay(b) || m.Ball.Owner != b || m.Ball.Check != nil {
			t.Fatal("played into a closed lane")
		}
	}
}

func TestPressRecovery(t *testing.T) {
	m, err := New(labSpec(236100, 0))
	if err != nil {
		t.Fatal(err)
	}
	for m.Tick < 20000 {
		m.TickOnce()
		c := m.Ball.Check
		if c == nil || c.Seen == 0 || m.Ball.Owner < 0 {
			continue
		}
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		r, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(raw, []byte("\"Check\"")) {
			t.Fatal("omitted private state")
		}
		for _, state := range []any{m.Frame(), m.Info()} {
			if raw, err := json.Marshal(state); err != nil || bytes.Contains(raw, []byte("\"Check\"")) {
				t.Fatal("broadcast private state", err)
			}
		}
		invalid := *m
		corrupt := *c
		invalid.Ball.Check = &corrupt
		for _, mutate := range []func(){
			func() { corrupt.Via = -1 },
			func() { corrupt.Third = c.Via },
			func() { corrupt.Seen = m.Tick + 1 },
			func() { corrupt.Point.X = -1 },
			func() { corrupt.Third = m.Teams[m.Players[c.Via].Side].Slots[0] },
			func() { invalid.Ball.Launched = m.Tick + 1 },
			func() { invalid.Version = "pitch/10" },
		} {
			invalid.Ball.Launched = m.Ball.Launched
			corrupt = *c
			mutate()
			bad, err := invalid.Save()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Recover(bad); err == nil {
				t.Fatal("accepted stale or malformed check")
			}
		}
		r.endPeriod()
		if r.Ball.Check != nil {
			t.Fatal("retained observation after half")
		}
		r, err = Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		for range 100 {
			r.TickOnce()
			m.TickOnce()
			x, _ := r.Save()
			y, _ := m.Save()
			if !bytes.Equal(x, y) {
				t.Fatal("changed continuation", m.Tick)
			}
		}
		return
	}
	t.Fatal("no prepared receiver observed")
}

// Sample every prepared step, including the gathering stroke. Limit the
// saved history here to speed up the structural check. The broadcast tests
// exercise recovery with complete event history.
func TestPressSnapshots(t *testing.T) {
	seen := map[string]int{}
	for s := range 2 {
		spec := labSpec(643001, s)
		_, set := studyPresets()
		teamAt(&spec, 1-s).Tactics = setupLab(set[1])
		m, err := New(spec)
		if err != nil {
			t.Fatal(err)
		}
		for m.Stage != Finished && m.Tick < 100000 {
			m.TickOnce()
			if m.Ball.Check == nil {
				continue
			}
			sample := *m
			sample.Events = m.Events[:1]
			data, err := sample.Save()
			if err != nil {
				t.Fatal(err)
			}
			r, err := Recover(data)
			if err != nil || r.Ball.Check == nil || *r.Ball.Check != *m.Ball.Check {
				t.Fatal(s, m.Tick, m.Ball, err)
			}
			seen[m.Ball.Flight]++
		}
		if m.Stage != Finished {
			t.Fatal("stalled")
		}
	}
	for _, k := range []string{"pass", "gather", "controlled"} {
		if seen[k] == 0 {
			t.Fatal("missing", k)
		}
	}
	t.Log(seen)
}
