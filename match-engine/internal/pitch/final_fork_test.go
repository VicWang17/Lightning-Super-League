package pitch

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// Fork just after the foot strikes the ball. Keep the entire state and
// current kick event. No one knows the next owner or the result.
type endPlay struct {
	End                                                                                                         string
	Time, Turns, Aborted, FaceJumps, ToThird, Wall, ForwardWall, Received, Switch, Choices, Exit, LostAt, Saves int
	Goal, Shot, Close, Entry, Keeper, Same, Stuck                                                               bool
	Range, Best, Width                                                                                          float64
}
type endPair struct {
	Game, Tick, Side int
	Arm              string
	A, B             endPlay
}

func forkEnd(raw []byte, v string, clip bool) (endPlay, []byte) {
	var m Match
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(err)
	}
	m.Version = v
	start := m.Tick
	b := &m.Ball
	a, via := b.Last, b.Intended
	s := m.Players[a].Side
	x := m.attacking(s, b.P.X)
	r := endPlay{End: "time"}
	var frames []Frame
	last, other, who, from, run := a, via, a, via, 0
	startY := b.P.Y
	for k := 0; k <= 10*Hz; k++ {
		if clip {
			frames = append(frames, m.Frame())
		}
		if k == 10*Hz || m.Stage == Finished || !clip && r.End != "time" {
			break
		}
		i, face, plan, n := b.Owner, Vec{}, b.Plan, len(m.Events)
		if i >= 0 {
			face = m.Players[i].Facing
		}
		m.TickOnce()
		if r.End != "time" {
			continue
		}
		r.Time = k + 1
		if plan == nil && b.Plan != nil && b.Plan.Turning {
			r.Turns++
		}
		if plan != nil && plan.Turning && b.Plan == nil && b.Owner == i {
			r.Aborted++
		}
		if b.Owner == i && i >= 0 && m.Players[i].Side == s && m.attacking(s, b.P.X) >= 2*Length/3 && face.Dot(m.Players[i].Facing) < 0 {
			r.FaceJumps++
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "post", "bounce", "tactics", "injury", "red", "yellow", "sub", "added":
				continue
			case "shot":
				if e.Side == s && !r.Shot {
					r.Shot = true
					r.Range = math.Hypot(Length-m.attacking(s, e.Spot[0]), Width/2-e.Spot[1])
					r.Close = r.Range < 8
				}
				continue
			case "goal", "offside", "foul", "throw", "corner", "goal_kick", "end", "half":
				r.End = e.Kind
				r.Goal = e.Side == s && e.Kind == "goal"
				break
			}
			if r.End != "time" {
				break
			}
			if e.Side != s {
				r.End = e.Kind
				if e.Actor >= 0 && m.Players[e.Actor].keeper() {
					if !r.Shot {
						r.Keeper = true
					} else if e.Kind == "save" {
						r.Saves++
					}
				}
				if !r.Shot {
					r.LostAt = k + 1
				}
				break
			}
			if r.Shot {
				r.End = "second"
				break
			}
			switch e.Kind {
			case "receive":
				if e.Actor != other || e.Other != last {
					who, from = -1, -1
					run = 0
					continue
				}
				r.Received++
				if who == last && from == other {
					run++
				} else if last == from && other == who {
					run++
				} else {
					run = 1
				}
				if run == 4 && r.Received == 4 && r.Same && m.attacking(s, e.Spot[0])-x < 3 {
					r.Stuck = true
				}
				if r.Received == 1 && last == a && other == via {
					r.Same = true
				}
				if r.Received == 2 && last == via {
					if other == a {
						r.Wall++
						if m.attacking(s, e.Spot[0]) > x+3 {
							r.ForwardWall++
						}
					} else {
						r.ToThird++
					}
				}
				who, from = last, other
			case "pass", "chip", "cross":
				last, other = e.Actor, e.Other
				if (e.Spot[1]-Width/2)*(startY-Width/2) < 0 {
					r.Switch++
				}
			case "header", "miscontrol", "deflection":
				last, other, who, from, run = -1, -1, -1, -1, 0
			}
		}
		if r.End == "time" && b.Owner >= 0 && m.Players[b.Owner].Side == s {
			r.Best = max(r.Best, m.attacking(s, b.P.X)-x)
			r.Width = max(r.Width, math.Abs(b.P.Y-startY))
			r.Entry = r.Entry || m.inArea(1-s, b.P)
			if b.Owner == via && r.Same && r.Received == 1 && m.Tick-b.Launched == 6 {
				r.Choices++
				if count, _ := m.exits(via, a, b.P); count > 0 {
					r.Exit++
				}
			}
		}
	}
	if !clip {
		return r, nil
	}
	data, err := json.Marshal(map[string]any{"frames": frames, "events": m.Events, "tick": start, "fixture": m.ID, "info": m.Info()})
	if err != nil {
		panic(err)
	}
	return r, data
}
func TestFinalForks(t *testing.T) {
	dir := studyDir(t)
	var pairs []endPair
	_, v := studyPresets()
	captures := map[string]bool{}
	play := func(spec Spec, game int, arm string) {
		m, err := NewReplay(spec, "pitch/13")
		if err != nil {
			t.Fatal(err)
		}
		next := 0
		for m.Stage != Finished && m.Tick < 100000 {
			n := len(m.Events)
			m.TickOnce()
			b := &m.Ball
			if len(m.Events) == n || b.Intended < 0 || b.Last < 0 || b.Launched != m.Tick || m.Restart != nil {
				continue
			}
			if b.Flight != "pass" && b.Flight != "cross" && b.Flight != "chip" {
				continue
			}
			s := m.Players[b.Last].Side
			force := ""
			if arm == "locked" {
				if game == 1 && m.Tick == 3069 {
					force = "long"
				}
				if game == 29 && m.Tick == 63475 {
					force = "loop"
				}
				if game == 1 && m.Tick == 1690 {
					force = "central"
				}
			}
			eligible := !(m.Tick < next || m.PeriodTick > Half-10*Hz || m.attacking(s, b.P.X) < 2*Length/3 && m.attacking(s, m.Players[b.Intended].P.X) < 2*Length/3)
			if force == "" && !eligible {
				continue
			}
			c := *m
			c.Events = c.Events[n:]
			raw, err := c.Save()
			if err != nil {
				t.Fatal(err)
			}
			row := endPair{Game: game, Tick: m.Tick, Side: s, Arm: arm}
			row.A, _ = forkEnd(raw, "pitch/13", false)
			row.B, _ = forkEnd(raw, Version, false)
			a, z := row.A, row.B
			if eligible {
				pairs = append(pairs, row)
				next = m.Tick + 10*Hz
			}
			key := force
			if key == "" && arm == "locked" {
				switch {
				case a.Close && z.Keeper && z.Time >= 9:
					key = "sweep"
				case a.Keeper && z.Goal:
					key = "risk"
				case a.Close && !z.Shot && z.End == "intercept" && z.Time > 12:
					key = "recovery"
				case z.Goal && z.ToThird > 0 && !a.Shot:
					key = "third"
				case a.Stuck && z.ToThird > 0 && z.Best > 3:
					key = "escape"
				case z.ForwardWall > 0 && z.Shot && !a.Shot:
					key = "wall"
				case a.Shot && !z.Shot && z.Turns > 0 && z.LostAt > 20:
					key = "pressure"
				case a.Close && z.Shot && !z.Close && z.Range < 14:
					key = "early"
				}
			}
			if key == "" || captures[key] {
				continue
			}
			captures[key] = true
			for _, v := range []string{"pitch/13", Version} {
				r, data := forkEnd(raw, v, true)
				if v == Version && r != row.B || v == "pitch/13" && r != row.A {
					t.Fatal("divergent capture", key)
				}
				if err := os.WriteFile(dir+"/"+key+v[6:]+".json", data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Log(key, game, m.Tick, a.End, z.End)
		}
		if m.Stage != Finished {
			t.Fatal("stalled", game)
		}
	}
	if os.Getenv("LSL_EXTRA") == "1" {
		for seed := 861041; seed < 861073; seed++ {
			for side := range 2 {
				for _, arm := range []string{"even", "press"} {
					g := labSpec(seed, side)
					if arm == "press" {
						teamAt(&g, side).Tactics = setupLab(v[1])
					}
					play(g, seed, arm)
				}
			}
		}
	} else {
		for k, g := range lockedStudy(t) {
			play(g, k+1, "locked")
		}
	}
	t.Log("paired", len(pairs))
	writeLineRows(t, dir, "forks.json", pairs)
}
