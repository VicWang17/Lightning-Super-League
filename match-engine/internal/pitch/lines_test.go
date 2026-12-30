package pitch

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

func TestLineEffort(t *testing.T) {
	p := Player{Pace: .6, Accel: .6, Staying: .5, Fitness: 92}
	fast := Vec{p.top(), 0}
	run := func(p Player, v Vec) Player {
		before := p.V
		p.V = v
		p.exert(before)
		return p
	}
	q := run(p, fast)
	braked := run(q, Vec{})
	turned := run(q, Vec{0, fast.X})
	steady := run(q, fast)
	jog := run(p, fast.Times(.35))
	if !(turned.Strain > steady.Strain && braked.Strain > q.Strain && steady.Strain > q.Strain && jog.Strain < q.Strain) {
		t.Fatal("impulse ordering")
	}
	repeated := p
	durable := p
	durable.Staying = .9
	for range 4 {
		for n := 1; n <= 2*Hz; n++ {
			v := fast.Times(min(1., float64(min(n, 2*Hz-n))/Hz))
			repeated = run(repeated, v)
			durable = run(durable, v)
		}
	}
	if repeated.Strain <= braked.Strain || repeated.Strain <= durable.Strain || repeated.Fitness != p.Fitness || repeated.Work != 0 {
		t.Fatal("load", repeated.Strain, durable.Strain)
	}
	tired := repeated
	for range 20 * Hz {
		repeated = run(repeated, Vec{})
	}
	point := Vec{10, 0}
	t.Logf("load %.4f, after rest %.4f, 10m from standing %.3fs tired %.3fs recovered %.3fs fresh", tired.Strain, repeated.Strain, tired.arrivalAt(point, 0, 0), repeated.arrivalAt(point, 0, 0), p.arrivalAt(point, 0, 0))
	if repeated.Strain >= tired.Strain || repeated.Strain <= 0 || tired.acceleration() >= repeated.acceleration() || tired.arrivalAt(point, 0, 0) <= repeated.arrivalAt(point, 0, 0) || repeated.top() >= p.top() {
		t.Fatal("recovery")
	}
	for range 100 * Hz {
		tired = run(tired, fast)
	}
	if tired.Strain > 1 || tired.top() <= 0 || tired.acceleration() <= 0 {
		t.Fatal("runaway fatigue")
	}
	m := channel(t, 0)
	m.Stage, m.PeriodTick = Interval, 0
	a := &m.Players[m.Teams[0].Slots[4]]
	a.Strain = .9
	m.Advance(m.Tick + Hz)
	if a.Strain >= .9 || a.Strain <= 0 {
		t.Fatal("break recovery")
	}
	m.Advance(m.Tick + Break - Hz)
	if m.Stage != Second || a.Strain > .00001 {
		t.Fatal("break", a.Strain)
	}
}

func TestLineThrow(t *testing.T) {
	for side := range 2 {
		for _, x := range []float64{.1, 18, 32, 47, 63.9} {
			for _, y := range []float64{0, Width} {
				m := channel(t, side)
				spot := m.spot(side, x, y)
				m.stop(side, "throw", spot, 3*Hz)
				seen := map[int]bool{}
				for k, i := range m.Teams[1-side].Slots {
					p := m.Players[i]
					if p.Mark == 0 {
						continue
					}
					if k == 0 || seen[p.Mark] || p.Mark-1 == m.Restart.Taker || m.Players[p.Mark-1].Side != side || p.Target.Sub(spot).Len() < 4.49999 {
						t.Fatalf("bad marker %d, %v, %v, %v", side, spot, p.Target, p.Mark)
					}
					seen[p.Mark] = true
				}
				if len(seen) > 5 || x == 32 && len(seen) == 0 {
					t.Fatal("cover", side, x, y, seen)
				}
				m.stop(side, "corner", spot, 3*Hz)
				for _, p := range m.Players {
					if p.Mark != 0 {
						t.Fatal("stale mark")
					}
				}
			}
		}
	}
}

