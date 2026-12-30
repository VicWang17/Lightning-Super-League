package pitch

import (
	"encoding/json"
	"testing"
)

// Counterfactual: restore only the defending outfield players' short-term
// reserve immediately after a live turnover. All other state including the
// ball, the attacker's load, both teams' stamina and the RNG is identical.
type chaseResult struct {
	Last                                                           string
	Pressure, Gain, Cover, InterceptTime, Next, AtKick, Gap, Ahead float64
	Safe, PassIntoSpace, Hurried, Screened, Calls                  int
	Seconds, Best, Held, Run, Open, FreeRun, Recovery              float64
	Defenders, Passes                                              int
	End                                                            string
	Halfway, Third, Shot                                           bool
}
type chasePair struct {
	Arm                      string
	Seed, Side, Tick, Behind int
	Load                     float64
	Live, Rested, Early      chaseResult
}

func followTurnover(t *testing.T, raw []byte, s int, rested, early bool) chaseResult {
	t.Helper()
	var m Match
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if rested {
		for k, i := range m.Teams[s].Slots {
			if k != 0 && i >= 0 {
				m.Players[i].Strain = 0
			}
		}
	}
	r := chaseResult{End: "time"}
	x := m.attacking(s, m.Ball.P.X)
	launch, receiver := 0, -1
	for n := 1; n <= 15*Hz; n++ {
		// Test-only branch. Check for a visible forward option after the
		// first touch. Pull the next decision forward, never force a pass.
		if i := m.Ball.Owner; early && i >= 0 && m.Tick-m.Ball.Launched == 8 && m.Ball.Plan == nil {
			p := &m.Players[i]
			at := m.Ball.P
			if !p.keeper() && p.Decision > m.Tick+6 && m.chaseBall(s, at).arrival < 1.3 {
				for _, j := range m.Teams[p.Side].Slots {
					if j < 0 || j == i {
						continue
					}
					q := &m.Players[j]
					if q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
						continue
					}
					d := m.lead(p, q, at)
					delta := d.point.Sub(at)
					if delta.X*m.SideSign(p.Side) < 3 || delta.Unit().Dot(p.Facing) < .25 {
						continue
					}
					w := m.passingWindow(p, q, at, d)
					if w.receive > .12 && w.lane > .04 {
						p.Decision = m.Tick + 6
						r.Calls++
						break
					}
				}
			}
		}
		length := len(m.Events)
		m.TickOnce()
		r.Seconds = float64(n) * Step
		for _, e := range m.Events[length:] {
			switch e.Kind {
			case "added", "post", "bounce", "tactics", "sub", "injury", "yellow", "red":
				continue
			case "foul", "corner", "throw", "half", "end", "goal_kick", "offside", "goal":
				r.End = e.Kind
				return r
			}
			if e.Side == s {
				if e.Kind == "intercept" && receiver >= 0 {
					r.InterceptTime = float64(n-launch) * Step
					r.Gap = m.Players[receiver].P.Sub(Vec{e.Spot[0], e.Spot[1]}).Len()
				}
				r.End = e.Kind
				return r
			}
			if e.Kind == "shot" {
				r.Shot = true
				r.End = "shot"
				return r
			}
			if e.Kind == "pass" || e.Kind == "chip" || e.Kind == "cross" {
				r.Passes++
				r.Last = e.Kind
				launch, receiver = n, e.Other
				if receiver < 0 {
					continue
				}
				point := Vec{e.Spot[0], e.Spot[1]}
				p, q := &m.Players[e.Actor], &m.Players[receiver]
				r.AtKick = m.attacking(1-s, point.X)
				r.Gain = (q.P.X - point.X) * m.SideSign(1-s)
				r.Pressure = m.chaseBall(s, point).arrival
				r.Cover = m.chaseBall(s, q.P).arrival
				r.Ahead = q.V.X * m.SideSign(1-s)
				if r.Pressure <= .5 {
					r.Hurried++
				}
				if r.Cover < .6 {
					r.Screened++
				}
				r.Next = m.chaseBall(s, point.Add(Vec{m.SideSign(1-s) * 2, 0})).arrival
				if r.Pressure > .85 && r.Next > 1 && !p.keeper() {
					r.Safe++
					if r.Gain >= 3 {
						r.PassIntoSpace++
					}
				}
			}
		}
		i := m.Ball.Owner
		if i < 0 || m.Players[i].Side == s {
			continue
		}
		p := &m.Players[i]
		at := m.attacking(s, m.Ball.P.X)
		r.Held += Step
		r.Run += p.V.Len() * Step
		r.Best = max(r.Best, x-at)
		if at < Length/3 {
			r.Third = true
		}
		behind := 0
		top := 0.
		for k, j := range m.Teams[s].Slots {
			if k == 0 || j < 0 {
				continue
			}
			q := &m.Players[j]
			if m.attacking(s, q.P.X) > at+1 {
				behind++
				top = max(top, -m.SideSign(s)*q.V.X)
			}
		}
		if !r.Halfway && at < Length/2 && x-at > 6 {
			r.Halfway = true
			r.Defenders = behind
		}
		// Ball carrier with room for another stride, not just a loose ball.
		if !p.keeper() && m.chaseBall(s, m.Ball.P).arrival > .85 && p.V.X*m.SideSign(s) < -1 {
			r.Open += Step
			r.FreeRun += p.V.Len() * Step
			r.Recovery += top * Step
		}
	}
	return r
}
func TestLineChase(t *testing.T) {
	dir := studyDir(t)
	_, v := studyPresets()
	var rows []chasePair
	for _, arm := range []string{"base", "high", "direct"} {
		for seed := 987781; seed < 987805; seed++ {
			for side := range 2 {
				g := labSpec(seed, side)
				if arm != "base" {
					teamAt(&g, side).Tactics = setupLab(v[1])
				}
				if arm == "direct" {
					a := v[0]
					a[tempo], a[passing] = 4, 0
					teamAt(&g, 1-side).Tactics = setupLab(a)
				}
				m, err := New(g)
				if err != nil {
					t.Fatal(err)
				}
				next := 0
				for m.Stage != Finished && m.Tick < 100000 {
					seq := len(m.Events)
					m.TickOnce()
					if m.Tick < next || m.Restart != nil || m.Ball.Owner < 0 || m.Players[m.Ball.Owner].Side == side {
						continue
					}
					for _, e := range m.Events[seq:] {
						if e.Side != 1-side || e.Kind != "tackle" && e.Kind != "intercept" {
							continue
						}
						x := m.attacking(side, e.Spot[0])
						if x < Length/2 {
							continue
						}
						f := chasePair{Arm: arm, Seed: seed, Side: side, Tick: m.Tick}
						for k, j := range m.Teams[side].Slots {
							if k != 0 && j >= 0 && m.attacking(side, m.Players[j].P.X) > x+1 {
								f.Behind++
								f.Load += m.Players[j].Strain
							}
						}
						if f.Behind < 2 {
							continue
						}
						start := *m
						start.Events = nil
						raw, err := start.Save()
						if err != nil {
							t.Fatal(err)
						}
						f.Live = followTurnover(t, raw, side, false, false)
						f.Rested = followTurnover(t, raw, side, true, false)
						f.Early = followTurnover(t, raw, side, false, true)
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
	writeLineRows(t, dir, "chase.json", rows)
}
