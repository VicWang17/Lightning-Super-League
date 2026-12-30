package pitch

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

type finalChance struct {
	Tick, Actor, Age, Flight, Previous   int
	Kind                                 string
	Distance, Start, Face, Keeper, Cover float64
}
type exchange struct {
	Tick, Start, Side, Exit, Free, Pressure, Quick int
	X, Gain, Shift                                 float64
}
type zoneAudit struct {
	Ground, Adjacent, Instant, AtFeet, TightPairs, TightFlat                                                     int
	Game, Repeat, Receipts, Closed, Snaps, BackShots, BlindPass, TotalGoals, Attempts, Forward, Long, KeeperWins int
	Pairs                                                                                                        []exchange
	Shots                                                                                                        []finalChance
}

// Independent count of legal, plausible ground exits at release. No call
// into the decision under test, and no rating of who was actually selected.
func (m *Match) exits(i, except int, at Vec) (int, int) {
	count, forward := 0, 0
	p := &m.Players[i]
	for k, j := range m.Teams[p.Side].Slots {
		if j < 0 || k == 0 || i == j || j == except {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(at)
		if d.Size2() < 3*3 || d.Size2() > 18*18 || q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
			continue
		}
		r := m.lead(p, q, at)
		w := m.passingWindow(p, q, at, r)
		if w.receive > .1 && w.lane > .025 && m.closeBlock(p.Side, at, r.point) < .45 && q.arrivalAt(r.point, .8, m.Tick) < w.flight+.05 {
			count++
			if d.X*m.SideSign(p.Side) > 2 {
				forward++
			}
		}
	}
	return count, forward
}

