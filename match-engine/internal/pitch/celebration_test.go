package pitch

import (
	"bytes"
	"math"
	"testing"
)

func goalScene(t *testing.T, s int, phase Stage, remaining, margin int, own bool) *Match {
	t.Helper()
	m := match(t, 83)
	m.Stage = phase
	m.Tick = 40000
	m.PeriodTick = Half - remaining
	if phase == ExtraB || phase == ExtraA {
		m.PeriodTick = Extra - remaining
	}
	m.Restart = nil
	m.Score[s], m.Score[1-s] = max(0, margin-1), max(0, 1-margin)
	l := m.Teams[s].Slots
	for k, i := range l {
		if k > 0 {
			m.Players[i].P = m.spot(s, 22, 4+4*float64(k))
		}
	}
	m.Players[l[7]].P = m.spot(s, 56, 17)
	m.Players[l[6]].P = m.spot(s, 54, 21)
	m.Players[l[5]].P = m.spot(s, 50, 19)
	scorer := l[7]
	if own {
		scorer = m.Teams[1-s].Slots[2]
	}
	m.Ball = Ball{P: m.spot(s, Length+.21, Width/2), Z: .65, Last: scorer, Owner: -1, Intended: -1, V: Vec{22 * m.SideSign(s), 0}, Flight: "shot"}
	m.bounds(m.spot(s, Length-.6, Width/2), .67)
	if m.Restart == nil || m.Restart.Celebration == nil || m.Score[s]-m.Score[1-s] != margin {
		t.Fatal("goal not registered")
	}
	return m
}

func TestCelebrationRestart(t *testing.T) {
	for _, s := range []int{0, 1} {
		for _, phase := range []Stage{First, Second, ExtraA, ExtraB} {
			m := goalScene(t, s, phase, 60*Hz, 1, false)
			r := m.Restart
			c := r.Celebration
			duration := 6 * Hz
			if phase == Second || phase == ExtraB {
				duration = 8 * Hz
			}
			if c.Until-c.Start != duration || c.Scorer != m.Teams[s].Slots[7] || c.Mates != [2]int{m.Teams[s].Slots[6], m.Teams[s].Slots[5]} {
				t.Fatalf("selection %+v", c)
			}
			scorer := &m.Players[c.Scorer]
			start := scorer.P
			m.Advance(c.Start + 2*Hz)
			if m.Ball.Flight != "net" || scorer.pose(m.Tick) != "celebrate" || start.Y-scorer.P.Y < 3 {
				t.Fatalf("no run to touchline: %+v", scorer)
			}
			raw, err := m.Save()
			if err != nil {
				t.Fatal(err)
			}
			clone, err := Recover(raw)
			if err != nil {
				t.Fatal(err)
			}
			m.Advance(c.Until - 1)
			for _, j := range c.Mates {
				if m.Players[j].P.Sub(scorer.P).Len() > 3 || m.Players[j].pose(m.Tick) != "join" {
					t.Fatal("support did not join", phase, s)
				}
			}
			m.TickOnce()
			if m.Ball.Flight != "dead" || m.Ball.P != r.Spot || m.Restart == nil || scorer.pose(m.Tick) == "celebrate" {
				t.Fatal("unexpected return phase")
			}
			for m.Restart != nil && m.Tick < r.TakeAt+10*Hz {
				m.TickOnce()
			}
			if m.Tick < r.TakeAt || m.Restart != nil || m.Stoppage != m.Tick-c.Start || m.Players[r.Taker].P.Sub(r.Spot).Len() > .9 {
				t.Fatal("kick timing", s, m.Tick, r, m.Stoppage)
			}
			for side := range m.Teams {
				for _, i := range m.Teams[side].Slots {
					if i >= 0 && i != r.Taker && m.attacking(side, m.Players[i].P.X) > Length/2 {
						t.Fatal("player outside own half")
					}
				}
			}
			clone.Advance(m.Tick)
			a, _ := m.Save()
			b, _ := clone.Save()
			if !bytes.Equal(a, b) {
				t.Fatal("recover drift")
			}
		}
	}
}

