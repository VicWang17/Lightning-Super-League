package pitch

import (
	"math"
	"os"
	"sync"
	"testing"
)

// Every count comes from the public event ledger or the physical state.
// A "through" here actually arrives behind the line observed at release.
// Merely selecting a leading point cannot increment it.
type spaceAudit struct {
	Game, Group, Seed, Side                                                                                int
	Passes, Completed, Through, Ground, Chip, Cross, Short, SameStep, Close, Under, NoExit, Steps, Crowded int
	PushTicks, LongPush, PushElapsed, PushOut, Pressure, Two, Three, Escape, Turnover                      int
	Split, SplitShot, SplitGoal, SplitWide, SplitFar, SplitExtra                                           int
	Shots, Near, Central, Far, Wide, Redirect, Header, Penalty, Carry, Cutback, Rebound, OnTarget, Goals   int
	Place, Drive, Lob, Curl, Bend, BendWon, Push, Recover, Beat, Interrupted                               int
	Examples                                                                                               map[string]int
}
type possessionWindow struct {
	tick, side, actor, n, first int
	x                           float64
	gain, third, shot           bool
}

func (w *possessionWindow) active(m *Match) bool { return w.tick > 0 && m.Tick-w.tick <= 5*Hz }

// closeBlock takes a displacement. Keep the archived absolute-coordinate
// statistic in final_review_test for replay of older reports.
func (m *Match) openSupport(i, except int, at Vec) bool {
	p := &m.Players[i]
	for k, j := range m.Teams[p.Side].Slots {
		if k == 0 || j < 0 || i == j || j == except {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(at)
		if d.Size2() < 9 || d.Size2() > 324 || q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
			continue
		}
		r := m.lead(p, q, at)
		w := m.passingWindow(p, q, at, r)
		if w.receive > .1 && w.lane > .025 && m.closeBlock(p.Side, at, r.point.Sub(at)) < .45 && q.arrivalAt(r.point, .8, m.Tick) < w.flight+.05 {
			return true
		}
	}
	return false
}

