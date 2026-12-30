package pitch

import (
	"math"
	"testing"
)

func TestCarryPlant(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := &m.Players[m.Ball.Owner]
		dir := Vec{m.SideSign(s), 0}
		p.V = dir.Times(.9 * p.top())
		budget := p.acceleration() * Step
		across := Vec{0, dir.X * p.top()}
		p.FootPhase = 0
		wrong := p.cutStep(across, budget)
		p.FootPhase = 1
		right := p.cutStep(across, budget)
		if wrong.Len() > budget+1e-10 || right.Len() > budget+1e-10 || wrong.Dot(across) >= right.Dot(across) || right.Dot(dir) >= 0 || p.V.Add(wrong).Dot(dir) <= 0 {
			t.Fatalf("unloaded %v loaded %v budget %v", wrong, right, budget)
		}
		fast := p.trackStep(across)
		if fast.Dot(dir) < .92 {
			t.Fatal("turned through a running stride")
		}
		p.V = Vec{}
		if p.trackStep(across).Dot(across) <= fast.Dot(across) || p.cutStep(across, budget).Dot(across.Unit()) < budget-1e-8 {
			t.Fatal("could not pivot when set")
		}
		if m.pokingDistance(p, dir, .05) >= m.pokingDistance(p, dir, .35) || m.pokingDistance(p, dir.Times(-1), .35) >= m.pokingDistance(p, dir, .35) {
			t.Fatal("instant or blind stretch")
		}
	}
}

func TestCarryScreen(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j, k := m.Ball.Owner, m.Teams[1-s].Slots[1], m.Teams[1-s].Slots[2]
		p, q, r := &m.Players[i], &m.Players[j], &m.Players[k]
		dir := p.Facing
		q.P = p.P.Sub(dir.Times(.6))
		q.Facing = dir
		m.Ball.P = p.P.Add(dir.Times(.25))
		if who, _ := m.openTackle(i); who >= 0 {
			t.Fatal("reached through carrier")
		}
		r.P = m.Ball.P.Add(Vec{0, .65})
		r.Facing = Vec{0, -1}
		if who, _ := m.openTackle(i); who != k {
			t.Fatal("missed second challenger", who)
		}
		r.Busy = m.Tick + 1
		if who, _ := m.openTackle(i); who != -1 {
			t.Fatal("busy foot")
		}
		q.P = p.P.Add(Vec{0, -.77})
		r.P = m.spot(s, 10, 30)
		for range 3 {
			prev := m.Ball.P
			m.Ball.P, m.Ball.V = m.carryTouch(i, dir, p.P)
			if m.Ball.P.Sub(prev).Len() > (2.5+2*p.Touch)*Step+1e-8 || m.Ball.P.Sub(p.P).Len() > .446001 {
				t.Fatal("foot jumped")
			}
		}
		if m.Ball.P.Y <= p.P.Y {
			t.Fatal("wrong hip")
		}
		// Remove the shoulder challenge before testing a free roll.
		q.P = m.spot(s, 10, 12)
		p.V = dir.Times(3)
		p.FootPhase = .8
		m.Ball.P = p.P.Add(dir.Times(.32))
		m.Ball.V = p.V
		prev := p.P
		p.P = p.P.Add(p.V.Times(Step))
		point, v := m.carryTouch(i, dir, prev)
		if point != m.Ball.P.Add(p.V.Times(Step)) || v.Len() >= p.V.Len() || v.Len() == 0 {
			t.Fatal("ball stopped rolling between contacts", point, v)
		}
	}
}

func TestCarryKnock(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p, q := &m.Players[m.Ball.Owner], &m.Players[m.Teams[1-s].Slots[1]]
		dir := p.Facing
		q.P = m.Ball.P.Add(dir.Times(2.5))
		if _, n, _ := m.knockLine(p, q, 1, .7); n != 0 {
			t.Fatal("standing knock-on")
		}
		p.V = dir.Times(2)
		_, short, _ := m.knockLine(p, q, 1, .7)
		p.V = dir.Times(.9 * p.top())
		_, long, arrival := m.knockLine(p, q, 1, .7)
		t.Logf("side %d two approaches %.3fm %.3fm", s, short, long)
		if short < 1.25 || long <= short || arrival <= 0 || arrival > 1 {
			t.Fatal(short, long, arrival)
		}
		p.P.Y, m.Ball.P.Y, q.P.Y = Width-1, Width-1, Width-1
		if _, n, _ := m.knockLine(p, q, 1, .7); n != 0 {
			t.Fatal("aimed outside touchline")
		}
	}
}

func TestCarryReturn(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		p, q := &m.Players[i], &m.Players[m.Teams[1-s].Slots[1]]
		dir := p.Facing
		p.V = dir.Times(.72 * p.top())
		q.P = p.P.Sub(dir)
		m.Ball.Launched = m.Tick
		base := m.carryingSpeed(p)
		if m.controlPace(p, dir, base) != base {
			t.Fatal("ordinary trap")
		}
		m.Events = append(m.Events, Event{Kind: "receive", Tick: m.Tick, Actor: i, Other: i, Flight: "push"})
		burst := m.controlPace(p, dir, base)
		if burst <= base || burst > p.top() || m.controlPace(p, dir.Times(-1), base) != base {
			t.Fatal(base, burst)
		}
		q.P = p.P.Add(dir)
		if m.controlPace(p, dir, base) != base {
			t.Fatal("accelerated into cover")
		}
		q.P = p.P.Sub(dir)
		m.Tick += Hz + 1
		if m.controlPace(p, dir, base) != base {
			t.Fatal("permanent speed")
		}
	}
}

