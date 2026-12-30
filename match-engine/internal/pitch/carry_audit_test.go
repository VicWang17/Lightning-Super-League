package pitch

import (
	"math"
	"os"
	"sync"
	"testing"
)

// Read-only sample. A failed gather may belong to either side and need
// not be the final outcome of the knock-on.
type carryAudit struct {
	Game, Seed                                                                                  int
	Push, Self, Mate, Other, Unresolved, Past, Still, Accelerated, Reversed, Turnovers          int
	OwnMiss, FoeMiss, MateMiss, Timeout, Interrupted, PushMiss                                  int
	Velocity, Travel, Duration, GetSpeed, NextSpeed, NearFoot                                   float64
	Short, Long, Early, FarLook, Square, PairOpen, Ahead, CarryWins, ShotWins, AssistWins       int
	Shots, Near, Mid, Far, On, Goals, MidGoals, FarGoals, Pass, Won, Lost, Red, Fouls, Injuries int
	Run, NearPress, Spins, Against, FootSteps, Blocked                                          int
	Example                                                                                     map[string]int
}

func watchCarry(m *Match, r *carryAudit) {
	r.Example = map[string]int{}
	mark := func(s string, t int) {
		if _, ok := r.Example[s]; !ok {
			r.Example[s] = t
		}
	}
	runner, marker, kick, follow, scorer := -1, -1, -1, -1, -1
	var start Vec
	var speed float64
	var lastRange float64
	var recovery int
	for m.Stage != Finished && m.Tick < 100000 {
		b := m.Ball
		n := len(m.Events)
		facing, position := Vec{}, Vec{}
		if b.Owner >= 0 {
			facing = m.Players[b.Owner].Facing
			position = m.Players[b.Owner].P
		}
		m.TickOnce()
		a := m.Ball
		if follow >= 0 && (a.Owner != follow || m.Restart != nil) {
			follow = -1
		}
		if follow >= 0 && m.Tick-recovery == 10 {
			p := &m.Players[follow]
			r.Still++
			r.GetSpeed += speed
			r.NextSpeed += p.V.Len()
			if p.V.Len() > speed+.15 {
				r.Accelerated++
				mark("burst", kick)
			}
			if p.V.X*m.SideSign(p.Side) < 0 {
				r.Reversed++
			}
			follow = -1
		}
		if a.Owner >= 0 && a.Owner == b.Owner && m.Restart == nil {
			i := a.Owner
			p := &m.Players[i]
			if !p.keeper() {
				r.Run++
				if facing.Dot(p.Facing) < .5 {
					r.Spins++
				}
				if p.V.X*m.SideSign(p.Side) < -1.5 {
					r.Against++
				}
				if a.P.Sub(p.P).Len() < .32 {
					r.NearFoot++
				}
				if _, d := m.nearest(1-p.Side, a.P, -1, false); d < 1.4 {
					r.NearPress++
				}
				if a.P.Sub(b.P).Sub(p.P.Sub(position)).Len() > .01 {
					r.FootSteps++
				}
				v := m.spot(p.Side, Length, Width/2).Sub(a.P)
				// End-of-step looks, not the engine's exact decision count. Only
				// include carriers who retained the ball, with no promised release.
				if v.Size2() >= 144 && v.Size2() < 400 && a.Plan == nil && a.PlantUntil <= m.Tick && p.Busy <= m.Tick && m.Tick-a.Launched >= 8 && (m.Tick-a.Launched)%4 == 0 {
					r.FarLook++
					pressure := m.chaseBall(1-p.Side, a.P)
					plan := m.shotPlan(p, v.Len(), pressure.arrival, false, false)
					_, lanes := m.readMouth(p.Side, a.P, 0, plan.pace)
					best := 0.
					for k := 0; k < 4; k++ {
						best = max(best, min(lanes[k], lanes[k+1]))
					}
					if v.Unit().Dot(p.Facing) > .72 && pressure.arrival > .14 {
						r.Square++
						if best > .32 {
							r.PairOpen++
							if pressure.arrival > .65 {
								r.Ahead++
							}
							c := m.weigh(i)
							switch {
							case c.finish > max(c.carry, c.release):
								r.ShotWins++
							case c.release > c.carry:
								r.AssistWins++
							default:
								r.CarryWins++
								if pressure.arrival < .6 {
									mark("lane", m.Tick)
								}
							}
						}
					}
				}
			}
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "miscontrol":
				r.Lost++
				if b.Flight == "push" || b.Gather != nil && b.Gather.Flight == "push" {
					r.PushMiss++
					if e.Actor == e.Other {
						r.OwnMiss++
					} else if e.Other >= 0 && m.Players[e.Other].Side != e.Side {
						r.FoeMiss++
					} else {
						r.MateMiss++
					}
					if a.Flight == "loose" && a.Last == e.Actor {
						r.Timeout++
					} else {
						r.Interrupted++
					}
					mark("spill", kick)
				}
			case "dribble":
				if e.Flight == "push" {
					runner, kick = e.Actor, m.Tick
					start = a.P
					marker, _ = m.nearest(1-e.Side, a.P, -1, true)
					r.Push++
					r.Velocity += a.V.Len()
				}
			case "shot":
				scorer = e.Side
				lastRange = math.Hypot(Length-m.attacking(e.Side, e.Spot[0]), e.Spot[1]-Width/2)
				r.Shots++
				if lastRange < 8 {
					r.Near++
				} else if lastRange >= 16 {
					r.Far++
					mark("far", m.Tick)
				} else if lastRange >= 12 {
					r.Mid++
					mark("mid", m.Tick)
				}
			case "block":
				if scorer >= 0 && lastRange >= 12 {
					r.Blocked++
				}
				scorer = -1
			case "goal", "save":
				if scorer >= 0 && lastRange >= 12 {
					if e.Kind == "goal" && e.Side == scorer {
						if lastRange >= 16 {
							r.FarGoals++
						} else {
							r.MidGoals++
						}
						mark("distanceGoal", m.Tick)
					}
				}
				scorer = -1
			case "pass", "cross", "chip", "receive", "tackle", "intercept", "throw", "corner", "goal_kick", "free", "half", "end":
				scorer = -1
			}
			if e.Kind == "tackle" {
				r.Turnovers++
			}
			if e.Kind == "injury" {
				r.Injuries++
			}
			if e.Kind == "red" {
				r.Red++
			}
			if e.Kind == "foul" {
				r.Fouls++
			}
		}
		if runner >= 0 && (m.Restart != nil || a.Flight != "push" && !(a.Gather != nil && a.Gather.Flight == "push")) {
			dist := a.P.Sub(start).Len()
			r.Duration += float64(m.Tick-kick) * Step
			r.Travel += dist
			if dist < 2 {
				r.Short++
			}
			if dist > 4 {
				r.Long++
			}
			if m.Tick-kick <= 5 {
				r.Early++
			}
			p := &m.Players[runner]
			if a.Owner == runner {
				r.Self++
				follow = runner
				recovery = m.Tick
				speed = p.V.Len()
				if marker >= 0 && (p.P.X-m.Players[marker].P.X)*m.SideSign(p.Side) > 0 {
					r.Past++
					mark("beat", kick)
				}
			} else if a.Owner < 0 {
				r.Unresolved++
			} else if m.Players[a.Owner].Side != p.Side {
				r.Other++
				mark("caught", kick)
			} else {
				r.Mate++
			}
			runner = -1
		}
	}
	r.Goals = m.Score[0] + m.Score[1]
	for _, team := range m.Teams {
		r.Pass += team.Stats.Passes
		r.Won += team.Stats.Completed
		r.On += team.Stats.OnTarget
	}
	if m.Stage != Finished || r.Shots != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots {
		panic("match accounting")
	}
}
func carrySamples(t *testing.T) ([]Spec, int) {
	specs := lockedStudy(t)
	repeat := 1
	if os.Getenv("LSL_CONFIRM") == "1" {
		repeat = 3
	}
	if os.Getenv("LSL_NEW_SEEDS") == "1" {
		specs = nil
		repeat = 1
		for g := 0; g < 2; g++ {
			for seed := 197301; seed < 197333; seed++ {
				for s := range 2 {
					a := labSpec(seed, s)
					if g == 1 {
						a = relaySpec(seed, s, 4, 2)
					}
					specs = append(specs, a)
				}
			}
		}
	}
	return specs, repeat
}
func TestCarryAudit(t *testing.T) {
	d := studyDir(t)
	specs, repeat := carrySamples(t)
	rows := make([]carryAudit, len(specs)*repeat)
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := w; n < len(rows); n += 4 {
				k, seed := n%len(specs), n/len(specs)
				a := specs[k]
				a.Seed ^= int64(894740113 * seed)
				m, err := studyMatch(a)
				if err != nil {
					t.Error(err)
					return
				}
				rows[n].Game = k + 1
				rows[n].Seed = seed
				watchCarry(m, &rows[n])
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, d, "carry.json", rows)
	}
}
