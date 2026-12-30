package pitch

import (
	"math"
	"testing"
)

// Feed actual deliveries through the swept contact search. Only the
// initial position and incoming velocity are specified.
func incomingCut(t *testing.T, s int) (*Match, int) {
	m := channel(t, s)
	target := m.Teams[s].Slots[7]
	from := m.Teams[s].Slots[6]
	p := &m.Players[target]
	p.P = m.spot(s, 57.5, 21)
	p.Facing = Vec{m.SideSign(s), 0}
	p.Touch, p.Finish, p.Strike, p.Vision = .85, .92, .81, .8
	m.Players[from].P = m.spot(s, 61, 12)
	m.Players[m.Teams[1-s].Slots[0]].P = m.spot(s, 61, 14)
	m.Ball = Ball{P: p.P.Add(Vec{m.SideSign(s) * .32, -.98}), Z: Radius, V: Vec{-5 * m.SideSign(s), 12}, Owner: -1, Last: from, Intended: target, Launched: m.Tick - 15, Flight: "pass"}
	m.Teams[s].Stats.Passes++
	return m, target
}

func TestFinishFirstTime(t *testing.T) {
	for s := range 2 {
		for _, condition := range []string{"open", "late", "behind", "screen", "offside", "hot", "unintended", "high"} {
			m, i := incomingCut(t, s)
			switch condition {
			case "late":
				m.Ball.Launched = m.Tick - 2
			case "behind":
				m.Players[i].Facing.X *= -1
			case "screen":
				for k := 0; k < 3; k++ {
					m.Players[m.Teams[1-s].Slots[k]].P = m.spot(s, 59, 20+float64(k))
				}
			case "offside":
				m.Ball.Beyond = 1 << i
			case "hot":
				m.Ball.V = m.Ball.V.Times(2.45)
			case "unintended":
				m.Ball.Intended = -1
			case "high":
				m.Ball.Z = .65
			}
			n := len(m.Events)
			m.advanceBall()
			a := m.Events[n:]
			stats := m.Teams[s].Stats
			if condition == "open" {
				if len(a) != 2 || a[0].Kind != "receive" || !a[0].OneTouch || a[1].Kind != "shot" || a[1].Tick != a[0].Tick ||
					a[1].Spot != a[0].Spot || a[1].Actor != i || stats.Shots != 1 || stats.Completed != 1 || m.Ball.Flight != "shot" ||
					m.Ball.Owner >= 0 || m.Ball.Gather != nil || m.Ball.V.X*m.SideSign(s) <= 0 ||
					(m.Ball.P.X-a[1].Spot[0])*m.SideSign(s) <= 0 {
					t.Fatalf("first touch did not continue the flight: %v %+v", a, m.Ball)
				}
			} else {
				if stats.Shots != 0 {
					t.Fatalf("forced shot: %s", condition)
				}
				if condition == "offside" && (m.Restart == nil || stats.Completed != 0 || stats.Offside != 1) {
					t.Fatal("offside took effect too late")
				}
				if condition == "hot" && (stats.Completed != 0 || m.Ball.Flight != "loose") {
					t.Fatal("overhit pass credited")
				}
			}
		}
	}
}

