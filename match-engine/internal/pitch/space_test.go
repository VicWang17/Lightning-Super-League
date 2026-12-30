package pitch

import (
	"math"
	"testing"
)

// The pitch is mirrored in world space. Every actor, including both keepers,
// remains available. No test can grant control by editing a match result.
func channel(t testing.TB, s int) *Match {
	m, err := New(labSpec(8071, s))
	if err != nil {
		t.Fatal(err)
	}
	m.Restart = nil
	m.Tick = 200
	for side, spots := range [2][8]Vec{
		{{3, 21}, {17, 13}, {16, 30}, {29, 6}, {32, 19}, {30, 36}, {39, 11}, {42, 27}},
		{{61, 21}, {44, 12}, {44, 21}, {32, 3}, {36, 34}, {28, 39}, {16, 8}, {14, 36}},
	} {
		for slot, a := range spots {
			j := m.Teams[side^s].Slots[slot]
			p := &m.Players[j]
			p.P = m.spot(s, a.X, a.Y)
			p.Target = p.P
			p.Facing = Vec{m.SideSign(side ^ s), 0}
			p.V = Vec{}
		}
	}
	i := m.Teams[s].Slots[4]
	m.trap(i)
	m.Ball.Launched -= 15
	return m
}
func TestReceiverDoesNotBacktrack(t *testing.T) {
	for side := range 2 {
		m := channel(t, side)
		j := m.Teams[side].Slots[7]
		p := &m.Players[j]
		sign := m.SideSign(side)
		p.V = Vec{4 * sign, 0}
		p.Target = m.spot(side, 50, 27)
		// A legal diagonal pass through an unprotected channel.
		m.kick(m.Ball.Owner, m.spot(side, 47, 27).Sub(m.Ball.P).Unit().Times(18), 0, "pass", j)
		m.targets()
		if (p.Target.X-p.P.X)*sign < 0 {
			t.Errorf("runner at %v is being sent back to %v", p.P, p.Target)
		}
	}
}
func TestNoBlindStep(t *testing.T) {
	for side := range 2 {
		m := channel(t, side)
		tm := &m.Teams[1-side]
		m.Players[m.Ball.Owner].Facing = Vec{m.SideSign(side), 0}
		m.targets()
		base := m.Players[tm.Slots[2]].Target.X
		tm.Current[offside] = 2
		m.targets()
		now := m.Players[tm.Slots[2]].Target.X
		if (now-base)*m.SideSign(1-side) > .01 {
			t.Errorf("no pressure on the passer but trap ordered an advance of %.2fm", math.Abs(now-base))
		}
	}
}
func TestOpenLoftCanBeTakenDown(t *testing.T) {
	m := channel(t, 0)
	j := m.Teams[0].Slots[7]
	p := &m.Players[j]
	p.Facing = Vec{-1, 0}
	m.Ball = Ball{P: p.P.Sub(Vec{.64, 0}), Z: 1.79, V: Vec{3, 0}, VZ: -5, Launched: m.Tick - 21, Last: m.Teams[0].Slots[4], Intended: j, Owner: -1, Flight: "chip"}
	for range 6 {
		m.Tick++
		m.advanceBall()
		if m.Ball.Owner >= 0 {
			break
		}
	}
	if m.Ball.Owner != j || m.Teams[0].Stats.Headers != 0 {
		t.Errorf("unopposed, dropping pass was redirected instead of controlled: %+v", m.Ball)
	}
}
func TestHeadWithSupport(t *testing.T) {
	for _, x := range []float64{55, 52} {
		m := channel(t, 0)
		j := m.Teams[0].Slots[7]
		p := &m.Players[j]
		p.P = m.spot(0, 53, 28)
		p.Facing = Vec{0, -1}
		m.Players[m.Teams[0].Slots[6]].P = m.spot(0, x, 21)
		m.Players[m.Teams[1].Slots[1]].P = m.spot(0, 54, 27.5)
		m.Ball = Ball{P: p.P, Z: 1.85, V: Vec{1, -6}, VZ: -1, Launched: m.Tick - 21, Last: 4, Intended: j, Owner: -1, Flight: "cross"}
		m.arrival(touch{player: j, height: 1.85, kind: "header"})
		if x == 55 {
			if m.Ball.Intended == m.Teams[0].Slots[6] {
				t.Error("layoff went to an offside team-mate")
			}
			continue
		}
		if m.Ball.Flight != "head" || m.Ball.Intended != m.Teams[0].Slots[6] {
			t.Errorf("tightly screened header ignored open central team-mate: %+v", m.Ball)
		}
	}
}