func inspectFinal(m *Match, game, repeat int) zoneAudit {
	r := zoneAudit{Game: game, Repeat: repeat}
	a := attackTrace{side: -1}
	var audit lineSample
	var chain exchange
	var possession finalChance
	var prior, seen, received int
	lastKick := -1
	tight, measured, crowded := false, false, false
	var launch string
	for m.Stage != Finished && m.Tick < 100000 {
		n := len(m.Events)
		b := m.Ball
		face := Vec{}
		if b.Owner >= 0 {
			face = m.Players[b.Owner].Facing
		}
		m.TickOnce()
		if b.Owner >= 0 && m.Ball.Owner == b.Owner && m.attacking(m.Players[b.Owner].Side, b.P.X) >= 2*Length/3 && received > 0 && received == possession.Tick && m.Tick-possession.Tick <= 10 && face.Dot(m.Players[b.Owner].Facing) < 0 && seen != possession.Tick {
			seen = possession.Tick
			r.Snaps++
		}
		for _, e := range m.Events[n:] {
			at := Vec{e.Spot[0], e.Spot[1]}
			s := e.Side
			x := m.attacking(s, at.X)
			goal := m.spot(s, Length, Width/2)
			dist := goal.Sub(at).Len()
			prev := audit.Pairs
			a.event(m, e, &audit)
			if audit.Pairs != prev {
				chain.Tick = m.Tick
				chain.Gain = x - chain.X
				chain.Shift = at.Y - chain.Shift
				r.Pairs = append(r.Pairs, chain)
				if tight {
					r.TightPairs++
					if chain.Gain < 3 {
						r.TightFlat++
					}
				}
			}
			switch e.Kind {
			case "pass", "cross", "chip":
				if x >= 2*Length/3 && b.Owner == e.Actor && e.Other >= 0 && face.Dot(m.Ball.V.Unit()) < -.35 {
					r.BlindPass++
				}
				lastKick = m.Tick
				launch = e.Kind
				if a.run == 0 {
					tight = false
					chain = exchange{Start: m.Tick, Side: s, X: x, Shift: at.Y}
				}
				measured = e.Kind == "pass" && x >= 2*Length/3 && e.Restart == "" && e.Other >= 0
				if measured {
					r.Ground++
					q := &m.Players[e.Other]
					crowded = q.P.Sub(at).Len() <= .65+.30*q.Touch
					if crowded {
						r.Adjacent++
					}
				}
				if a.run > 0 && a.run <= 3 {
					count, fwd := m.exits(e.Actor, e.Other, at)
					if count > 0 {
						chain.Free++
					}
					if fwd > 0 {
						chain.Exit++
					}
					if m.chaseBall(1-s, at).arrival < .4 {
						chain.Pressure++
					}
					if m.Tick-possession.Tick <= 14 {
						chain.Quick++
					}
				}
				if x >= 2*Length/3 && a.run > 0 {
					r.Attempts++
					if _, f := m.exits(e.Actor, e.Other, at); f > 0 {
						r.Forward++
					}
				}
			case "tackle", "intercept", "receive", "block", "save":
				if e.Actor < 0 {
					continue
				}
				kind := e.Kind
				dt := 0
				if kind == "receive" && e.Flight != "pass" && e.Flight != "cross" && e.Flight != "chip" {
					kind = "loose"
				}
				if kind == "receive" {
					if e.Other < 0 {
						kind = "loose"
					} else if lastKick >= 0 {
						kind = launch
						dt = m.Tick - lastKick
						if measured && e.Actor == a.to && e.Other == a.from && dt <= 2 {
							r.Instant++
							if crowded {
								r.AtFeet++
							}
							tight = true
						}
						measured = false
					}
					if dt > 3*Hz && x >= 2*Length/3 {
						r.Long++
					}
				}
				if kind == "save" && (e.Flight == "pass" || e.Flight == "cross" || e.Flight == "chip") && m.Players[e.Actor].keeper() && m.Ball.Owner == e.Actor {
					r.KeeperWins++
				}
				if x >= 2*Length/3 && m.Ball.Owner == e.Actor && e.Kind == "receive" {
					r.Receipts++
					received = m.Tick
					if m.Players[e.Actor].Facing.Dot(goal.Sub(at).Unit()) < 0 {
						r.Closed++
					}
				}
				possession = finalChance{Tick: m.Tick, Actor: e.Actor, Start: dist, Flight: dt, Kind: kind}
				if e.OneTouch {
					possession.Kind = "first"
				}
			case "shot":
				c := possession
				if c.Actor != e.Actor || b.Owner != e.Actor && c.Tick != m.Tick {
					c = finalChance{Kind: "other", Start: dist, Tick: m.Tick}
				}
				if e.Seq > 1 && m.Events[e.Seq-2].Kind == "header" {
					c.Kind = "header"
				}
				if e.Restart != "" {
					c.Kind = e.Restart
					c.Start = dist
					c.Tick = m.Tick
				}
				c.Actor = e.Actor
				c.Age = m.Tick - c.Tick
				c.Tick = m.Tick
				c.Distance = dist
				c.Face = face.Dot(goal.Sub(at).Unit())
				if c.Face < 0 && b.Owner == e.Actor {
					r.BackShots++
				}
				if j := m.Teams[1-s].Slots[0]; j >= 0 {
					c.Keeper = m.attacking(1-s, m.Players[j].P.X)
				}
				c.Cover = m.laneCover(1-s, at)
				if prior > 0 {
					c.Previous = m.Tick - prior
				}
				prior = m.Tick
				r.Shots = append(r.Shots, c)
			case "throw", "corner", "goal_kick", "offside", "goal", "foul", "half":
				prior = 0
				lastKick = -1
				possession = finalChance{}
			}
		}
	}
	r.TotalGoals = m.Score[0] + m.Score[1]
	if m.Stage != Finished || len(r.Shots) != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots || len(r.Pairs) != audit.Pairs {
		panic("final count mismatch")
	}
	return r
}
func TestFinalAudit(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	n := len(specs)
	if os.Getenv("LSL_CONFIRM") == "1" {
		n *= 3
	}
	rows := make([]zoneAudit, n)
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := worker; k < n; k += 4 {
				game, a := k%len(specs), k/len(specs)
				g := specs[game]
				g.Seed ^= int64(894740113 * a)
				m, err := studyMatch(g)
				if err != nil {
					t.Error(err)
					return
				}
				rows[k] = inspectFinal(m, game+1, a)
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	writeLineRows(t, dir, "zones.json", rows)
}
func TestFinalMovie(t *testing.T) {
	d := studyDir(t)
	specs := lockedStudy(t)
	var g, tick, span int
	if _, err := fmt.Sscanf(os.Getenv("LSL_MOVIE"), "%d,%d,%d", &g, &tick, &span); err != nil {
		t.Skip("pick a match and tick")
	}
	m, err := studyMatch(specs[g-1])
	if err != nil {
		t.Fatal(err)
	}
	m.Advance(tick)
	var frames []Frame
	n := len(m.Events)
	for j := 0; j <= span && m.Stage != Finished; j++ {
		frames = append(frames, m.Frame())
		m.TickOnce()
	}
	writeLineRows(t, d, "movie.json", map[string]any{"tick": tick, "fixture": g, "events": m.Events[n:], "frames": frames, "info": m.Info()})
}
