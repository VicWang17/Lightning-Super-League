package pitch

import (
	"bytes"
	"math"
	"testing"
)

func TestSpinFlight(t *testing.T) {
	base := Ball{V: Vec{19, 0}, VZ: 5, Z: Radius, Spin: 62}
	l, r, straight := base, base, base
	r.Spin, straight.Spin = -62, 0
	for k := 0; k < 16; k++ {
		for _, b := range []*Ball{&l, &r, &straight} {
			a, dt, ground := b.arc(Step)
			if ground {
				t.Fatal("unexpected impact")
			}
			b.travel(a, 1, dt)
		}
		if l.P.Y <= 0 || math.Abs(l.P.Y+r.P.Y) > 1e-10 || l.P.X != r.P.X || math.Abs(l.V.Len()-straight.V.Len()) > 1e-10 {
			t.Fatal("asymmetric force or speed change", k, l, r)
		}
	}
	if l.P.Y < .65 || l.Spin >= base.Spin || straight.P.Y != 0 {
		t.Fatal("missing bend or decay", l)
	}
	spin := l.Spin
	l.bounce()
	if l.Spin >= spin || l.Spin <= 0 {
		t.Fatal("ground")
	}
	r.reflectFrame(impact{axis: Vec{-1, 0}})
	if r.Spin != 0 {
		t.Fatal("retained pre-impact spin")
	}
	for _, air := range []bool{false, true} {
		b := base
		if !air {
			b.VZ = 0
		}
		b.V = bendAim(Vec{1, 0}, 19, b.Z, b.VZ, b.Spin, .8).Times(19)
		for range 16 {
			a, dt, _ := b.arc(Step)
			b.travel(a, 1, dt)
		}
		if math.Abs(b.P.Y) > 1e-7 {
			t.Fatal("aim compensation", b)
		}
	}
}

func TestBentShotLedger(t *testing.T) {
	var curledIn, curledOut, wood, credited, rejected int
	for s := range 2 {
		source := shotFixture(t, s, 0)
		for range 1024 {
			m := *source
			m.Events = nil
			b := &m.Ball
			b.P = m.spot(s, Length-5-source.roll()*12, Width/2+source.spread(4))
			b.V = Vec{m.SideSign(s) * (13 + 10*source.roll()), source.spread(3)}
			b.VZ = source.spread(3) + 2
			b.Spin = source.spread(74)
			initial := *b
			on, post := goalPath(*b, Step, m.ownEnd(1-s))
			if initial != *b {
				t.Fatal("observer moved live ball")
			}
			flat := initial
			flat.Spin = 0
			old, _ := goalPath(flat, Step, m.ownEnd(1-s))
			if old && !on {
				curledOut++
			}
			if !old && on {
				curledIn++
			}
			for k := 0; k < 5*Hz && m.Restart == nil; k++ {
				m.Tick++
				m.advanceBall()
				if b.V.X*m.SideSign(s) < 0 && b.Spin == 0 {
					break
				}
			}
			frame := false
			for _, e := range m.Events {
				frame = frame || e.Kind == "post"
			}
			if on != (m.Score[s] > 0) || post != frame {
				t.Fatal("projected and live path differ", s, initial, on, post, frame, m.Score)
			}
			if frame {
				wood++
			}
			if old == on {
				continue
			}
			save := shotFixture(t, s, 0)
			save.Ball = initial
			keeper := save.Teams[1-s].Slots[0]
			save.Players[keeper].P = initial.P
			save.arrival(touch{player: keeper, kind: "keeper", height: Radius})
			if save.Teams[s].Stats.OnTarget != int(boolf(on)) || save.Teams[1-s].Stats.Saves != int(boolf(on)) || save.Ball.Spin != 0 {
				t.Fatal("keeper credit", on, save.Ball)
			}
			if on {
				credited++
			} else {
				rejected++
			}
		}
	}
	if min(curledIn, curledOut, wood, credited, rejected) == 0 {
		t.Fatal("degenerate sample")
	}
	t.Log("2048 shots, straight-to-on, on-to-off, wood, saves, uncredited", curledIn, curledOut, wood, credited, rejected)
}

