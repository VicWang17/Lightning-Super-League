package pitch

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

type pacePlay struct {
	End                                                                                          string
	Over, Third, Area, Shot, Offside, Lost, FarTouch                                             bool
	Crossed, Entered, Gained, Released, Ended                                                    int
	Best, First3, OpenMetres, OpenTime, Effort                                                   float64
	Passes, Hurried, Tight, OpenPasses, ThirdMan, ThirdClean, FarRuns, Runs, Kept, Checked, Seen int
}
type pacePair struct {
	Group            string
	Seed, Side, Tick int
	A, B             pacePlay
	Clip             string
}

// All markers refer to controlled positions. Neither a lob crossing the
// halfway line nor a miscontrol near goal is counted as a successful entry.
func playPace(t *testing.T, raw []byte, pair pacePair, v string, capture bool) pacePlay {
	t.Helper()
	var m Match
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m.Version = v
	s := pair.Side
	m.startBreak(s)
	start := m.attacking(s, m.Ball.P.X)
	y := m.Ball.P.Y - Width/2
	r := pacePlay{End: "time"}
	sign := m.SideSign(s)
	old, via, receiver, passer := -1, -1, -1, -1
	free := false
	var frames []Frame
	var runs [36]int
	var wing uint64
	for k, j := range m.Teams[s].Slots {
		if k > 0 && j >= 0 && math.Abs(y) > 5 && (m.Players[j].P.Y-Width/2)*math.Copysign(1, y) < -3 {
			wing |= 1 << j
		}
	}
	for n := 0; n <= 15*Hz; n++ {
		if capture && n <= 10*Hz {
			frames = append(frames, m.Frame())
		}
		if n >= 15*Hz || m.Stage == Finished || r.End != "time" && (!capture || n >= 10*Hz) {
			break
		}
		seq := len(m.Events)
		m.TickOnce()
		if r.End != "time" {
			continue
		}
		r.Ended = n + 1
		for _, e := range m.Events[seq:] {
			switch e.Kind {
			case "added", "post", "bounce", "tactics", "sub", "red", "yellow", "injury":
				continue
			case "half", "end", "throw", "corner", "goal_kick", "offside", "goal", "foul":
				r.End = e.Kind
				r.Offside = e.Kind == "offside"
			}
			if r.End != "time" {
				break
			}
			if e.Side != s {
				r.End = e.Kind
				r.Lost = true
				break
			}
			switch e.Kind {
			case "shot":
				r.Shot = true
				r.End = "shot"
			case "pass", "chip", "cross":
				r.Passes++
				passer, receiver = e.Actor, e.Other
				if r.Released == 0 {
					r.Released = n + 1
				}
				if m.chaseBall(1-s, Vec{e.Spot[0], e.Spot[1]}).arrival <= .5 {
					r.Hurried++
				}
				free = receiver >= 0 && m.chaseBall(1-s, m.Players[receiver].P).arrival >= .6
				if free {
					r.OpenPasses++
				} else {
					r.Tight++
				}
				for k, j := range m.Teams[s].Slots {
					if k == 0 || j < 0 || j == receiver || j == passer {
						continue
					}
					q := &m.Players[j]
					if sign*q.V.X > 2 && q.RunUntil > m.Tick {
						runs[j] = m.Tick
					}
				}
			case "receive":
				if e.Actor == receiver && e.Other == passer && passer >= 0 {
					if via == passer && old != receiver {
						r.ThirdMan++
						if free {
							r.ThirdClean++
						}
					}
					old, via = passer, receiver
					if wing&(1<<receiver) != 0 && m.attacking(s, e.Spot[0]) > start+5 {
						r.FarTouch = true
					}
				} else {
					old, via = -1, -1
				}
				receiver = -1
			case "miscontrol", "header", "deflection":
				old, via, receiver = -1, -1, -1
			}
		}
		if r.End != "time" {
			continue
		}
		b := &m.Ball
		if c := b.Check; c != nil {
			if c.Started == m.Tick {
				r.Checked++
			}
			if c.Seen == m.Tick {
				r.Seen++
			}
		}
		if b.Owner >= 0 && m.Players[b.Owner].Side == s {
			p := &m.Players[b.Owner]
			x := m.attacking(s, b.P.X)
			r.Best = max(r.Best, x-start)
			if n < 3*Hz {
				r.First3 = r.Best
			}
			if x > Length/2 && x-start > 6 && !r.Over {
				r.Over = true
				r.Crossed = n + 1
			}
			if x > 2*Length/3 && !r.Third {
				r.Third = true
				r.Entered = n + 1
			}
			if m.inArea(1-s, b.P) {
				r.Area = true
			}
			if x-start > 10 && r.Gained == 0 {
				r.Gained = n + 1
			}
			if !p.keeper() && p.V.X*sign > 1 && m.chaseBall(1-s, b.P).arrival > .85 {
				r.OpenMetres += p.V.Len() * Step
				r.OpenTime += Step
			}
		}
		for k, i := range m.Teams[s].Slots {
			if k == 0 || i < 0 {
				continue
			}
			p := &m.Players[i]
			if runs[i] > 0 && m.Tick-runs[i] == 9 {
				r.Runs++
				if sign*p.V.X > 2 {
					r.Kept++
				}
				runs[i] = 0
			}
			if i != b.Owner && i != b.Intended && wing&(1<<i) != 0 && sign*p.V.X > p.top()*.62 {
				r.FarRuns++
			}
			if p.V.Len() > .7*p.top() {
				r.Effort += p.V.Len() * Step
			}
		}
	}
	if capture {
		writeLineRows(t, studyDir(t), pair.Clip+v[6:]+".json", map[string]any{"frames": frames, "events": m.Events, "info": m.Info(), "fixture": pair.Seed, "tick": pair.Tick})
	}
	return r
}

