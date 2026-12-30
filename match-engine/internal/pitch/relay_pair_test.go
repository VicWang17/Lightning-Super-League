package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
)

type sequence struct {
	Kind                                   string
	Seed, Side, W, C, Actor, Tick, Support int
	Trouble                                bool
	Old, New                               continuationResult
}
type continuationResult struct {
	Cancel, Instant, Repeat, Changed, Via, Third, Substitute, Return, Switch, Advance, Box, Lost, Shot, Near, Goal bool
	End                                                                                                            string
	Seconds, Gain                                                                                                  float64
}

func traceRelay(raw []byte, version string, clip bool) (continuationResult, any) {
	var m Match
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(err)
	}
	m.Version = version
	b := &m.Ball
	start, owner, via, from := m.Tick, b.Owner, b.Intended, b.Last
	s := m.Players[from].Side
	origin := m.attacking(s, b.P.X)
	y := b.P.Y - Width/2
	first := -1
	if b.Check != nil {
		first = b.Check.Third
	}
	var frames []Frame
	n := len(m.Events)
	replacement := -1
	var end continuationResult
	end.End = "time"
	cancel, passer, target := -1, from, via
	for k := 0; k <= 5*Hz; k++ {
		if clip {
			frames = append(frames, m.Frame())
		}
		if m.Stage == Finished || k == 5*Hz || !clip && end.End != "time" {
			break
		}
		prev, old, plan := len(m.Events), b.Owner, b.Plan
		m.TickOnce()
		if end.End != "time" {
			continue
		}
		end.Seconds = float64(m.Tick-start) * Step
		if first >= 0 && !end.Via && b.Check != nil && b.Check.Via == via && b.Check.Third != first {
			end.Changed = true
			replacement = b.Check.Third
		}
		if plan != nil && plan.Turning && b.Plan == nil && owner >= 0 && b.Owner == owner && old == owner {
			end.Cancel = true
			cancel = m.Tick
		}
		if cancel > 0 && b.Plan != nil && b.Plan.Turning && b.Owner == owner {
			end.Repeat = true
		}
		for _, e := range m.Events[prev:] {
			switch e.Kind {
			case "goal", "half", "end", "throw", "corner", "offside", "goal_kick", "foul":
				end.Goal = e.Kind == "goal" && e.Side == s
				end.End = e.Kind
			case "receive", "tackle", "intercept", "save", "deflection", "miscontrol", "header", "block", "pass", "cross", "chip", "shot":
				if e.Side != s {
					end.Lost = !end.Shot
					end.End = e.Kind
					break
				}
				if end.Shot {
					end.End = "second"
					break
				}
				switch e.Kind {
				case "shot":
					end.Shot = true
					end.Near = math.Hypot(m.ownEnd(1-s)-e.Spot[0], e.Spot[1]-Width/2) < 8
					end.Instant = cancel > 0 && e.Actor == owner && m.Tick-cancel <= 2
				case "receive":
					if e.Actor == target && e.Other == passer {
						if passer == from && target == via {
							end.Via = true
						}
						if end.Via && passer == via {
							if target != from {
								end.Third = true
								if first >= 0 && target == replacement && end.Changed {
									end.Substitute = true
								}
							} else {
								end.Return = true
							}
						}
						if changedFlank(y, e.Spot[1]-Width/2) {
							end.Switch = true
						}
					}
					target = -1
				case "pass", "chip", "cross":
					passer, target = e.Actor, e.Other
				}
			}
			if end.End != "time" {
				break
			}
		}
		if old != b.Owner {
			cancel = -1
		}
		if end.End == "time" && b.Owner >= 0 && m.Players[b.Owner].Side == s {
			dx := m.attacking(s, b.P.X) - origin
			end.Gain = max(end.Gain, dx)
			end.Advance = end.Gain >= 5
			end.Box = end.Box || m.inArea(1-s, b.P)
		}
	}
	if !clip {
		return end, nil
	}
	return end, map[string]any{"frames": frames, "tick": start, "events": m.Events[n:], "info": m.Info()}
}

