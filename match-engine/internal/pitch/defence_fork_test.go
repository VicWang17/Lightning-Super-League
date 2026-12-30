package pitch

import (
	"encoding/json"
	"sync"
	"testing"
)

// Preselect live pitch/18 positions without looking at their outcomes.
// The two four-second continuations never share mutable slices or a
// mutable plan. The unbranched match still selects the next sample.
type contestBranch struct {
	First, Delay                                                                                                           int
	Lost, Regain, Slide, Poke, Clear, Back, Short, Pass, Forward, Shot, Near, Foul, Beat, Contact, Out, Controlled, Inside int
	Progress                                                                                                               float64
}
type contestPair struct {
	Arm        string
	Game, Tick int
	Old, New   contestBranch
}

func forkPoint(m *Match) (string, int) {
	b := m.Ball
	if m.Restart != nil || b.Last < 0 || m.Stage == Finished || m.Stage == Interval || m.Stage == Shootout {
		return "", -1
	}
	p := &m.Players[b.Last]
	if p.keeper() {
		return "", -1
	}
	s := 1 - p.Side
	if b.Flight == "push" && m.Tick == b.Launched {
		j, _ := m.nearest(s, b.P, -1, false)
		return "push", j
	}
	if b.Owner < 0 || b.Plan != nil || b.PlantUntil > m.Tick || (m.Tick+1)%4 != 0 {
		return "", -1
	}
	at := b.P.Add(p.V.Times(.28)).Field(.25)
	r := m.chaseBall(s, at)
	if r.first < 0 {
		return "", -1
	}
	q := &m.Players[r.first]
	goal := m.spot(s, 0, Width/2)
	if m.attacking(p.Side, b.P.X) < Length/3 && r.arrival <= .55 && m.Tick-b.Launched >= 3 {
		return "exit", r.first
	}
	if r.arrival >= .09 && r.backup >= .68 && m.attacking(s, at.X) <= 26 && q.P.Sub(at).Dot(goal.Sub(at).Unit()) >= .48 && m.overload(s, r.first, at) >= 0 {
		return "two", r.first
	}
	if r.arrival < .18 && q.Busy <= m.Tick && q.P.Sub(b.P).Len() < 1.28 {
		return "duel", r.first
	}
	d := goal.Sub(b.P).Len()
	if d >= 12 && d <= 17 && p.Facing.Dot(goal.Sub(b.P).Unit()) > .55 && m.Tick-b.Launched >= 8 && p.Busy <= m.Tick {
		return "look", r.first
	}
	return "", -1
}

func playBranch(m *Match, version string, j int) (r contestBranch) {
	// A deep copy keeps plans, bench, instructions and receipts private.
	clone := *m
	clone.Events = m.Events[max(0, len(m.Events)-48):]
	data, err := clone.Save()
	if err != nil {
		panic(err)
	}
	var z Match
	if err = json.Unmarshal(data, &z); err != nil {
		panic(err)
	}
	z.Version = version
	i := m.Ball.Last
	side := m.Players[i].Side
	sign := m.SideSign(side)
	goal := m.spot(side, Length, Width/2)
	for k := 1; k <= 4*Hz; k++ {
		n := len(z.Events)
		z.TickOnce()
		if z.Ball.Attempt != nil && z.Ball.Attempt.Slide {
			r.Slide = 1
		}
		for _, e := range z.Events[n:] {
			switch e.Kind {
			case "poke":
				r.Poke = 1
			case "tackle":
				if e.Flight == "poke" {
					r.Regain = 1
				}
			case "foul":
				r.Foul = 1
			case "shot":
				if e.Side == side {
					r.Shot = 1
					if goal.Sub(Vec{e.Spot[0], e.Spot[1]}).Len() < 8 {
						r.Near = 1
					}
				}
			case "clearance":
				r.Clear = 1
			case "pass", "chip", "cross":
				if e.Side == side && r.Pass == 0 {
					r.Pass = 1
					d := z.Players[e.Other].P.Sub(Vec{e.Spot[0], e.Spot[1]})
					if d.X*sign < 0 {
						r.Back = 1
					} else if d.Len() <= 12 {
						r.Short = 1
					}
					if d.X*sign > 2 {
						r.Forward = 1
					}
				}
			}
		}
		if r.First == 0 && (r.Pass+r.Shot+r.Clear > 0) {
			r.First = k
		}
		if z.Restart != nil || z.Stage != m.Stage {
			r.Out = 1
			break
		}
		if j >= 0 && k == 8 && z.Players[j].P.Sub(z.Ball.P).Dot(goal.Sub(z.Ball.P).Unit()) > 0 {
			r.Inside = 1
		}
		if j >= 0 && z.Players[j].P.Sub(z.Players[i].P).Len() < .61 {
			r.Contact = 1
		}
		if o := z.Ball.Owner; o >= 0 {
			if z.Players[o].Side != side {
				r.Lost = 1
				break
			}
			r.Progress = (z.Ball.P.X - m.Ball.P.X) * sign
			if o == i && j >= 0 && (z.Players[i].P.X-z.Players[j].P.X)*sign > 0 && (m.Players[i].P.X-m.Players[j].P.X)*sign <= 0 {
				r.Beat = 1
			}
			if r.Delay == 0 && m.Ball.Flight == "push" {
				r.Delay = k
				if o == i {
					r.Controlled = 1
				}
			}
		}
	}
	return r
}
func TestDefenceForks(t *testing.T) {
	d := studyDir(t)
	specs := lockedStudy(t)
	rows := make([][]contestPair, len(specs))
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for g := w; g < len(rows); g += 4 {
				m, err := NewReplay(specs[g], "pitch/18")
				if err != nil {
					t.Error(err)
					return
				}
				wait := map[string]int{}
				for m.Stage != Finished && m.Tick < 100000 {
					m.TickOnce()
					arm, j := forkPoint(m)
					if arm == "" || m.Tick < wait[arm] {
						continue
					}
					wait[arm] = m.Tick + 40*Hz
					a := contestPair{Arm: arm, Game: g + 1, Tick: m.Tick}
					a.Old = playBranch(m, "pitch/18", j)
					a.New = playBranch(m, "pitch/19", j)
					rows[g] = append(rows[g], a)
				}
				if m.Stage != Finished {
					t.Errorf("unfinished fixture %d", g+1)
				}
			}
		}()
	}
	wg.Wait()
	var all []contestPair
	for _, g := range rows {
		all = append(all, g...)
	}
	if !t.Failed() {
		writeLineRows(t, d, "pairs.json", all)
		t.Log(len(all), "paired positions")
	}
}