func TestFinishOptions(t *testing.T) {
	for s := range 2 {
		m := shotFixture(t, s, 0)
		b := &m.Ball
		p := &m.Players[b.Last]
		p.Touch, p.Vision, p.Finish, p.Strike, p.Inclination = .91, .9, .86, .71, 0
		p.Facing = Vec{m.SideSign(s), 0}
		b.Owner = b.Last
		b.Flight = "controlled"
		b.V = Vec{}
		option := func(d float64) finishOption {
			p.P = m.spot(s, Length-d, Width/2)
			b.P = p.P
			return m.chooseFinish(p, p.Facing.Times(d), m.shotPlan(p, d, 1, false, false), 1)
		}
		place, drive := option(6), option(15)
		if place.kind != "place" || drive.kind != "drive" || place.height >= drive.height || place.plan.pace >= drive.plan.pace {
			t.Fatal(place, drive)
		}
		marker := &m.Players[m.Teams[1-s].Slots[2]]
		marker.P = m.spot(s, Length-5, Width/2+.52)
		curl := option(10)
		marker.P.Y -= 1.04
		other := option(10)
		if curl.kind != "curl" || other.spin*curl.spin >= 0 {
			t.Fatal("ignored shoulder", curl, other)
		}
		marker.P = Vec{32, 2}
		g := &m.Players[m.Teams[1-s].Slots[0]]
		g.P = m.spot(s, Length-6, Width/2)
		g.V = Vec{}
		if strike := option(12); strike.kind != "lob" || strike.flight <= 1 {
			t.Fatal("missed vertical opening", strike)
		}
		g.P = m.spot(s, Length-.8, Width/2)
		if option(12).kind == "lob" {
			t.Fatal("chipped a set goalkeeper")
		}
		g.P = m.spot(s, Length-6, Width/2)
		marker.P = m.spot(s, Length-.6, Width/2)
		if option(12).kind == "lob" {
			t.Fatal("ignored cover on line")
		}
	}
}

func TestPushRace(t *testing.T) {
	for s := range 2 {
		for _, winner := range []string{"runner", "defender", "mate"} {
			m := channel(t, s)
			i := m.Ball.Owner
			p := &m.Players[i]
			sign := m.SideSign(s)
			for k := range m.Players {
				m.Players[k].P = Vec{5, 2}
			}
			p.P = m.spot(s, 28, 20)
			p.Facing = Vec{sign, 0}
			p.Target = m.spot(s, 36, 20)
			p.Dribble, p.Pace, p.Accel = 1, 1, 1
			p.V = Vec{sign * 4, 0}
			m.trap(i)
			b := &m.Ball
			b.Launched = m.Tick - 10
			j := m.Teams[1-s].Slots[3]
			marker := &m.Players[j]
			marker.P = m.spot(s, 30.8, 20)
			marker.V = Vec{-sign, 3.5}
			if !m.tryPush(i) || b.Flight != "push" || b.Owner >= 0 || b.Last != i {
				t.Fatal("no contested touch", s, winner, *b)
			}
			if _, ok := m.encounter(i, path{b.P, b.V.Times(Step), Radius, 0, 0}, p.P, p.P, 1); ok {
				t.Fatal("immediate self control")
			}
			want := i
			if winner != "runner" {
				want = j
				if winner == "mate" {
					want = m.Teams[s].Slots[1]
				}
				m.Players[want].P = b.P.Add(b.V.Unit().Times(.35))
				m.advanceBall()
			} else {
				// Absent cover, a runner with a head start must close the
				// final metre instead of braking to a stop outside his reach.
				marker.P = Vec{5, 2}
				for k := 0; k < 2*Hz && b.Owner < 0; k++ {
					m.Tick++
					m.targets()
					m.move()
					m.advanceBall()
				}
			}
			if b.Owner != want || m.Teams[s].Stats.Completed != 0 || m.Teams[s].Stats.Passes != 0 {
				t.Fatal("wrong recovery", s, winner, *b)
			}
		}
	}
}