// Sampling decisions use the baseline state only. The two sides receive
// the same random state, ball, running orders, and recent observations.
func TestRelayPairs(t *testing.T) {
	dir := studyDir(t)
	var all [][]sequence
	var jobs []relayRecord
	locked := os.Getenv("LSL_EXTRA") != "1"
	var specs []Spec
	if locked {
		for k, g := range lockedStudy(t) {
			jobs = append(jobs, relayRecord{Seed: k + 1, Side: k % 2})
			specs = append(specs, g)
		}
	} else {
		for seed := 941031; seed < 941063; seed++ {
			for s := range 2 {
				for _, w := range []int{2, 4} {
					jobs = append(jobs, relayRecord{Width: w, Compact: 2, Seed: seed, Side: s})
					specs = append(specs, relaySpec(seed, s, w, 2))
				}
			}
		}
	}
	all = make([][]sequence, len(jobs))
	var wg sync.WaitGroup
	var mu sync.Mutex
	saved := map[string]int{}
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := worker; k < len(jobs); k += 4 {
				j := jobs[k]
				m, err := NewReplay(specs[k], "pitch/14")
				if err != nil {
					t.Error(err)
					return
				}
				next := map[string]int{}
				relayMeasure(m, &j, func(m *Match, kind string, own int) {
					if m.Tick < next[kind] || m.Restart != nil || m.PeriodTick > Half-5*Hz || m.Ball.Last < 0 {
						return
					}
					next[kind] = m.Tick + 35*Hz
					z := *m
					z.Events = m.Events[max(0, len(m.Events)-20):]
					raw, err := z.Save()
					if err != nil {
						panic(err)
					}
					s := m.Players[m.Ball.Last].Side
					ob := sequence{Kind: kind, Seed: j.Seed, Side: j.Side, W: j.Width, C: j.Compact, Actor: own, Tick: m.Tick, Support: centralCover(m, 1-s, m.Ball.P)}
					ob.Trouble = m.chaseBall(1-s, m.Ball.P).arrival < .55
					ob.Old, _ = traceRelay(raw, "pitch/14", false)
					ob.New, _ = traceRelay(raw, Version, false)
					all[k] = append(all[k], ob)
					if os.Getenv("LSL_CLIPS") != "1" {
						return
					}
					a, b := ob.Old, ob.New
					key := ""
					switch {
					case kind == "turn" && a.Instant && !b.Instant:
						key = "plant"
					case kind == "turn" && a.Repeat && !b.Repeat:
						key = "again"
					case kind == "check" && b.Substitute && !a.Third:
						key = "third"
					case kind == "loss" && a.Shot && !b.Shot && b.Lost:
						key = "recover"
					case kind == "switch" && !a.Advance && b.Advance && b.Via:
						key = "switch"
					case kind == "flank" && a.Lost && b.Advance && !b.Lost:
						key = "escape"
					case kind == "loss" && !a.Shot && b.Near:
						key = "risk"
					}
					if key == "" {
						return
					}
					mu.Lock()
					defer mu.Unlock()
					if ix, ok := saved[key]; ok && ix <= k {
						return
					}
					saved[key] = k
					for _, v := range []string{"pitch/14", Version} {
						result, movie := traceRelay(raw, v, true)
						if v == "pitch/14" && result != a || v == Version && result != b {
							panic("divergent frames")
						}
						writeLineRows(t, dir, fmt.Sprintf("%s%s.json", key, v[6:]), movie)
					}
					writeLineRows(t, dir, key+"-sample.json", ob)
				})
			}
		}()
	}
	wg.Wait()
	var out []sequence
	for _, r := range all {
		out = append(out, r...)
	}
	if !t.Failed() {
		writeLineRows(t, dir, "pairs.json", out)
		t.Log(len(out), "pairs")
	}
}