func TestLineHandoff(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		slot := 4
		i := m.Teams[s].Slots[slot]
		j := m.Teams[1-s].Slots[4]
		q := &m.Players[j]
		q.P = m.spot(s, 30, 20)
		spot := m.spot(s, 29, 20)
		passer := m.spot(s, 35, 20)
		p := &m.Players[i]
		p.P, p.Target, p.Mark = spot, spot, j+1
		for k, o := range m.Teams[s].Slots {
			if k != slot {
				m.Players[o].P = m.spot(s, 17, 7)
			}
		}
		keep := func(used uint64) int { return m.handover(s, j, spot, passer, [8]float64{}, used, false) }
		if keep(0) != slot || keep(1<<i) >= 0 {
			t.Fatal("lost or duplicate assignment")
		}
		p.Busy = m.Tick + 1
		if keep(0) >= 0 {
			t.Fatal("busy player retained")
		}
		p.Busy = 0
		m.Players[m.Teams[s].Slots[3]].P = spot
		if keep(0) >= 0 {
			t.Fatal("replacement already available")
		}
		p.Mark = 0
		p.P = m.spot(s, 34, 18)
		p.Target = m.spot(s, 32, 18)
		m.recoverInside(s, i, q.P, 30)
		if m.attacking(s, p.Target.X) >= 30 || p.RunUntil <= m.Tick {
			t.Fatal("no recovery")
		}
		var weight [8]float64
		weight[slot] = 1
		p.RunUntil = 0
		p.P = m.spot(s, 25, 20)
		m.Players[m.Teams[s].Slots[3]].P = m.spot(s, 5, 20)
		m.pressRun(s, i, -1, q.P, 30, &weight)
		if weight[slot] >= 1 || p.RunUntil != 0 {
			t.Fatal("lone defender charges")
		}
		weight[slot] = 1
		m.Players[m.Teams[s].Slots[3]].P = m.spot(s, 26, 20)
		m.pressRun(s, i, -1, q.P, 30, &weight)
		if p.RunUntil <= m.Tick {
			t.Fatal("no supported press")
		}
	}
}
func TestLineChoice(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := &m.Players[m.Ball.Owner]
		q := &m.Players[m.Teams[s].Slots[3]]
		p.Target = m.spot(s, 40, 19)
		for _, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 57, 19)
		}
		d := delivery{point: m.spot(s, 29, 13)}
		w := passWindow{receive: .25, flight: .8}
		cost := m.keepMoving(p, q, d, w)
		if cost >= 0 {
			t.Fatal("ignoring open runway")
		}
		q.V = Vec{m.SideSign(s) * 5, 0}
		if m.keepMoving(p, q, d, w) <= cost {
			t.Fatal("ignoring running option")
		}
		q.V = Vec{}
		m.Players[m.Teams[1-s].Slots[4]].P = m.Ball.P
		if m.keepMoving(p, q, d, w) != 0 {
			t.Fatal("relief pass discouraged")
		}
		if math.Abs(m.keepMoving(p, q, delivery{point: m.spot(s, 42, 19)}, w)) > 0 {
			t.Fatal("through ball discouraged")
		}
	}
}
func TestLineSnapshot(t *testing.T) {
	m, err := New(labSpec(1124, 1))
	if err != nil {
		t.Fatal(err)
	}
	m.Advance(1500)
	i := m.Teams[0].Slots[4]
	p := &m.Players[i]
	if p.Strain <= 0 {
		t.Fatal("no live effort")
	}
	for _, value := range []any{m.Frame(), m.Info()} {
		raw, err := json.Marshal(value)
		if err != nil || bytes.Contains(raw, []byte("Strain")) {
			t.Fatal("private state in broadcast")
		}
	}
	data, err := m.Save()
	if err != nil || !bytes.Contains(data, []byte("Strain")) {
		t.Fatal("snapshot", err)
	}
	copyMatch, err := Recover(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []float64{-.1, 1.01, .3} {
		p.Strain = bad
		if bad == .3 {
			m.Version = "pitch/11"
		}
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Recover(raw); err == nil {
			t.Fatal("invalid load", bad)
		}
	}
	m.Version = Version
	p.Strain = copyMatch.Players[i].Strain
	for _, match := range []*Match{m, copyMatch} {
		match.Advance(39000)
	}
	a, err := m.Save()
	b, e := copyMatch.Save()
	if err != nil || e != nil || !bytes.Equal(a, b) {
		t.Fatal("diverged", err, e)
	}
}

func TestLineSupportAndRecovery(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		slots, opp := m.Teams[s].Slots, m.Teams[1-s].Slots
		i := slots[5]
		p := &m.Players[i]
		p.P = m.spot(s, 35, 26)
		p.Target = p.P
		for k, j := range opp {
			m.Players[j].P = m.spot(s, 57, float64(4+k*4))
		}
		m.secondWave(s, slots[6], slots[3], 51)
		if p.RunUntil > m.Tick {
			t.Fatal("no opponents stranded")
		}
		for _, j := range opp[6:] {
			m.Players[j].P = m.spot(s, 23, 19)
		}
		m.secondWave(s, slots[6], slots[3], 51)
		if p.RunUntil > m.Tick {
			t.Fatal("overlapping runner")
		}
		m.Players[slots[7]].P = m.spot(s, 47, 32)
		m.secondWave(s, slots[6], slots[3], 51)
		if p.RunUntil <= m.Tick || m.attacking(s, p.Target.X) < 38 || m.Players[slots[3]].RunUntil > m.Tick {
			t.Fatal("missing staggered run or lost anchor", p.Target)
		}
		m.Ball = Ball{Owner: -1, Last: opp[4], Intended: opp[6], Flight: "pass", P: m.spot(s, 32, 14), V: Vec{-17 * m.SideSign(s), 0}}
		p.P = m.spot(s, 37, 18)
		p.Target = m.spot(s, 28, 14)
		p.RunUntil = 0
		m.recoverFlight(s, i)
		if p.RunUntil <= m.Tick || p.Target.Y <= 14 || m.attacking(s, p.Target.X) >= 28 {
			t.Fatal("chased an unreachable pass", p.Target)
		}
		p.RunUntil = 0
		p.P = m.spot(s, 28, 14)
		p.Target = p.P
		m.recoverFlight(s, i)
		if p.Target != p.P || m.shiftSpeed(p, i, 4, p.top()) != p.top() {
			t.Fatal("abandoned interception")
		}
		p.P = m.spot(s, 32, 34)
		if m.shiftSpeed(p, i, 8, p.top()) >= p.top() {
			t.Fatal("sprinting off play")
		}
		p.Mark = opp[5] + 1
		m.Players[opp[5]].P = m.spot(s, 30, 34)
		m.Players[opp[5]].V = Vec{-4 * m.SideSign(s), 0}
		if m.shiftSpeed(p, i, 8, p.top()) != p.top() {
			t.Fatal("failed to track runner")
		}
	}
}

func TestLineAcceleration(t *testing.T) {
	for s := range 2 {
		// Same command and position, measured after three real 50 ms steps.
		var runs [2]float64
		for mode, load := range []float64{0, .6} {
			m := channel(t, s)
			p := &m.Players[m.Teams[s].Slots[5]]
			p.Strain = load
			origin := p.P
			p.Target = m.spot(s, 45, 36)
			p.RunUntil = m.Tick + 5
			for range 3 {
				m.Tick++
				m.stride()
			}
			runs[mode] = p.P.Sub(origin).Len()
			if p.Strain < 0 || p.Strain > 1 || m.Players[m.Teams[s].Slots[0]].Strain != 0 {
				t.Fatal("invalid load")
			}
		}
		if runs[0] <= runs[1] || runs[1] <= 0 {
			t.Fatal("restart speed", runs)
		}
	}
}