func watchSpace(m *Match, r *spaceAudit) {
	r.Examples = map[string]int{}
	record := func(name string) {
		if _, ok := r.Examples[name]; !ok {
			r.Examples[name] = m.Tick
		}
	}
	var press, split possessionWindow
	started := -1
	var release Vec
	var line float64
	var passer, target, launch, defender, runner, shotTick int
	var last, tech string
	var cut, off, short bool
	launch, runner, shotTick = -100, -1, -100
	var touchAt Vec
	var touchTick int
	for m.Stage != Finished && m.Tick < 100000 {
		n, b := len(m.Events), m.Ball
		owner := b.Owner
		if started >= 0 && b.Flight != "push" && !(b.Gather != nil && b.Gather.Flight == "push") {
			ticks := m.Tick - started
			r.PushTicks += ticks
			r.PushElapsed = max(r.PushElapsed, ticks)
			if ticks > 2*Hz {
				r.LongPush++
			}
			if m.Restart != nil {
				r.PushOut++
			}
			started = -1
		}
		if owner >= 0 && m.Restart == nil && !m.Players[owner].keeper() && m.Tick%4 == 0 {
			s := m.Players[owner].Side
			r.Steps++
			if _, d := m.nearest(s, b.P, owner, false); d < 1.6 {
				r.Crowded++
			}
		}
		m.TickOnce()
		for _, e := range m.Events[n:] {
			at := Vec{e.Spot[0], e.Spot[1]}
			side := e.Side
			if e.Restart != "" || e.Kind == "half" || e.Kind == "end" || e.Kind == "throw" || e.Kind == "foul" || e.Kind == "offside" || e.Kind == "corner" || e.Kind == "goal_kick" {
				press.tick, split.tick, runner, launch = 0, 0, -1, -100
				cut = false
			}
			if side < 0 {
				continue
			}
			x := m.attacking(side, at.X)
			switch e.Kind {
			case "tackle", "intercept", "receive", "save", "header", "block", "deflection", "miscontrol":
				if press.active(m) && e.Side != press.side {
					r.Turnover++
					press.tick = 0
				}
				if split.active(m) && e.Side != split.side {
					split.tick = 0
				}
				if runner >= 0 {
					if e.Kind == "receive" && e.Flight == "push" && e.Actor == runner {
						r.Recover++
						if (at.X-m.Players[defender].P.X)*m.SideSign(side) > .3 {
							r.Beat++
							record("beat")
						}
					} else if e.Side != m.Players[runner].Side {
						r.Interrupted++
						record("lostPush")
					}
					runner = -1
				}
				if e.Kind == "receive" || e.Kind == "tackle" || e.Kind == "intercept" {
					touchAt, touchTick = at, m.Tick
				}
				cut = false
				if e.Kind == "receive" && e.Other == passer && launch >= 0 && (e.Flight == "pass" || e.Flight == "cross" || e.Flight == "chip") {
					if tech == "bend" {
						r.BendWon++
						record("bendWon")
					}
					if short && m.Tick-launch <= 2 {
						r.SameStep++
					}
					if press.active(m) {
						press.n++
						if press.n == 2 {
							r.Two++
						}
						if press.n >= 2 && !press.third && e.Actor != press.actor && e.Actor != press.first {
							press.third = true
							r.Three++
						}
						if press.n == 1 {
							press.first = e.Actor
						}
					}
					if split.active(m) {
						split.n++
					}
					gain := x - m.attacking(side, release.X)
					if !off && e.Actor == target && gain >= 4 && x > line+.35 && line >= Length/2 && m.attacking(side, release.X) < line-.3 {
						r.Through++
						record("through")
					}
					if !off && gain >= 5 && x >= Length/2 && !split.active(m) && m.bypassed(side) >= 2 {
						behind := 0
						for k, j := range m.Teams[1-side].Slots {
							if j >= 0 && k != 0 {
								p := m.Players[j]
								if (at.X-p.P.X)*m.SideSign(side) > .5 && (p.P.X-release.X)*m.SideSign(side) > .5 {
									behind++
								}
							}
						}
						if behind >= 2 {
							r.Split++
							split = possessionWindow{tick: m.Tick, side: side}
						}
					}
					cut = math.Abs(release.Y-Width/2) > 5 && m.attacking(side, release.X) > Length-13 && gain < .5 && math.Abs(at.Y-Width/2) < 6
					if m.Ball.Owner == e.Actor && !m.Players[e.Actor].keeper() && m.chaseBall(1-side, at).arrival < .7 {
						r.Under++
						if !m.openSupport(e.Actor, e.Other, at) {
							r.NoExit++
						}
						if !press.active(m) && x < 2*Length/3 {
							press = possessionWindow{tick: m.Tick, actor: e.Actor, side: side, x: x, first: -1}
							r.Pressure++
						}
					}
				}
				launch = -100
			case "pass", "cross", "chip":
				release, tech, last, passer, target, launch = at, e.Technique, e.Kind, e.Actor, e.Other, m.Tick
				line = m.lineAt(side)
				off = e.Restart != "" || m.Ball.Offside
				if last == "pass" {
					r.Ground++
				} else if last == "chip" {
					r.Chip++
				} else {
					r.Cross++
				}
				if tech == "bend" {
					r.Bend++
					record("bend")
				}
				short = false
				if e.Other >= 0 && e.Restart == "" {
					q := &m.Players[e.Other]
					short = at.Sub(q.P).Len() <= .65+.30*q.Touch
					if short {
						r.Short++
						record("short")
						if x >= 2*Length/3 && last == "pass" {
							r.Close++
						}
					}
				}
			case "dribble":
				if e.Flight == "push" {
					r.Push++
					started = m.Tick
					runner = e.Actor
					defender, _ = m.nearest(1-side, at, -1, true)
					record("push")
				}
			case "shot":
				press.tick = 0
				if split.active(m) && !split.shot && split.side == side {
					split.shot = true
					r.SplitShot++
					if math.Abs(at.Y-Width/2) > 4 {
						r.SplitWide++
					}
					if math.Hypot(Length-x, at.Y-Width/2) >= 8 {
						r.SplitFar++
					}
					if split.n > 0 {
						r.SplitExtra++
						record("combination")
					}
				}
				r.Shots++
				d := math.Hypot(Length-x, at.Y-Width/2)
				if d < 8 {
					r.Near++
				}
				if d >= 12 {
					r.Far++
				}
				if math.Abs(at.Y-Width/2) > 4 {
					r.Wide++
				} else if d < 8 {
					r.Central++
				}
				if cut && m.Tick-touchTick < 2*Hz {
					r.Cutback++
					record("cutback")
				}
				if m.Tick-shotTick < 2*Hz {
					r.Rebound++
				}
				shotTick = m.Tick
				if m.Tick-touchTick <= 6*Hz && at.Sub(touchAt).Len() > 4 {
					r.Carry++
				}
				if e.Restart == "penalty" {
					r.Penalty++
				}
				if e.Seq > 1 {
					before := m.Events[e.Seq-2]
					if before.Tick == e.Tick && before.Actor == e.Actor {
						if before.Kind == "header" {
							r.Header++
						}
						if before.OneTouch {
							r.Redirect++
						}
					}
				}
				switch e.Technique {
				case "place":
					r.Place++
				case "drive":
					r.Drive++
				case "curl":
					r.Curl++
				case "lob":
					r.Lob++
				}
				if e.Technique != "" {
					record(e.Technique)
				}
				cut = false
			case "goal":
				if split.active(m) && split.shot && side == split.side {
					r.SplitGoal++
				}
				if e.Flight == "shot" && m.Tick-shotTick <= 2*Hz {
					record("goal")
				}
				split.tick, press.tick, runner = 0, 0, -1
			}
		}
		if press.active(m) && !press.gain && press.n >= 2 && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == press.side && m.attacking(press.side, m.Ball.P.X) >= press.x+5 {
			r.Escape++
			press.gain = true
			record("two")
		}
	}
	for _, a := range m.Teams {
		r.Passes += a.Stats.Passes
		r.Completed += a.Stats.Completed
		r.OnTarget += a.Stats.OnTarget
	}
	r.Goals = m.Score[0] + m.Score[1]
	if m.Stage != Finished || r.Shots != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots || r.Passes != r.Ground+r.Chip+r.Cross {
		panic("space audit counts")
	}
}
func spaceJobs(t *testing.T) ([]Spec, []spaceAudit) {
	var specs []Spec
	var rows []spaceAudit
	for k, g := range lockedStudy(t) {
		specs = append(specs, g)
		rows = append(rows, spaceAudit{Game: k + 1, Seed: k + 1})
	}
	for group := 1; group <= 2; group++ {
		for seed := 173301; seed < 173333; seed++ {
			for side := range 2 {
				g := labSpec(seed, side)
				if group == 2 {
					g = relaySpec(seed, side, 4, 2)
				}
				specs = append(specs, g)
				rows = append(rows, spaceAudit{Game: len(rows) + 1, Group: group, Seed: seed, Side: side})
			}
		}
	}
	if os.Getenv("LSL_LOCKED_ONLY") == "1" {
		return specs[:128], rows[:128]
	}
	if os.Getenv("LSL_SAMPLE") == "1" {
		return specs[:48], rows[:48]
	}
	return specs, rows
}
func TestSpaceActions(t *testing.T) {
	dir := studyDir(t)
	specs, rows := spaceJobs(t)
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := k; i < len(specs); i += 4 {
				m, err := studyMatch(specs[i])
				if err != nil {
					t.Error(err)
					return
				}
				watchSpace(m, &rows[i])
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, dir, "actions.json", rows)
	}
}
