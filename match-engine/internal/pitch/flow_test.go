package pitch

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Measurements are observations of TickOnce, never decision inputs. Capture
// one row per fixture so aggregate counts can be compared on identical inputs.
type flow struct {
	Pairs, RepeatThree, RepeatFour, StaticThree, StaticFour, MaxPair                                                   int
	Immediate, CutOut, FastExchange, Completed, Pressured, Blocked, ToRaisedLine, SteppedOff, BeatenStep               int
	FreeThrow, FreeOpen, FreeKeeper, FreeOpponent, FreeIntended, FreeHeadFromHead, FreeFromCross                       int
	OpenBeyond, BreakAway, LaidToTarget, KeeperGoalKick, DeadThrowReceived                                             int
	SnapBack, CallsWithPass, ToBox, TrapPassBeyond, ShortThrow                                                         int
	Passes, Open, Ground, Chips, Cross, DeadLoft, KeeperLoft, Throws, GoalKicks                                        int
	Receives, Enter, Beyond, BeyondMetre, Offside, AttemptRun, FinishRun, ChasedBack                                   int
	Intercepts, HighWins, Headers, HeadShot, HeadLayoff, LayoffToFeet, HeadClear, HeaderChains, Glance, FreeHead, Drop int
	MarkChanges, Swaps, StepCalls, TrapOffside, DuplicateMarks, Shot, Goals                                            int
	Deep, Direct, Held, Longest                                                                                        int
}

