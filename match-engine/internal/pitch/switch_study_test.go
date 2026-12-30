package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Observe actual pass chains. No use of internal option scores, planned
// targets or decision flags. A->B->C requires two completed passes.
type routeAudit struct {
	Label                                                                                      string
	Seed, Mirror, Side                                                                         int
	Passes, Complete, Shots, Goals, Against, HighRegains                                       int
	WideBall, FreeFar, TriedFar, Switched, SwitchFree, SwitchThird, CrossedTwo, CrossedTwoFree int
	Chains, GiveBack, Third, FastThird, PressedThird, ExitThird, PressedLoss, Pressed          int
	Planned, RegainForward, RegainShot, Central, FinalWide, CentralShot, WideShot              int
	Instant, Static, Repeats                                                                   int
}
type leg struct {
	from, to, tick, side int
	start                Vec
	far, open            bool
}

func auditRoutes(g Spec, label string, seed, mirror int, trial string) ([2]routeAudit, error) {
	var rows [2]routeAudit
	m, err := studyMatch(g)
	if err != nil {
		return rows, err
	}
	for s := range 2 {
		rows[s] = routeAudit{Label: label, Seed: seed, Mirror: mirror, Side: s}
	}
	var current, previous leg
	current.from, previous.from = -1, -1
	var pressured bool
	last, streak := 0, 0
	var origin Vec
	first := 0
	regain, regainAt, lastEntry := -1, 0, -1
	sent := false
	for m.Stage != Finished {
		start := len(m.Events)
		m.TickOnce()
		if m.Tick > 100000 {
			return rows, fmt.Errorf("stalled")
		}
		for _, e := range m.Events[start:] {
			pos := Vec{e.Spot[0], e.Spot[1]}
			// Track the first pass and first shot after a high regain.
			// A dead ball or any touch by the opposition ends the chain.
			if m.Tick-regainAt > 8*Hz || e.Restart != "" || e.Side >= 0 && e.Side != regain || m.Restart != nil {
				regain = -1
			}
			if e.Restart != "" || e.Side >= 0 && lastEntry >= 0 && lastEntry/2 != e.Side || m.Restart != nil {
				lastEntry = -1
			}
			switch e.Kind {
			case "pass", "chip", "cross":
				row := &rows[e.Side]
				if regain == e.Side && !sent {
					sent = true
					if m.Ball.V.X*m.SideSign(e.Side) > 0 {
						row.RegainForward++
					}
				}
				if e.Restart != "" {
					previous.from = -1
					streak = 0
				}
				current = leg{from: e.Actor, to: e.Other, tick: m.Tick, side: e.Side, start: pos}
				if e.Restart != "" || math.Abs(pos.Y-Width/2) < 7 {
					continue
				}
				row.WideBall++
				limit := m.lineAt(e.Side)
				for k, j := range m.Teams[e.Side].Slots {
					if k == 0 || j < 0 || j == e.Actor {
						continue
					}
					p := m.Players[j]
					if (p.P.Y-Width/2)*math.Copysign(1, pos.Y-Width/2) > -7 {
						continue
					}
					if j == e.Other {
						current.far = true
						row.TriedFar++
					}
					_, gap := m.nearest(1-e.Side, p.P, -1, true)
					x := m.attacking(e.Side, p.P.X)
					if gap > 4 && x >= m.attacking(e.Side, pos.X)-8 && x <= limit+.18 && p.Busy <= m.Tick {
						current.open = true
					}
				}
				if current.open {
					row.FreeFar++
				}
			case "receive":
				if current.from < 0 || current.from != e.Other || current.to != e.Actor || e.Side != current.side {
					current.from, previous.from = -1, -1
					streak = 0
					continue
				}
				row := &rows[e.Side]
				_, gap := m.nearest(1-e.Side, pos, -1, true)
				if m.attacking(e.Side, pos.X) > Length*2/3 {
					lastEntry = 2 * e.Side
					if math.Abs(pos.Y-Width/2) < 7 {
						row.Central++
					} else {
						row.FinalWide++
						lastEntry++
					}
				} else {
					lastEntry = -1
				}
				if trial != "" && e.Side == mirror && m.Ball.Owner == e.Actor && e.Flight == "pass" && planOutlet(m, e.Other, e.Actor, trial) {
					row.Planned++
				}
				if current.far {
					row.Switched++
					if gap >= 3 {
						row.SwitchFree++
					}
					if m.attacking(e.Side, pos.X) > Length*2/3 {
						row.SwitchThird++
					}
				}
				if previous.from >= 0 && previous.to == current.from && current.tick-last <= 2*Hz {
					row.Chains++
					if current.tick == last {
						row.Instant++
					}
					if previous.from == current.to {
						row.GiveBack++
					} else {
						row.Third++
						if current.tick-last <= Hz {
							row.FastThird++
						}
						if pressured {
							row.PressedThird++
							if gap >= 3 && m.attacking(e.Side, pos.X) > m.attacking(e.Side, previous.start.X)+3 {
								row.ExitThird++
							}
						}
						if (previous.start.Y-Width/2)*(pos.Y-Width/2) < 0 && math.Abs(pos.Y-Width/2) >= 7 && math.Abs(previous.start.Y-Width/2) >= 7 {
							row.CrossedTwo++
							if gap >= 3 {
								row.CrossedTwoFree++
							}
						}
					}
				}
				if streak == 0 || previous.from != current.to || previous.to != current.from {
					first = m.Tick
					origin = pos
					streak = 0
				}
				streak++
				if streak == 3 {
					row.Repeats++
					if m.Tick-first <= 8*Hz && pos.Sub(origin).Len() <= 3 {
						row.Static++
					}
				}
				previous, current = current, leg{from: -1}
				last = m.Tick
				pressured = gap <= 2.7
				if pressured {
					row.Pressed++
				}
			case "tackle", "intercept":
				if m.attacking(e.Side, pos.X) > Length*2/3 {
					rows[e.Side].HighRegains++
					regain, regainAt, sent = e.Side, m.Tick, false
				}
				if previous.from >= 0 && previous.side != e.Side && pressured && m.Tick-last <= 2*Hz {
					rows[previous.side].PressedLoss++
				}
				current.from, previous.from = -1, -1
				streak = 0
			case "shot":
				if regain == e.Side {
					rows[e.Side].RegainShot++
				}
				if lastEntry == 2*e.Side {
					rows[e.Side].CentralShot++
				}
				if lastEntry == 2*e.Side+1 {
					rows[e.Side].WideShot++
				}
				current.from, previous.from = -1, -1
				streak = 0
				regain, lastEntry = -1, -1
			case "dribble", "added", "bounce":
			default:
				regain, lastEntry = -1, -1
				current.from, previous.from = -1, -1
				streak = 0
			}
		}
	}
	for s := range 2 {
		r := &rows[s]
		a := m.Teams[s].Stats
		r.Passes, r.Complete, r.Shots, r.Goals, r.Against = a.Passes, a.Completed, a.Shots, m.Score[s], m.Score[1-s]
		if r.Third+r.GiveBack != r.Chains || r.ExitThird > r.PressedThird || r.SwitchFree > r.Switched || r.Switched > r.TriedFar || r.RegainShot > r.HighRegains || r.CentralShot+r.WideShot > r.Shots {
			return rows, fmt.Errorf("event attribution error: %+v", *r)
		}
	}
	return rows, nil
}