func TestBoxWindows(t *testing.T) {
	for s := range 2 {
		for _, wing := range []float64{-1, 1} {
			m := channel(t, s)
			t1 := m.Teams[s].Slots
			carrier, screen := t1[3], t1[4]
			spot := m.spot(s, 61, 21+wing*9)
			m.Players[carrier].P = spot
			m.trap(carrier)
			m.Players[screen].P = m.spot(s, 48, 21)
			saved := m.Players[screen].Target
			for k, j := range t1[5:] {
				m.Players[j].P = m.spot(s, 50+float64(k), 21+wing*(float64(k)*4-4))
			}
			m.boxRuns(s, carrier, screen, spot, 61)
			var near, far, trail int
			for _, j := range t1[5:] {
				q := &m.Players[j]
				aim := q.Target
				x := m.attacking(s, aim.X)
				if x > 60.36 || q.RunUntil <= m.Tick {
					t.Fatal("run not timed to line", s, q)
				}
				switch {
				case x < 57:
					trail++
				case (aim.Y-21)*wing > 0:
					near++
				default:
					far++
				}
			}
			if near != 1 || far != 1 || trail != 1 || saved != m.Players[screen].Target {
				t.Fatal("duplicate or unprotected runs", near, far, trail)
			}
			q := &m.Players[t1[5]]
			q.P = m.spot(s, 55, 21)
			q.Target = m.spot(s, 55.6, 21)
			q.V = Vec{5 * m.SideSign(s), 0}
			aim := m.lead(&m.Players[carrier], q, spot)
			if math.Abs(aim.point.X-q.Target.X) > .001 {
				t.Fatal("passed through the waiting player", aim)
			}
		}
	}
}

func TestAimAndPressure(t *testing.T) {
	for s := range 2 {
		m, i := incomingCut(t, s)
		p := &m.Players[i]
		g := &m.Players[m.Teams[1-s].Slots[0]]
		for _, side := range []float64{-1, 1} {
			g.P = m.spot(s, 60, 21+side)
			if m.aimSide(p, p.P, 0)*side >= 0 {
				t.Fatal("aim ignored keeper")
			}
		}
		for _, high := range []bool{true, false} {
			m := channel(t, s)
			j := m.Teams[s].Slots[0]
			q := &m.Players[j]
			m.trap(j)
			if high {
				m.Ball.Z = 1.1
			}
			m.Players[m.Teams[1-s].Slots[7]].P = m.spot(s, 5, 21)
			original := q.Decision
			m.TickOnce()
			if high && q.Decision != original || !high && (q.Decision >= original || q.Decision <= m.Tick) {
				t.Fatal("backpass pressure timing", high, q.Decision, original)
			}
		}
	}
}

func TestLoftRiskOnDescent(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := &m.Players[m.Ball.Owner]
		q := &m.Players[m.Teams[s].Slots[7]]
		from := m.Ball.P
		q.P = m.spot(s, 55, 21)
		q.Target = q.P
		d := m.lead(p, q, from)
		for k, j := range m.Teams[1-s].Slots {
			m.Players[j].P = m.spot(s, 20+float64(k), 40)
		}
		risk := func() float64 {
			return m.dropRisk(p, q, d, m.loftWindow(p, q, from, d), m.passingWindow(p, q, from, d), true)
		}
		free := risk()
		m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 52, 21)
		if risk() <= free {
			t.Fatal("ignored opponent at head height", free, risk())
		}
	}
}

// Same moving pass, same eight defenders, both attacking directions. Vary
// skills only. No assertion fixes how often a particular style must shoot.
func TestFirstShotStyle(t *testing.T) {
	for s := range 2 {
		var shots [2]int
		for role := range shots {
			for depth := 6; depth <= 12; depth++ {
				for lateral := -4; lateral <= 4; lateral++ {
					m, i := incomingCut(t, s)
					p := &m.Players[i]
					p.P = m.spot(s, Length-float64(depth), Width/2+float64(lateral))
					m.Ball.P = p.P.Add(Vec{.32 * m.SideSign(s), -.98})
					if role == 0 {
						p.Finish, p.Strike, p.Pass, p.Vision = .9, .85, .55, .55
					} else {
						p.Finish, p.Strike, p.Pass, p.Vision = .55, .55, .9, .85
					}
					m.advanceBall()
					shots[role] += m.Teams[s].Stats.Shots
				}
			}
		}
		t.Logf("side %d, first shots out of 63, finisher %d creator %d", s, shots[0], shots[1])
		if shots[0] <= shots[1] || shots[1] == 0 || shots[0] == 63 {
			t.Fatal("first-time style indistinguishable or forced")
		}
	}
}