func readFlow(g Spec) (flow, error) {
	var row flow
	m, err := studyMatch(g)
	if err != nil {
		return row, err
	}
	var limit float64
	var run, late, stepping bool
	var taker = -1
	var target = -1
	var assigned, previous, changed [36]int
	lastCarrier := -1
	var oldStep [2]int
	var held, owner int
	var origin string
	var strike, change, straight int
	var under bool
	var headed = -1
	for m.Stage != Finished {
		begin := len(m.Events)
		m.TickOnce()
		if m.Ball.Owner >= 0 && m.Restart == nil && m.Stage != Interval {
			if owner == m.Ball.Owner {
				held++
			} else {
				held = 1
				row.Held++
			}
			owner = m.Ball.Owner
			row.Longest = max(row.Longest, held)
		} else {
			owner = -1
		}
		if m.Ball.Owner != lastCarrier || m.Restart != nil {
			assigned, previous, changed = [36]int{}, [36]int{}, [36]int{}
			lastCarrier = m.Ball.Owner
		}
		if m.Tick%4 == 0 && m.Ball.Owner >= 0 && m.Restart == nil && m.Stage != Interval {
			defending := 1 - m.Players[m.Ball.Owner].Side
			tm := &m.Teams[defending]
			if tm.StepUntil > m.Tick && tm.StepUntil != oldStep[defending] {
				row.StepCalls++
			}
			oldStep[defending] = tm.StepUntil
			var markers [36]int
			for _, j := range tm.Slots {
				if j < 0 {
					continue
				}
				a := m.Players[j].Mark
				if a == 0 {
					continue
				}
				if markers[a-1] > 0 {
					row.DuplicateMarks++
				}
				if assigned[a-1] > 0 && assigned[a-1] != j+1 {
					row.Swaps++
					if previous[a-1] == j+1 && m.Tick-changed[a-1] <= 12 {
						row.SnapBack++
					}
					previous[a-1], changed[a-1] = assigned[a-1], m.Tick
				}
				if assigned[a-1] == 0 {
					previous[a-1] = 0
					row.MarkChanges++
				}
				markers[a-1] = j + 1
			}
			assigned = markers
		}
		if run && m.Ball.Owner < 0 && target >= 0 && !late && m.Tick-m.Ball.Launched >= 4 && m.Tick-m.Ball.Launched <= 8 {
			p := m.Players[target]
			if (p.Target.X-p.P.X)*m.SideSign(p.Side) < -1 && p.V.X*m.SideSign(p.Side) > 1 {
				row.ChasedBack++
				late = true
			}
		}
		for _, e := range m.Events[begin:] {
			switch e.Kind {
			case "pass", "chip", "cross":
				row.Passes++
				strike = m.Tick
				_, gap := m.nearest(1-e.Side, m.Ball.P, -1, false)
				under = gap < 2.5
				if under {
					row.Pressured++
				}
				if m.Tick-change < Hz && change > 0 && e.Restart == "" {
					row.FastExchange++
				}
				straight = -1
				if e.Restart == "" && m.Teams[1-e.Side].StepUntil >= m.Tick {
					if m.attacking(e.Side, m.Players[e.Other].P.X) > m.lineAt(e.Side)-5 {
						straight = e.Other
						row.ToRaisedLine++
					}
				}
				origin = e.Restart
				if e.Restart == "throw" && m.Ball.V.Len() < 11 {
					row.ShortThrow++
				}
				if e.Restart == "goal_kick" {
					row.KeeperGoalKick++
				}
				if e.Kind == "pass" {
					row.Ground++
				} else {
					if e.Kind == "chip" {
						row.Chips++
					} else {
						row.Cross++
					}
					if e.Restart != "" {
						row.DeadLoft++
					}
					if m.Players[e.Actor].keeper() {
						row.KeeperLoft++
					}
				}
				target, taker = e.Other, e.Actor
				limit = m.lineAt(e.Side)
				stepping = m.Teams[1-e.Side].StepUntil >= m.Tick
				if stepping {
					row.CallsWithPass++
				}
				if e.Restart == "" && m.attacking(e.Side, m.Players[e.Other].P.X) > Length-12 && math.Abs(m.Players[e.Other].P.Y-Width/2) < 10 {
					row.ToBox++
				}
				runner := m.Players[e.Other]
				run, late = false, false
				if e.Restart == "" {
					row.Open++
					if m.attacking(e.Side, e.Spot[0]) < Length/3 {
						row.Deep++
					}
					if m.attacking(e.Side, runner.P.X)-m.attacking(e.Side, e.Spot[0]) > 10 {
						row.Direct++
					}
					run = runner.V.X*m.SideSign(e.Side) > 1 && m.attacking(e.Side, runner.P.X) > limit-5 && m.attacking(e.Side, runner.P.X) <= limit+.18
					if run {
						row.AttemptRun++
					}
				}
			case "receive":
				row.Receives++
				if origin == "throw" && e.Actor == target && e.Other == taker {
					row.DeadThrowReceived++
				}
				if e.Flight == "head" && e.Actor == headed {
					row.LaidToTarget++
				}
				if m.attacking(e.Side, e.Spot[0]) > Length*2/3 {
					row.Enter++
				}
				if e.Actor == target && e.Other == taker && (e.Flight == "pass" || e.Flight == "chip" || e.Flight == "cross") {
					x := m.attacking(e.Side, e.Spot[0])
					if x > limit {
						row.Beyond++
					}
					if x > limit+1 {
						row.BeyondMetre++
						if origin == "" {
							row.OpenBeyond++
							if x > Length-16 && math.Abs(e.Spot[1]-Width/2) < 9 {
								row.BreakAway++
							}
							if stepping {
								row.TrapPassBeyond++
								if e.Actor == straight {
									row.BeatenStep++
								}
							}
						}
					}
					if run {
						row.FinishRun++
					}
				}
				if e.Flight == "head" && e.Other >= 0 && m.Players[e.Other].Side == e.Side {
					row.LayoffToFeet++
				}
				if e.Flight == "cross" || e.Flight == "chip" {
					row.Drop++
				}
				run = false
			case "offside":
				row.Offside++
				if e.Actor == straight && e.Other == taker {
					row.SteppedOff++
				}
				if stepping && e.Other == taker {
					row.TrapOffside++
				}
				run = false
			case "tackle", "intercept":
				row.Intercepts++
				if e.Kind == "intercept" && (e.Flight == "pass" || e.Flight == "chip" || e.Flight == "cross") {
					row.CutOut++
					if m.Tick-strike <= 7 {
						row.Immediate++
						if under {
							row.Blocked++
						}
					}
				}
				change = m.Tick
				if m.attacking(e.Side, e.Spot[0]) > Length*2/3 {
					row.HighWins++
				}
				run = false
			case "header":
				row.Headers++
				headed = -1
				if m.Ball.Flight == "head" && m.Ball.Last == e.Actor {
					headed = m.Ball.Intended
				}
				if e.Flight == "head" {
					row.HeaderChains++
				}
				if _, gap := m.nearest(1-e.Side, m.Players[e.Actor].P, -1, true); gap > 4 {
					row.FreeHead++
					if origin == "throw" {
						row.FreeThrow++
					}
					if origin == "" {
						row.FreeOpen++
					}
					if e.Flight == "head" {
						row.FreeHeadFromHead++
					}
					if e.Flight == "cross" {
						row.FreeFromCross++
					}
					if e.Other >= 0 && m.Players[e.Other].Slot == 0 {
						row.FreeKeeper++
					}
					if e.Other >= 0 && m.Players[e.Other].Side != e.Side {
						row.FreeOpponent++
					}
					if e.Actor == target && e.Other == taker {
						row.FreeIntended++
					}
				}
				if m.Ball.Flight == "head" && m.Ball.Last == e.Actor {
					if m.Ball.Intended >= 0 {
						row.HeadLayoff++
					} else {
						row.HeadClear++
					}
				} else if e.Seq < len(m.Events) && m.Events[e.Seq].Kind == "shot" {
					row.HeadShot++
				}
				run = false
			case "deflection":
				row.Glance++
				run = false
			case "throw":
				row.Throws++
				run = false
			case "goal_kick":
				row.GoalKicks++
				run = false
			case "shot":
				row.Shot++
				run = false
			case "goal":
				row.Goals++
				run = false
			}
		}
	}
	// Count uninterrupted A-B-A-B exchanges only once per length.
	// Include both safe recycling and genuinely unproductive repetition.
	// Compare the first and last ball positions in the same direction.
	var firstPoint Vec
	var firstTime, lastFrom, lastTo, streak int
	for _, e := range m.Events {
		switch e.Kind {
		case "pass", "chip", "cross", "dribble", "added":
			if e.Restart != "" {
				streak = 0
			}
			continue
		case "receive":
			if e.Flight != "pass" && e.Flight != "chip" && e.Flight != "cross" || e.Actor == e.Other {
				streak = 0
				continue
			}
			if streak == 0 || e.Actor != lastFrom || e.Other != lastTo {
				firstTime = e.Tick
				firstPoint = Vec{e.Spot[0], e.Spot[1]}
				streak = 0
			}
			lastFrom, lastTo = e.Other, e.Actor
			streak++
			row.MaxPair = max(row.MaxPair, streak)
			stationary := Vec{e.Spot[0], e.Spot[1]}.Sub(firstPoint).Len() <= 3 && e.Tick-firstTime <= 8*Hz
			switch streak {
			case 2:
				row.Pairs++
			case 3:
				row.RepeatThree++
				if stationary {
					row.StaticThree++
				}
			case 4:
				row.RepeatFour++
				if stationary {
					row.StaticFour++
				}
			}
		default:
			streak = 0
		}
	}
	row.Completed = m.Teams[0].Stats.Completed + m.Teams[1].Stats.Completed
	return row, nil
}
func TestSpaceFlow(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	jobs := make(chan int)
	var wg sync.WaitGroup
	rows := make([]flow, len(games))
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range jobs {
				v, e := readFlow(games[k])
				if e != nil || v.DuplicateMarks > 0 {
					t.Errorf("fixture %d duplicated marking assignments %d, %v", k+1, v.DuplicateMarks, e)
				}
				rows[k] = v
			}
		}()
	}
	for k := range games {
		jobs <- k
	}
	close(jobs)
	wg.Wait()
	data, e := json.Marshal(rows)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "flow.json"), data, 0600); e != nil {
		t.Fatal(e)
	}
}