func TestGroupStepRequiresCoverAndPressure(t *testing.T) {
	for s := range 2 {
		for _, broken := range []string{"", "gap", "late", "recover", "no-cover", "sideways"} {
			m := channel(t, s)
			team := &m.Teams[1-s]
			team.Current[offside] = 2
			press := team.Slots[4]
			back := team.Slots[1]
			m.Players[m.Ball.Owner].Facing = Vec{m.SideSign(1 - s), 0}
			m.Players[press].P = m.spot(s, 33.6, 19)
			switch broken {
			case "gap":
				m.Players[back].P = m.spot(s, 48, 12)
			case "late":
				m.Players[press].Busy = m.Tick + 4
			case "recover":
				m.Players[back].V = Vec{m.SideSign(s) * 3, 0}
			case "no-cover":
				team.Slots[2] = -1
			case "sideways":
				m.Players[m.Ball.Owner].P = m.spot(s, 43, 19)
				m.trap(m.Ball.Owner)
				m.Players[press].P = m.spot(s, 42, 19)
			}
			before := m.lineAt(s)
			m.targets()
			if broken != "" {
				if team.StepUntil > m.Tick {
					t.Errorf("step despite %s", broken)
				}
				continue
			}
			if team.StepUntil <= m.Tick || m.lineAt(s) != before {
				t.Fatal("team failed to step or referee moved the line early")
			}
			for _, k := range []int{1, 2} {
				p := m.Players[team.Slots[k]]
				if (p.Target.X-p.P.X)*m.SideSign(1-s) <= 0 {
					t.Fatal("back did not push up")
				}
			}
			m.Players[press].P = m.spot(s, 20, 10)
			m.targets()
			if team.StepUntil != 0 || team.Reorganize <= m.Tick {
				t.Error("press broken but team kept stepping")
			}
		}
	}
}

func TestHandOffWhenCovered(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		tm := &m.Teams[1-s]
		tm.Current[offside] = 0
		left, right := tm.Slots[1], tm.Slots[2]
		runner := m.Teams[s].Slots[7]
		m.Players[m.Teams[s].Slots[6]].P = m.spot(s, 12, 3)
		m.Players[left].P = m.spot(s, 44, 16)
		m.Players[right].P = m.spot(s, 44, 26)
		for k, y := range []float64{16, 20.9, 21.1, 26, 26} {
			m.Players[runner].P = m.spot(s, 42, y)
			if k == 4 {
				m.Players[right].Busy = m.Tick + Hz
			}
			m.targets()
			seen := -1
			for _, j := range tm.Slots {
				if j >= 0 && m.Players[j].Mark == runner+1 {
					if seen != -1 {
						t.Fatal("duplicate marker")
					}
					seen = j
				}
			}
			if k < 3 && seen != left || k == 3 && seen != right || k == 4 && seen == right {
				t.Errorf("s%d step %d, got %d, backs %d %d", s, k, seen, left, right)
			}
			m.Tick += 4
		}
	}
}

func TestOffsideAtContactAndInvolvement(t *testing.T) {
	for s := range 2 {
		for _, restart := range []string{"", "free", "throw", "corner", "goal_kick"} {
			m := channel(t, s)
			j := m.Teams[s].Slots[7]
			other := m.Teams[s].Slots[6]
			m.Players[j].P = m.spot(s, 46, 27)
			if restart != "" {
				m.Restart = &Restart{Why: restart, Side: s}
			}
			m.kick(m.Ball.Owner, Vec{17 * m.SideSign(s), 0}, 0, "pass", other)
			m.Restart = nil
			exempt := restart == "throw" || restart == "corner" || restart == "goal_kick"
			if (m.Ball.Beyond != 0) == exempt || m.Ball.Beyond&(1<<other) != 0 {
				t.Fatalf("bad snapshot %q", restart)
			}
			m.Players[j].P = m.spot(s, 42, 27)
			m.arrival(touch{player: j, kind: "control", height: .11})
			if (m.Teams[s].Stats.Offside > 0) == exempt {
				t.Errorf("second receiver, restart %q", restart)
			}
		}
	}
}

