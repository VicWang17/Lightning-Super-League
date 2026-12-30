package pitch

import (
	"math"
	"testing"
)

// Coordinates are metres. Isolate a single touch from tactical target selection.
func laneFixture(t testing.TB) *Match {
	m := match(t, 81)
	m.Restart = nil
	m.Tick = 500
	for i := range m.Players {
		m.Players[i].P = Vec{9, 6}
		m.Players[i].V = Vec{}
	}
	m.Ball = Ball{P: Vec{20, 20}, V: Vec{24, 0}, Z: Radius, Last: 1, Owner: -1, Intended: 2, Flight: "pass"}
	return m
}

func TestChronology(t *testing.T) {
	t.Run("bounce retains pre-impact travel", func(t *testing.T) {
		const impact = .04
		b := Ball{V: Vec{10, 0}, Z: Radius + 2*impact + 4.905*impact*impact, VZ: -2}
		b.fly()
		want := 10 * (impact + (1-.044*impact)*.83*(Step-impact))
		if b.Bounces != 1 || math.Abs(b.P.X-want) > 1e-9 {
			t.Fatalf("travel %.6f, expected %.6f", b.P.X, want)
		}
	})
	t.Run("first line determines restart", func(t *testing.T) {
		for _, s := range []int{0, 1} {
			m := laneFixture(t)
			m.Ball.P = m.spot(s, Length-.05, .51)
			m.Ball.V = Vec{11 * m.SideSign(s), -19}
			m.Ball.Last = m.Teams[s].Slots[2]
			m.advanceBall()
			if m.Restart == nil || m.Restart.Why != "goal_kick" || m.Restart.Side == s {
				t.Fatalf("goal line at 14.5 ms, touchline at 32.6 ms, got %+v", m.Restart)
			}
		}
	})
	t.Run("cannot control a pass after touchline", func(t *testing.T) {
		m := laneFixture(t)
		m.Ball.P = Vec{30, .01}
		m.Ball.V = Vec{24, -8}
		m.Players[2].P = Vec{31.29, .14}
		m.advanceBall()
		if m.Restart == nil || m.Restart.Why != "throw" || m.Ball.Owner >= 0 || math.Abs(m.Restart.Spot.X-30.36) > 1e-8 {
			t.Fatalf("whole ball out at x=30.36, owner=%d restart=%+v", m.Ball.Owner, m.Restart)
		}
	})
	t.Run("first reachable disk beats nearest centre", func(t *testing.T) {
		// Before adaptive reach every team-mate tried to play this ball.
		// Keep the exact legacy result as well as the new contact order.
		m := laneFixture(t)
		m.Version = "pitch/16"
		m.Players[2].P = Vec{20.36, 20.81}
		m.Players[3].P = Vec{20.80, 20.12}
		m.advanceBall()
		if m.Ball.Owner != 3 {
			t.Fatalf("3 is already within reach, awarded to %d", m.Ball.Owner)
		}
		m = laneFixture(t)
		m.Players[2].P = Vec{20.36, 20.81}
		m.Players[3].P = Vec{20.80, 20.12}
		n := len(m.Events)
		m.advanceBall()
		if len(m.Events) == n || m.Events[n].Actor != 3 || m.Events[n].Kind != "miscontrol" || m.Ball.Owner >= 0 || math.Abs(m.Events[n].Spot[0]-(20.80-math.Sqrt(.405*.405-.12*.12))) > 1e-8 {
			t.Fatalf("the sideways reach should miss and the next player must meet the hard pass: %+v", m.Events[n:])
		}
		// A team-mate already in the ball's path still blocks it.
		m = laneFixture(t)
		m.Players[2].P = Vec{20.36, 20.81}
		m.Players[3].P = Vec{20.32, 20.12}
		n = len(m.Events)
		m.advanceBall()
		if len(m.Events) == n || m.Events[n].Actor != 3 || m.Events[n].Spot[0] != 20 {
			t.Fatal("passed through an earlier body", m.Events[n:])
		}
	})
	t.Run("angled post before full crossing", func(t *testing.T) {
		for _, s := range []int{0, 1} {
			m := laneFixture(t)
			m.Ball.P = m.spot(s, Length-.3, Width/2+GoalSpan/2-.45)
			m.Ball.V = Vec{12 * m.SideSign(s), 18}
			m.Ball.Last = m.Teams[s].Slots[6]
			m.Ball.Flight = "shot"
			m.advanceBall()
			if m.Ball.Flight != "post" || m.Restart != nil || m.Ball.V.X*m.SideSign(s) >= 0 {
				t.Fatalf("passes through post centre at 25ms, got %s %+v", m.Ball.Flight, m.Restart)
			}
		}
	})
	t.Run("bar contact precedes goal", func(t *testing.T) {
		m := laneFixture(t)
		m.Ball.P = Vec{Length - .15, Width / 2}
		m.Ball.Z = Bar + .31
		m.Ball.V = Vec{5.8, 0}
		m.Ball.VZ = -12
		m.advanceBall()
		if m.Ball.Flight != "post" || m.Score[0] != 0 {
			t.Fatalf("bar crossed inside step, got %s %v", m.Ball.Flight, m.Score)
		}
	})
	t.Run("no bounce after the ball has left play", func(t *testing.T) {
		m := laneFixture(t)
		m.Ball.P = Vec{31, .01}
		m.Ball.V = Vec{0, -15}
		m.Ball.VZ = -3
		m.Ball.Z = Radius + .12
		start := len(m.Events)
		m.advanceBall()
		for _, e := range m.Events[start:] {
			if e.Kind == "bounce" {
				t.Fatalf("retroactive bounce after out: %+v", e.Spot)
			}
		}
	})
	t.Run("contact event at the ball not end of tick", func(t *testing.T) {
		m := laneFixture(t)
		m.Version = "pitch/16"
		m.Players[2].P = Vec{20.94, 20}
		m.advanceBall()
		ev := m.Events[len(m.Events)-1]
		if ev.Kind != "receive" || math.Abs(ev.Spot[0]-20.11) > 1e-6 {
			t.Fatalf("event %s at %.6f, expected x=20.11", ev.Kind, ev.Spot[0])
		}
		// A prepared instep waits for the ball to enter the stance.
		// The high-speed case leaves the foot without a completed pass.
		for _, speed := range []float64{14, 24} {
			m = laneFixture(t)
			m.Ball.V.X = speed
			m.Players[2].P = Vec{20.94, 20}
			m.advanceBall()
			ev = m.Events[len(m.Events)-1]
			want := "receive"
			if speed == 24 {
				want = "miscontrol"
			}
			if ev.Kind != want || math.Abs(ev.Spot[0]-20.535) > 1e-6 || (m.Ball.Owner == 2) != (speed == 14) {
				t.Fatalf("first contact changed at %.0f m/s, got %+v", speed, ev)
			}
		}
	})
}

