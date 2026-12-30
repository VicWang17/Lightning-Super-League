package pitch

import (
	"encoding/json"
	"math"
	"sync"
	"testing"
)

// Keep playing after the first interception to see whether the recovering
// side wins the next ball in five seconds and shoots within fifteen.
// Select on the current touch,
// never on a subsequent shot, and keep both teams in the observation.
type strideCounter struct {
	Game, Tick                                                          int
	Phase                                                               string
	Secure, WinBack, ForwardShot, ForwardNear, ReverseShot, ReverseNear int
	EarlyShot, EarlyNear, Kept, Outlets, TwoOutlets, Unpressed          int
}

func bothWays(m *Match, feet shadowFeet, game int, phase string) strideCounter {
	r := strideCounter{Game: game, Tick: m.Tick, Phase: phase}
	z := *m
	z.Events = m.Events[max(0, len(m.Events)-32):]
	data, err := z.Save()
	if err != nil {
		panic(err)
	}
	var branch Match
	if err := json.Unmarshal(data, &branch); err != nil {
		panic(err)
	}
	feet.apply(&branch)
	side := m.Players[m.Ball.Last].Side
	for branch.Tick-r.Tick < 15*Hz && branch.Stage != Finished && branch.Restart == nil {
		age := branch.Tick - r.Tick
		if i := branch.Ball.Owner; i >= 0 && age <= 5*Hz {
			if branch.Players[i].Side == side {
				r.Secure = 1
				if age == Hz && branch.chaseBall(1-side, branch.Ball.P).arrival > .5 {
					r.Unpressed = 1
				}
				if age == 5*Hz {
					r.Kept = 1
				}
			} else {
				r.WinBack = 1
			}
		}
		n := len(branch.Events)
		branch.TickOnce()
		for _, e := range branch.Events[n:] {
			if e.Side == side && age < 5*Hz && e.Kind == "receive" && (e.Flight == "pass" || e.Flight == "chip" || e.Flight == "cross") {
				r.Outlets++
				if r.Outlets >= 2 {
					r.TwoOutlets = 1
				}
			}
			if e.Kind != "shot" {
				continue
			}
			near := math.Hypot(Length-branch.attacking(e.Side, e.Spot[0]), e.Spot[1]-Width/2) < 8
			if e.Side == side {
				if age < 5*Hz {
					r.EarlyShot = 1
					if near {
						r.EarlyNear = 1
					}
				}
				r.ForwardShot = 1
				if near {
					r.ForwardNear = 1
				}
			} else {
				r.ReverseShot = 1
				if near {
					r.ReverseNear = 1
				}
			}
			return r
		}
	}
	return r
}

func TestStrideCounters(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	rows := make([][]strideCounter, len(specs))
	var wg sync.WaitGroup
	for job := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for game := job; game < len(specs); game += 4 {
				m, err := NewReplay(specs[game], "pitch/16")
				if err != nil {
					t.Error(err)
					return
				}
				var feet shadowFeet
				wait := map[string]int{}
				for m.Stage != Finished && m.Tick < 100000 {
					n := len(m.Events)
					m.TickOnce()
					feet.observe(m)
					b := &m.Ball
					if m.Restart != nil || b.Last < 0 || m.PeriodTick+15*Hz >= Half || m.Stage != First && m.Stage != Second {
						continue
					}
					s := m.Players[b.Last].Side
					if m.attacking(s, b.P.X) < Length-30 {
						continue
					}
					phase := ""
					if b.Gather != nil && b.Launched == m.Tick && b.Gather.From >= 0 && m.Players[b.Gather.From].Side != s {
						phase = "collect"
						if b.Gather.Flight == "push" {
							phase = "push"
						}
					} else if b.Owner == b.Last && len(m.Events) > n {
						e := m.Events[len(m.Events)-1]
						if e.Actor == b.Owner && (e.Kind == "intercept" || e.Kind == "tackle") {
							phase = e.Kind
						}
					}
					if phase == "" || m.Tick < wait[phase] {
						continue
					}
					wait[phase] = m.Tick + 35*Hz
					rows[game] = append(rows[game], bothWays(m, feet, game+1, phase))
				}
				if m.Stage != Finished {
					t.Error("incomplete match", game)
				}
			}
		}()
	}
	wg.Wait()
	var all []strideCounter
	for _, group := range rows {
		all = append(all, group...)
	}
	if !t.Failed() {
		t.Log(len(all), "two-sided windows")
		writeLineRows(t, dir, "counters.json", all)
	}
}
