package pitch

import (
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
)

// Observe contacts without feeding any information back into decisions.
// Group them by the actual toucher, not the target named by the passer.
type touchBand struct {
	Total, Lost, Near, NearLost, Hard, HardLost, Closing, ClosingLost, Back, BackLost, Wide, WideLost, Early, EarlyLost, Drop, DropLost, ShortSight, ShortSightLost int
}
type strideRecord struct {
	Game, Repeat                                                                                                                                                                           int
	Pass, Won, Shots, Goals, Near, Lost, OneTouch, Press, Third, Exit, SpillShot, SpillNear, High, HighOpen, HighShots, HighNear, HighGoals, HighCovered, Quick, HighAfterSpill, QuickNear int
	Cause                                                                                                                                                                                  map[string]int
	Touch                                                                                                                                                                                  map[string]*touchBand
	Clips                                                                                                                                                                                  map[string]int
}

func senseTouches(m *Match, game, repeat int) strideRecord {
	r := strideRecord{Game: game, Repeat: repeat, Touch: map[string]*touchBand{}, Cause: map[string]int{}, Clips: map[string]int{}}
	note := func(key string, t int) {
		if t > 0 && r.Clips[key] == 0 {
			r.Clips[key] = t
		}
	}
	type chain struct {
		side, tick    int
		shot, spilled bool
	}
	var regain, loose chain
	var lastSide, passer, via, issued int
	var flight, origin string
	var launch Vec
	var press possessionWindow
	var contact Ball
	var first int
	var highShot int
	lastSide, issued = -1, -1000
	for m.Stage != Finished && m.Tick < 100000 {
		b := m.Ball
		n := len(m.Events)
		m.TickOnce()
		if b.Gather == nil {
			contact = b
			first = m.Tick
		}

		for _, e := range m.Events[n:] {
			if e.Restart != "" || e.Kind == "foul" || e.Kind == "offside" || e.Kind == "throw" || e.Kind == "corner" || e.Kind == "goal_kick" || e.Kind == "half" || e.Kind == "end" {
				regain, loose = chain{}, chain{}
				lastSide, issued, highShot, press.tick = -1, -1000, 0, 0
				origin = ""
			}
			s := e.Side
			if s < 0 {
				continue
			}
			at := Vec{e.Spot[0], e.Spot[1]}
			x := m.attacking(s, at.X)
			switch e.Kind {
			case "pass", "chip", "cross":
				lastSide, passer, via, issued, flight, launch = s, e.Actor, e.Other, m.Tick, e.Kind, at
			case "intercept", "receive", "header", "miscontrol", "save", "tackle", "block", "deflection":
				if press.active(m) && s != press.side {
					press.tick = 0
				}
				if regain.tick > 0 && regain.side != s && e.Kind != "save" && e.Kind != "block" {
					regain.tick, highShot = 0, 0
				}
				if e.Kind == "miscontrol" {
					r.Lost++
					loose = chain{tick: m.Tick}
				}
				lost := e.Kind == "miscontrol"
				valid := issued > 0 && m.Tick-issued <= 8*Hz && e.Other == passer && lastSide >= 0
				// A second touch during the inward stroke can break up an
				// attempted reception without the first player gaining control.
				if lost || valid && (e.Kind == "receive" || e.Kind == "intercept") {
					tag := "other"
					if valid {
						tag = flight + ".target"
						if s != lastSide {
							tag = flight + ".opponent"
						} else if e.Actor != via {
							tag = flight + ".teammate"
						}
						if lost && (e.Flight == "gather" || e.Flight == "loose") {
							tag = flight + ".gather"
						}
					} else if lost {
						tag = "other." + e.Flight
						if e.Flight == "gather" && (b.Flight == "push" || b.Gather != nil && b.Gather.Flight == "push") {
							tag = "push.gather"
						}
					}
					if r.Touch[tag] == nil {
						r.Touch[tag] = &touchBand{}
					}
					h := r.Touch[tag]
					h.Total++
					if lost {
						h.Lost++
						note("loss."+tag, m.Tick)
					}
					if valid && first >= issued && contact.Flight == flight {
						p := &m.Players[e.Actor]
						rel := contact.V.Sub(p.V)
						add := func(test bool, count, miss *int) {
							if test {
								*count++
								if lost {
									*miss++
								}
							}
						}
						add(at.Sub(launch).Len() < 8, &h.Near, &h.NearLost)
						add(rel.Len() > 16, &h.Hard, &h.HardLost)
						add(p.V.Dot(contact.V.Unit()) < -1.5, &h.Closing, &h.ClosingLost)
						add(p.Facing.Dot(contact.V.Unit()) > .4, &h.Back, &h.BackLost)
						add(at.Sub(p.P).Len() > .7, &h.Wide, &h.WideLost)
						add(contact.VZ < -5, &h.Drop, &h.DropLost)
						add(first-issued <= 2, &h.ShortSight, &h.ShortSightLost)
						add(first-issued <= 5, &h.Early, &h.EarlyLost)
						if lost && rel.Len() > 16 && tag == "pass.target" {
							note("hard", issued)
						}
					}
				}
				if valid && e.Kind == "receive" && s == lastSide {
					if press.active(m) {
						press.n++
						if press.n == 1 {
							press.first = e.Actor
						}
						if press.n >= 2 && !press.third && e.Actor != press.actor && e.Actor != press.first {
							press.third = true
							r.Third++
						}
					}
					if !press.active(m) && m.Ball.Owner == e.Actor && !m.Players[e.Actor].keeper() && x < 2*Length/3 && m.chaseBall(1-s, at).arrival < .7 {
						press = possessionWindow{tick: m.Tick, side: s, x: x, actor: e.Actor, first: -1}
						r.Press++
					}
				}
				if e.OneTouch {
					r.OneTouch++
				}
				origin = e.Kind
				if e.Kind == "receive" {
					origin = e.Flight
				}
				if e.Kind == "intercept" && x >= 2*Length/3 && (regain.tick == 0 || m.Tick-regain.tick > 5*Hz) {
					r.High++
					highShot = 0
					regain = chain{side: s, tick: m.Tick, spilled: loose.tick > 0 && m.Tick-loose.tick <= 2*Hz}
					if regain.spilled {
						r.HighAfterSpill++
					}
					if m.laneCover(1-s, at) < .3 {
						r.HighOpen++
					}
					note("intercept", m.Tick)
				}
				issued = -1000
			case "shot":
				press.tick = 0
				near := math.Hypot(Length-x, at.Y-Width/2) < 8
				r.Shots++
				if near {
					r.Near++
					tag := origin
					if e.Restart != "" {
						tag = e.Restart
					}
					r.Cause[tag]++
				}
				if loose.tick > 0 && !loose.shot && m.Tick-loose.tick <= 2*Hz {
					loose.shot = true
					r.SpillShot++
					if near {
						r.SpillNear++
						note("spillShot", loose.tick)
					}
				}
				highShot = 0
				if regain.tick > 0 && regain.side == s && !regain.shot && m.Tick-regain.tick <= 5*Hz {
					regain.shot = true
					highShot = m.Tick
					r.HighShots++
					if m.laneCover(1-s, at) >= .3 {
						r.HighCovered++
					}
					if m.Tick-regain.tick <= Hz {
						r.Quick++
					}
					if near {
						r.HighNear++
						if m.Tick-regain.tick <= Hz {
							r.QuickNear++
							note("quick", regain.tick)
						}
						note("high", regain.tick)
					}
				}
				issued = -1000
			case "goal":
				if highShot > 0 && regain.side == s && m.Tick-highShot <= 2*Hz {
					r.HighGoals++
					note("highGoal", regain.tick)
				}
				regain, loose = chain{}, chain{}
				highShot = 0
			}
		}
		if press.active(m) && !press.gain && press.n >= 2 && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == press.side && m.attacking(press.side, m.Ball.P.X) >= press.x+5 {
			r.Exit++
			press.gain = true
		}
	}
	for _, a := range m.Teams {
		r.Pass += a.Stats.Passes
		r.Won += a.Stats.Completed
	}
	r.Goals = m.Score[0] + m.Score[1]
	if m.Stage != Finished || r.Shots != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots {
		panic("stride audit")
	}
	return r
}
func TestStrideCensus(t *testing.T) {
	d := studyDir(t)
	specs := lockedStudy(t)
	count := 1
	if os.Getenv("LSL_CONFIRM") == "1" {
		count = 3
	}
	extra := os.Getenv("LSL_NEW_SEEDS") == "1"
	if extra {
		specs = nil
		for _, g := range []int{0, 1} {
			for seed := 187201; seed < 187233; seed++ {
				for s := range 2 {
					a := labSpec(seed, s)
					if g == 1 {
						a = relaySpec(seed, s, 4, 2)
					}
					specs = append(specs, a)
				}
			}
		}
		count = 1
	}
	rows := make([]strideRecord, len(specs)*count)
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := worker; k < len(rows); k += 4 {
				n := k % len(specs)
				seed := k / len(specs)
				spec := specs[n]
				spec.Seed ^= int64(894740113 * seed)
				m, err := studyMatch(spec)
				if err != nil {
					t.Error(err)
					return
				}
				rows[k] = senseTouches(m, n+1, seed)
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, d, fmt.Sprintf("census%d.json", count), rows)
	}
}