func TestPacePairs(t *testing.T) {
	dir := studyDir(t)
	_, v := studyPresets()
	var rows []pacePair
	clips := map[string]bool{}
	n := 4
	if os.Getenv("LSL_CONFIRM") == "1" {
		n = 24
	}
	for _, arm := range []string{"high", "direct", "even"} {
		start := 987781
		if os.Getenv("LSL_PACE_HOLDOUT") == "1" {
			start = 948351
		}
		for seed := start; seed < start+n; seed++ {
			for side := range 2 {
				s := 1 - side
				g := labSpec(seed, side)
				if arm != "even" {
					teamAt(&g, side).Tactics = setupLab(v[1])
				}
				if arm == "direct" {
					a := v[0]
					a[tempo], a[passing] = 4, 0
					teamAt(&g, s).Tactics = setupLab(a)
				}
				m, err := NewReplay(g, "pitch/12")
				if err != nil {
					t.Fatal(err)
				}
				next := 0
				for m.Stage != Finished && m.Tick < 100000 {
					seq := len(m.Events)
					m.TickOnce()
					if m.Tick < next || m.Restart != nil || m.Ball.Owner < 0 || m.Players[m.Ball.Owner].Side != s {
						continue
					}
					for _, e := range m.Events[seq:] {
						if e.Side != s || e.Kind != "intercept" && e.Kind != "tackle" {
							continue
						}
						x := m.attacking(s, e.Spot[0])
						if x > Length/2 {
							continue
						}
						out := 0
						for k, i := range m.Teams[side].Slots {
							if k != 0 && i >= 0 && m.attacking(s, m.Players[i].P.X) < x-1 {
								out++
							}
						}
						if out < 2 {
							continue
						}
						c := *m
						c.Events = nil
						raw, err := c.Save()
						if err != nil {
							t.Fatal(err)
						}
						f := pacePair{Group: arm, Seed: seed, Side: s, Tick: m.Tick}
						f.A = playPace(t, raw, f, "pitch/12", false)
						f.B = playPace(t, raw, f, Version, false)
						a, b := f.A, f.B
						if m.PeriodTick < Half-10*Hz {
							switch {
							case b.Shot && !a.Third && b.Ended <= 10*Hz:
								f.Clip = "finish"
							case b.Third && b.FarTouch && !a.FarTouch && b.Entered <= 9*Hz && b.FarRuns > 5:
								f.Clip = "weak"
							case b.Third && b.ThirdClean > 0 && !a.Third && b.Entered <= 9*Hz && b.Kept > 0:
								f.Clip = "third"
							case b.Over && b.OpenMetres > 7 && b.First3 > a.First3+4 && !a.Over && b.Third && b.Entered <= 9*Hz:
								f.Clip = "drive"
							case a.Third && b.Lost && !b.Over && b.Ended > 3*Hz && b.Ended < 8*Hz && b.FarRuns > 2:
								f.Clip = "cost"
							}
						}
						if f.Clip != "" && !clips[f.Clip] {
							clips[f.Clip] = true
							t.Log(f.Clip, arm, seed, s, m.Tick)
							if playPace(t, raw, f, "pitch/12", true) != a || playPace(t, raw, f, Version, true) != b {
								t.Fatal("clip diverged")
							}
						} else {
							f.Clip = ""
						}
						rows = append(rows, f)
						next = m.Tick + 15*Hz
						break
					}
				}
				if m.Stage != Finished {
					t.Fatal("stalled", seed)
				}
			}
		}
	}
	writeLineRows(t, dir, "pairs.json", rows)
}