func TestSpaceRecovery(t *testing.T) {
	// A stretched intervention can now dislodge the push. Keep the
	// archived fixtures and verify all three states on a current
	// game which contains a controlled pull back.
	// On arm64 the race-instrumented build may take a different
	// branch before the pull-back. Keep the original seed and require
	// a real gather as well as spin and push for every version.
	for _, fixture := range []struct {
		version string
		seeds   []int
	}{{"pitch/18", []int{173303}}, {"pitch/19", []int{173711, 173439}}, {"pitch/20", []int{173340}}, {Version, []int{173340, 173860, 173460}}} {
		t.Run(fixture.version, func(t *testing.T) {
			seen := map[string]bool{}
			for _, seed := range fixture.seeds {
				checkSpaceRecovery(t, fixture.version, seed, seen)
			}
			if len(seen) != 3 {
				t.Fatal(seen)
			}
		})
	}
}
func checkSpaceRecovery(t *testing.T, version string, seed int, seen map[string]bool) {
	m, err := NewReplay(labSpec(seed, 0), version)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != Finished && len(seen) < 3 {
		m.TickOnce()
		b := &m.Ball
		key := ""
		switch {
		case b.Spin != 0:
			key = "spin"
		case b.Flight == "push":
			key = "push"
		case b.Gather != nil && b.Gather.Flight == "push":
			key = "gather"
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		clone, err := Recover(raw)
		if err != nil {
			t.Fatal(key, err)
		}
		invalid := *m
		if key == "spin" {
			invalid.Ball.Spin = 300
		} else if key == "push" {
			invalid.Ball.Intended = -1
		} else {
			invalid.Version = "pitch/15"
		}
		bad, err := invalid.Save()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Recover(bad); err == nil {
			t.Fatal("accepted broken", key)
		}
		// A re-gather can occur within the twelve steps following
		// the push. Keep sampling every tick in the original game.
		reference, err := NewReplay(labSpec(seed, 0), version)
		if err != nil {
			t.Fatal(err)
		}
		reference.Advance(m.Tick)
		for range 12 {
			reference.TickOnce()
			clone.TickOnce()
			a, e1 := reference.Save()
			c, e2 := clone.Save()
			if e1 != nil || e2 != nil || !bytes.Equal(a, c) {
				t.Fatal("replay diverged", key, reference.Tick)
			}
		}
	}
}

func TestSpaceSupport(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		b := &m.Ball
		i := b.Owner
		p := &m.Players[i]
		p.P = m.spot(s, 24, 20)
		p.Facing = Vec{m.SideSign(s), 0}
		p.Target = m.spot(s, 32, 20)
		p.V = p.Facing.Times(3)
		b.P = p.P.Add(p.Facing.Times(.35))
		q := &m.Players[m.Teams[s].Slots[6]]
		q.P = m.spot(s, 27, 20.5)
		q.V = p.V.Times(-.6)
		q.Target = m.spot(s, 22, 20.5)
		before := q.P
		m.giveRoom(s, Length)
		if q.P != before || math.Abs(q.Target.Y-20) < 2.25 {
			t.Fatal("incoming collision", s, q.Target)
		}
		q.P = m.spot(s, 26, 22.8)
		q.V = Vec{0, 3}
		q.Target = m.spot(s, 26, 29)
		target := q.Target
		m.giveRoom(s, Length)
		if q.Target != target {
			t.Fatal("diverging runner redirected", q.Target)
		}

		// Make just one visible diagonal, a late body turn and a
		// defender who can shut the same lane at the moment of release.
		j, from := m.Teams[s].Slots[6], m.Teams[s].Slots[3]
		for k, a := range m.Teams[s].Slots {
			if k != 0 && a != i && a != j && a != from {
				m.Players[a].Busy = m.Tick + 30
			}
		}
		for k, a := range m.Teams[1-s].Slots {
			m.Players[a].P = m.spot(s, 52, float64(k)*3+1)
		}
		marker := &m.Players[m.Teams[1-s].Slots[1]]
		marker.P = m.spot(s, 22, 20)
		m.Players[from].P = m.spot(s, 18, 14)
		q.P = m.spot(s, 32, 25)
		q.Target = q.P
		q.V = Vec{}
		b.Launched = m.Tick - 10
		m.Events = append(m.Events, Event{Kind: "receive", Side: s, Tick: b.Launched, Actor: i, Other: from, Flight: "pass"})
		p.V = Vec{}
		p.Facing = Vec{-m.SideSign(s), 0}
		if m.releaseAfterPress(i) {
			t.Fatal("blind pass")
		}
		p.Facing = p.Facing.Times(-1)
		marker.P = m.spot(s, 26, 21)
		if m.releaseAfterPress(i) {
			t.Fatal("screened pass")
		}
		marker.P = m.spot(s, 22, 20)
		if !m.releaseAfterPress(i) || b.Intended != j || b.Owner >= 0 {
			t.Fatal("open diagonal ignored", s, *b)
		}
	}
}

func TestGroundPassWeight(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j := m.Ball.Owner, m.Teams[s].Slots[6]
		p, q := &m.Players[i], &m.Players[j]
		p.Vision = .85
		q.Touch = .55
		q.Facing = Vec{-m.SideSign(s), 0}
		q.P = m.spot(s, 46, p.P.Y)
		d := delivery{q.P, 19, 19}
		q.V = q.Facing.Times(3.5)
		closing := m.weightPass(p, q, p.P, d)
		q.V = q.Facing.Times(-3.5)
		moving := m.weightPass(p, q, p.P, d)
		if closing.ground >= moving.ground || moving.ground > d.ground {
			t.Fatal("relative pace ignored", s, closing, moving)
		}
		launch := func(version string, offset float64) Ball {
			next := *m
			next.Players = append([]Player(nil), m.Players...)
			next.Events = nil
			next.Version = version
			next.Ball.Z = Radius + offset
			next.pass(i, j, false, false)
			return next.Ball
		}
		a, b := launch(Version, 0), launch(Version, .035)
		if b.Z != Radius || a.V != b.V || a.Spin != b.Spin || b.VZ != 0 {
			t.Fatal("toe height changed delivery", a, b)
		}
		old := launch("pitch/15", .035)
		for _, ball := range []*Ball{&a, &b, &old} {
			for range 4 {
				left := Step
				for left > 1e-10 {
					arc, dt, ground := ball.arc(left)
					ball.travel(arc, 1, dt)
					if ground {
						ball.bounce()
					}
					left -= dt
				}
			}
		}
		if a.P != b.P || a.Bounces != 0 || old.Bounces == 0 {
			t.Fatal("ground pass bounce", a, b, old)
		}
	}
}