func TestRouteAudit(t *testing.T) {
	dir := studyDir(t)
	names, presets := studyPresets()
	var jobs []studyJob
	full := os.Getenv("LSL_CONFIRM") == "1"
	first, n := 161001, 8
	if full {
		first, n = 159301, 64
	}
	for _, rival := range []int{0, 1} {
		for k := range 3 {
			a := presets[6]
			a[compact] = k
			for seed := first; seed < first+n; seed++ {
				for s := range 2 {
					g := labSpec(seed, s)
					teamAt(&g, s).Tactics = setupLab(a)
					teamAt(&g, 1-s).Tactics = setupLab(presets[rival])
					jobs = append(jobs, studyJob{fmt.Sprintf("all.%d-%s", k, names[rival]), seed, s, g})
				}
			}
		}
	}
	for _, idx := range []int{2, 5} {
		for seed := first; seed < first+n; seed++ {
			for s := range 2 {
				g := labSpec(seed, s)
				teamAt(&g, s).Tactics = setupLab(presets[idx])
				teamAt(&g, 1-s).Tactics = setupLab(presets[1])
				jobs = append(jobs, studyJob{names[idx] + "-press", seed, s, g})
			}
		}
	}
	if full {
		for i, g := range lockedStudy(t) {
			jobs = append(jobs, studyJob{"locked", i + 1, 0, g})
		}
	}
	runRouteAudit(t, dir, jobs, "routes", nil)
}

func runRouteAudit(t *testing.T, dir string, jobs []studyJob, name string, trials map[string]string) {
	data := make([][2]routeAudit, len(jobs))
	var wg sync.WaitGroup
	queue := make(chan int)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				j := jobs[i]
				d, e := auditRoutes(j.spec, j.arm, j.pair, j.side, trials[j.arm])
				if e != nil {
					t.Error(e)
				}
				data[i] = d
			}
		}()
	}
	for i := range jobs {
		queue <- i
	}
	close(queue)
	wg.Wait()
	f, err := os.Create(filepath.Join(dir, name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for _, d := range data {
		for _, r := range d {
			if err = enc.Encode(r); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d games", len(jobs))
}