func TestLeadAndPreparationRecovery(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i, j := m.Ball.Owner, m.Teams[s].Slots[7]
		q := &m.Players[j]
		q.RunUntil = m.Tick + 9
		q.Target = m.spot(s, 49, 27)
		q.V = Vec{4 * m.SideSign(s), 0}
		from := m.Ball.P
		if !m.prepareThrough(i, j, false, false) {
			t.Fatal("unused passing window")
		}
		a := *m.Ball.Plan
		if m.attacking(s, a.To.X) <= 44 || m.Ball.Beyond != 0 || q.arrivalAt(a.To, .75, m.Tick) > m.passingWindow(&m.Players[i], q, from, m.lead(&m.Players[i], q, from)).flight+.05 {
			t.Fatalf("implausible lead %+v", a)
		}
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		recovered, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range []*Match{m, recovered} {
			g.Advance(a.StrikeAt - 1)
			if g.Ball.Owner != i || g.Ball.Plan == nil {
				t.Fatal("kicked early")
			}
			g.TickOnce()
			if g.Ball.Owner != -1 || g.Ball.Intended != j || g.Ball.Beyond != 0 {
				t.Fatal("did not release to legal runner")
			}
			g.Advance(g.Tick + 30)
		}
		left, _ := m.Save()
		right, _ := recovered.Save()
		if string(left) != string(right) {
			t.Fatal("flight changed across recovery")
		}
		m, err = Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		m.Players[j].P = m.spot(s, 45, 27)
		m.Advance(a.StrikeAt)
		if m.Ball.Beyond&(1<<j) == 0 {
			t.Fatal("early run was not offside at actual release")
		}
		m, _ = Recover(raw)
		m.endPeriod()
		if m.Ball.Plan != nil {
			t.Fatal("release survived half-time")
		}
		m, _ = Recover(raw)
		m.Ball.Plan.Receiver = i
		bad, _ := m.Save()
		if _, err = Recover(bad); err == nil {
			t.Fatal("accepted self-pass plan")
		}
	}
}
func TestPassAwayFromCloseBlock(t *testing.T) {
	m := channel(t, 0)
	point := m.Ball.P
	i := m.Teams[1].Slots[4]
	m.Players[i].P = point.Add(Vec{1.6, 0})
	if m.closeBlock(0, point, Vec{15, 0}) <= m.closeBlock(0, point, Vec{0, 15}) {
		t.Fatal("ignored nearby blocker")
	}
	m.Players[i].Busy = m.Tick + Hz
	if m.closeBlock(0, point, Vec{15, 0}) > 0 {
		t.Fatal("respected a fallen opponent")
	}
}

// A defender blocks a flat ball, then steps back to occupy the landing
// point. The second move must change the aerial option, too.
func TestLoftNeedsAnOpenLanding(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		p := &m.Players[m.Ball.Owner]
		j := m.Teams[s].Slots[7]
		q := &m.Players[j]
		q.P = m.spot(s, 56, 19)
		q.Target = q.P
		opp := m.Teams[1-s].Slots
		for k, a := range opp {
			if k > 0 {
				m.Players[a].P = m.spot(s, float64(17+k*4), 39)
			}
		}
		m.Players[opp[0]].P = m.spot(s, 63, 24)
		mark := &m.Players[opp[1]]
		mark.P = m.spot(s, 44, 19)
		from := m.Ball.P
		d := m.lead(p, q, from)
		low, high := m.passingWindow(p, q, from, d), m.loftWindow(p, q, from, d)
		mark.P = m.spot(s, 55, 19)
		watched := m.loftWindow(p, q, from, d)
		if low.lane >= 0 || high.lane <= 0 || high.receive <= 0 || watched.receive >= 0 || high.flight <= low.flight {
			t.Fatalf("flat %+v, loft %+v, marked %+v", low, high, watched)
		}
	}
}

func TestCheckingForwardCanDrawMarker(t *testing.T) {
	for s := range 2 {
		var shift [2]float64
		for mode := range 2 {
			m := channel(t, s)
			tm := &m.Teams[1-s]
			tm.Current[marking], tm.Current[offside] = mode*2, 0
			man := m.Teams[s].Slots[6]
			i := tm.Slots[1]
			m.targets()
			back := &m.Players[i]
			if back.Mark != man+1 {
				t.Fatalf("unmarked forward %d", back.Mark)
			}
			base := back.Target
			m.Players[man].P = m.spot(s, 36, 10)
			m.Players[man].V = Vec{m.SideSign(1-s) * 3.0, 0}
			m.Tick += 4
			m.targets()
			shift[mode] = (back.Target.X - base.X) * m.SideSign(1-s)
			if back.P != m.spot(s, 44, 12) {
				t.Fatal("assignment moved a defender")
			}
		}
		if shift[1] <= shift[0] || shift[1] <= 0 {
			t.Errorf("no cover cost for following the decoy %+v", shift)
		}
		t.Logf("attack %d, goal-side target follows decoy by %.2f m in zone, %.2f m tight", s, shift[0], shift[1])
	}
}

func TestOutletAndRunnerAreDifferentPlayers(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		tm := &m.Teams[s]
		m.targets()
		going, short, behind := 0, 0, 0
		for k, i := range tm.Slots {
			if k == 0 || i == m.Ball.Owner {
				continue
			}
			p := m.Players[i]
			a := m.attacking(s, p.Target.X)
			if p.RunUntil > m.Tick {
				going++
				continue
			}
			if a < m.attacking(s, m.Ball.P.X)-5 {
				behind++
			}
			if p.Target.Sub(m.Ball.P).Len() < 11 && math.Abs(p.Target.Y-m.Ball.P.Y) > 2 {
				short++
			}
		}
		if going != 1 || short == 0 || behind < 2 {
			t.Errorf("runs %d short %d cover %d", going, short, behind)
		}
	}
}