func TestCarryRange(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		p, k, q := &m.Players[i], &m.Players[m.Teams[1-s].Slots[0]], &m.Players[m.Teams[1-s].Slots[2]]
		p.P = m.spot(s, Length-15.34, Width/2)
		p.Target = m.spot(s, Length, Width/2)
		m.trap(i)
		m.Ball.Launched -= 12
		k.P = m.spot(s, Length-1, Width/2)
		q.P = m.spot(s, Length-4, Width/2+9)
		p.Finish, p.Strike, p.Pass, p.Vision, p.Dribble = .91, .91, .40, .42, .38
		p.Inclination = 0
		m.Teams[s].Current[shooting] = 2
		plan := m.shotPlan(p, 15, 2, false, false)
		lane := func() shootingLane { return m.shootingLane(p, m.Ball.P, 0, plan) }
		clear := lane()
		shoot := m.weigh(i)
		if shoot != m.weigh(i) {
			t.Fatal("choice consumed luck")
		}
		k.V = Vec{0, 4}
		left := lane()
		k.V.Y = -4
		right := lane()
		k.V = Vec{}
		q.P = m.Ball.P.Add(p.Facing.Times(1.5))
		blocked, wait := lane(), m.weigh(i)
		q.P.Y += 9
		p.Facing = p.Facing.Times(-1)
		back := m.weigh(i)
		p.Facing = p.Facing.Times(-1)
		p.Finish, p.Strike, p.Pass, p.Vision, p.Dribble = .37, .4, .9, .9, .86
		goOn := m.weigh(i)
		t.Logf("side %d lane=%+.3f moving=%+.3f/%+.3f blocked=%.3f shot minus best alternative %.3f blocked %.3f dribbler %.3f", s, clear.opening, left.aim, right.aim, blocked.opening, shoot.finish-max(shoot.carry, shoot.release), wait.finish-max(wait.carry, wait.release), goOn.finish-max(goOn.carry, goOn.release))
		if left.aim >= 0 || right.aim <= 0 || math.Abs(left.aim+right.aim) > 1e-6 || blocked.opening >= clear.opening || back.finish >= 0 || wait.finish >= wait.carry || goOn.finish >= goOn.carry || shoot.finish <= max(shoot.carry, shoot.release) {
			t.Fatalf("lane %v shot %v blocked %v back %v dribbler %v", clear, shoot, wait, back, goOn)
		}
	}
}

func TestCarryContain(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p, q := &m.Players[m.Ball.Owner], &m.Players[m.Teams[1-s].Slots[2]]
		f := p.Facing
		p.V = f.Times(4.8)
		q.P = m.Ball.P.Add(f.Times(1.1))
		q.V = f.Times(-.5)
		q.Target = m.Ball.P
		m.containCarrier(p)
		if q.Target.Sub(q.P).Dot(f) >= 0 {
			t.Fatal("retreated from an exposed ball", q.Target, q.P)
		}
		q.P = p.P.Sub(f.Times(.65))
		q.Target = m.Ball.P
		m.containCarrier(p)
		if math.Abs(q.Target.Y-p.P.Y) < .19 {
			t.Fatal("target through shielding carrier")
		}
		q.Busy = m.Tick + 1
		q.Target = m.Ball.P
		m.containCarrier(p)
		if q.Target != m.Ball.P {
			t.Fatal("changed recovery target")
		}
	}
}

func TestCarryLaunchSample(t *testing.T) {
	for s := range 2 {
		m, i := incomingCut(t, s)
		ref, _ := incomingCut(t, s)
		var launch Ball
		event, dt := 0, 0.
		m.follow(nil, func(n int, b Ball, left float64) {
			event, launch, dt = n, b, left
		})
		ref.advanceBall()
		if event == 0 || m.Events[event-1].Kind != "shot" || launch.Last != i || dt <= 0 || dt >= Step || launch.P == m.Ball.P {
			t.Fatalf("lost launch %d %.6f", event, dt)
		}
		if m.Ball != ref.Ball || m.Random != ref.Random {
			t.Fatal("probe changed the shot")
		}
		ob, ow := goalPath(launch, dt, m.ownEnd(1-s))
		rb, rw := goalPath(m.Ball, Step, m.ownEnd(1-s))
		if ob != rb || ow != rw {
			t.Fatal("projection changed across uninterrupted remainder")
		}
	}
}

func TestCarryRelease(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j := m.Ball.Owner, m.Teams[s].Slots[7]
		p, r := &m.Players[i], &m.Players[j]
		g := &m.Players[m.Teams[1-s].Slots[0]]
		cover := &m.Players[m.Teams[1-s].Slots[1]]
		p.P = m.spot(s, Length-14.34, Width/2-3)
		p.Pass, p.Vision, p.Strike, p.Finish, p.Dribble = .94, .93, .53, .54, .52
		p.Inclination = 0
		m.trap(i)
		m.Ball.Launched -= 16
		g.P = m.spot(s, Length-1, Width/2-6)
		cover.P = m.spot(s, Length-1, Width/2+11)
		r.P = m.spot(s, Length-3, Width/2+1)
		r.Target = r.P
		r.Touch = .84
		c := m.weigh(i)
		if c.to != j || c.release <= max(c.finish, c.carry) {
			t.Fatalf("ignored unmarked teammate in front of open goal %+v", c)
		}
		cover.P = m.spot(s, Length-6, Width/2+11)
		if off := m.weigh(i); off.to == j {
			t.Fatal("offside target", off)
		}
	}
}