func TestRestartRequiresArrival(t *testing.T) {
	m := match(t, 14)
	m.stop(0, "free", Vec{49, 21}, 4*Hz)
	r := m.Restart
	p := &m.Players[r.Taker]
	p.P = Vec{12, 21}
	p.V = Vec{}
	m.Tick = r.TakeAt + 5*Hz
	before := p.P
	m.restartPlay()
	if m.Restart == nil || p.P.Sub(before).Len() > p.top()*Step {
		t.Fatalf("late taker jumped %.2fm", p.P.Sub(before).Len())
	}
	for n := 0; n < 20*Hz && m.Restart != nil; n++ {
		m.TickOnce()
	}
	if m.Restart != nil || p.P.Sub(r.Spot).Len() > .9+1e-6 {
		t.Fatal("deadlock or out-of-range kick", m.Tick, p.P)
	}
}

func TestAreaConsistentWithPaint(t *testing.T) {
	for _, s := range []int{0, 1} {
		for _, c := range []struct {
			x, y float64
			pen  bool
		}{{9.5, 9, true}, {10, 10, true}, {10.001, 0, false}, {6, 10.001, false}} {
			m := laneFixture(t)
			def := m.Teams[s].Slots[1]
			att := m.Teams[other(s)].Slots[5]
			m.Players[att].P = m.spot(s, c.x, Width/2+c.y)
			m.Random = 800 // the second sample triggers a foul
			m.challenge(def, att, .45)
			if m.Restart == nil || (m.Restart.Why == "penalty") != c.pen {
				t.Errorf("side=%d x=%.3f y=%.3f expected penalty=%v, restart=%+v", s, c.x, c.y, c.pen, m.Restart)
			}
		}
	}
}

func TestShootoutSweepsKeeperAndBar(t *testing.T) {
	m := laneFixture(t)
	m.Ball.P = Vec{Length - .15, Width / 2}
	m.Ball.Z = Bar + .31
	m.Ball.V = Vec{5.8, 0}
	m.Ball.VZ = -12
	keeper := &m.Players[m.Teams[1].Slots[0]]
	keeper.P = Vec{Length - .2, Width/2 + 2}
	if saved, goal, done := m.penaltyFlight(keeper); saved || goal || !done || m.Ball.V.X >= 0 {
		t.Fatal("penetrated crossbar", saved, goal, done, m.Ball)
	}
	m.Ball = Ball{P: Vec{Length - 1, 21}, V: Vec{27, 0}, Z: .5, Owner: -1}
	keeper.P = Vec{Length - .5, 21.88}
	if saved, goal, done := m.penaltyFlight(keeper); !saved || goal || !done || m.Ball.P.X > Length {
		t.Fatal("missed swept save")
	}
}

func TestLegacyReadOnly(t *testing.T) {
	m := match(t, 42)
	m.Version = "pitch/2"
	data, _ := m.Save()
	if _, err := Recover(data); err == nil {
		t.Fatal("cannot resume an unfinished match using new physics")
	}
	// Build the legacy fixture without pitch/12-only player state.
	// Relabelling a modern save with live strain must fail validation.
	m.Version = "pitch/11"
	m.Advance(100000)
	m.Version = "pitch/2"
	data, _ = m.Save()
	restored, err := Recover(data)
	if err != nil || restored.Version != "pitch/2" || restored.Score != m.Score {
		t.Fatal("lost archived result", err)
	}
}