func TestCelebrationContext(t *testing.T) {
	for _, tc := range []struct{ left, margin, duration int }{{600, -1, 60}, {60, -1, 30}, {60, 0, 120}, {60, 1, 160}, {60, 2, 100}} {
		m := goalScene(t, 0, Second, tc.left*Hz, tc.margin, false)
		if m.Restart.Celebration.Until-m.Tick != tc.duration {
			t.Fatal(tc)
		}
	}
	m := goalScene(t, 1, Second, 60*Hz, 1, true)
	if c := m.Restart.Celebration; c.Scorer != -1 || c.Until-c.Start > 3*Hz {
		t.Fatal(c)
	}
	for _, a := range m.Frame().Actors {
		if m.Players[a.I].Side == 0 && (a.Pose == "join" || a.Pose == "celebrate") {
			t.Fatal("wrong side")
		}
	}
	m = goalScene(t, 0, Second, 60*Hz, 1, false)
	c := m.Restart.Celebration
	old := c.Scorer
	req := Request{Key: "replace-scorer", Revision: m.Teams[0].Revision, Change: Change{Subs: []Swap{{Out: m.Players[old].ID, In: m.Players[11].ID}}}}
	if _, err := m.Submit(0, req); err != nil {
		t.Fatal(err)
	}
	if c.Scorer != -1 || m.Players[old].active() || m.Players[11].pose(m.Tick) == "celebrate" {
		t.Fatal("sub inherited scorer")
	}
	m.Advance(m.Tick + Hz)
	raw, _ := m.Save()
	if _, err := Recover(raw); err != nil {
		t.Fatal(err)
	}
	c.Scorer = m.Teams[1].Slots[6]
	raw, _ = m.Save()
	if _, err := Recover(raw); err == nil {
		t.Fatal("wrong team accepted")
	}
	c.Scorer = -1
	c.Mates[1] = c.Mates[0]
	raw, _ = m.Save()
	if _, err := Recover(raw); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestCelebrationWhistle(t *testing.T) {
	for _, phase := range []Stage{First, Second, ExtraA, ExtraB} {
		m := goalScene(t, 0, phase, 0, 1, false)
		m.Added = 5
		m.Advance(m.Tick + 5)
		if m.Stage == phase || m.Restart != nil && m.Restart.Celebration != nil || m.Score[0] != 1 {
			t.Fatal("whistle", phase, m.Stage)
		}
		for _, a := range m.Frame().Actors {
			if a.Pose == "celebrate" || a.Pose == "join" {
				t.Fatal("stale pose")
			}
		}
		if m.Stage == Finished {
			count := len(m.Events)
			m.Advance(m.Tick + 200)
			if len(m.Events) != count || m.Events[count-1].Kind != "end" {
				t.Fatal("kick after full time")
			}
		}
	}
	m := goalScene(t, 0, First, 4*Hz, 1, false)
	m.Advance(m.Tick + 4*Hz)
	if m.Added != int(math.Floor(4.*Hz/3)) {
		t.Fatal("wrong stoppage", m.Added)
	}
}

func TestLegacyNet(t *testing.T) {
	m, err := NewReplay(pair(20), "pitch/7")
	if err != nil {
		t.Fatal(err)
	}
	m.Restart = nil
	m.Ball = Ball{P: Vec{Length + .21, Width / 2}, Z: .65, Last: 7, Owner: -1, Intended: -1, V: Vec{22, 0}, Flight: "shot"}
	m.bounds(Vec{Length - .6, Width / 2}, .67)
	m.Advance(2 * Hz)
	if m.Restart == nil || m.Restart.Celebration != nil || m.Restart.TakeAt != 9*Hz || m.Ball.P.X != Length/2 {
		t.Fatal("changed v7")
	}
}
