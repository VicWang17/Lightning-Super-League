package pitch

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Observations only. Both versions use the same coordinates, event
// definitions and reference clock, without reading the AI's choices.
type boxAudit struct {
	KeeperGift, KeeperGiftLost, KeeperGiftGoal, KeeperGiftThrow, KeeperGiftKick, KeeperGiftShort, GiftRushed, GiftOpenKick, LostNoTime, LostSawPost, LostBusy, LostPlan, LostClear, LostLong, LostRushed, LostIntoKeeper int
	Screened, Long, Narrow, FirstScreened, FirstNarrow, FirstLong, FirstFacingAway, FirstUnderPressure                                                                                                                   int
	UnmarkedThrow, UnmarkedOpen, UnmarkedOwn, UnmarkedRival, UnmarkedDead, UnmarkedKeeper                                                                                                                                int
	BackArrived, BackShots, BackGoals, BackFirst, BackFirstGoals                                                                                                                                                         int
	Fixture, Shots, Goals, OnTarget, Possessions, ZoneEntries, TwoOptions                                                                                                                                                int
	Cuts, Arrived, CutShots, CutGoals, CutFirst, FirstTime, FirstGoals                                                                                                                                                   int
	Looks, Finish, LayOff, Lost, Tackled, Keeper, WithinSecond, Delayed                                                                                                                                                  int
	OpenAir, OpenAirShort, AirToTarget, HighToHead, Header, Unaddressed, OwnThird, NoPressure, Returned, Kept                                                                                                            int
	Celebrations, RestartTicks, LastWhistle, MaxRestart                                                                                                                                                                  int
	Examples                                                                                                                                                                                                             map[string]int
}

func observeBox(g Spec, id int) (boxAudit, error) {
	r := boxAudit{Fixture: id, Examples: map[string]int{}}
	m, err := studyMatch(g)
	if err != nil {
		return r, err
	}
	remember := func(k string, t int) {
		if r.Examples[k] == 0 {
			r.Examples[k] = t
		}
	}
	owner, run, look, zone := -1, 0, 0, false
	cut, target, from, received := -1, -1, -1, -1
	var cutX float64
	back, backShot, backFirst := false, false, false
	shotCut, firstKick, air, head := -1, -1, -1, -1
	ready, open, planned, free, waiting, intoKeeper := 0, 0, 0, 0, 0, 0
	gift, givenAt, giftShot, giftType := -1, 0, -1, ""
	lastScored := -1
	origin := ""
	for m.Stage != Finished {
		prior := m.Ball
		face := Vec{}
		if prior.Intended >= 0 {
			face = m.Players[prior.Intended].Facing
		}
		n := len(m.Events)
		m.TickOnce()
		if m.Tick > 100000 {
			return r, os.ErrDeadlineExceeded
		}
		if owner >= 0 && owner != m.Ball.Owner && look > 0 {
			result := "lost"
			for _, e := range m.Events[n:] {
				if e.Actor == owner {
					switch e.Kind {
					case "shot":
						result = "shot"
					case "pass", "chip", "cross":
						result = "pass"
					}
				}
				if e.Kind == "tackle" && e.Other == owner {
					r.Tackled++
					if m.Players[e.Actor].keeper() {
						r.Keeper++
					}
				}
			}
			r.Looks++
			if gift == owner {
				r.KeeperGift++
				if giftType == "throw" {
					r.KeeperGiftThrow++
				} else if giftType == "goal_kick" {
					r.KeeperGiftKick++
				} else {
					r.GiftOpenKick++
				}
				if m.Tick-givenAt < Hz {
					r.KeeperGiftShort++
				}
				if result == "lost" {
					r.KeeperGiftLost++
					remember("gift", look)
					if m.Tick-look < Hz/2 {
						r.GiftRushed++
					}
				}
				if result == "shot" {
					giftShot = owner
				}
			}
			switch result {
			case "lost":
				r.Lost++
				if ready == 0 {
					r.LostNoTime++
				}
				if open > 0 {
					r.LostSawPost++
				}
				if open >= 6 {
					r.LostClear++
					remember("hesitate", look)
				}
				if planned > 0 {
					r.LostPlan++
				}
				if free > 0 {
					r.LostLong++
				}
				if waiting > 0 {
					r.LostBusy++
				}
				if intoKeeper > 0 {
					r.LostIntoKeeper++
				}
				if m.Tick-look < Hz/2 {
					r.LostRushed++
				}
				remember("lost", look)
			case "shot":
				r.Finish++
				if m.Tick-look < Hz {
					r.WithinSecond++
					remember("early", look)
				}
			case "pass":
				r.LayOff++
			}
			if m.Tick-look >= Hz {
				r.Delayed++
			}
		}
		if owner != m.Ball.Owner {
			owner, run, look, zone = m.Ball.Owner, 0, 0, false
			gift = -1
			for _, e := range m.Events[n:] {
				if owner >= 0 && e.Actor == owner && e.Kind == "intercept" && e.Other >= 0 && m.Players[e.Other].keeper() {
					gift, givenAt, giftType = owner, prior.Launched, origin
				}
			}
			ready, open, planned, free, waiting, intoKeeper = 0, 0, 0, 0, 0, 0
			if owner >= 0 {
				r.Possessions++
			}
		}
		if owner >= 0 && m.Restart == nil && !m.Players[owner].keeper() {
			p := m.Players[owner]
			s := p.Side
			if through(m, owner) {
				if p.Busy > m.Tick {
					waiting++
				}
				if m.Ball.Plan != nil {
					planned++
				}
				if p.Busy <= m.Tick && m.Ball.Plan == nil && m.Tick-m.Ball.Launched >= 5 {
					ready++
					v := m.shootingView(s, m.Ball.P)
					if v.clear > .18 {
						open++
					}
					if v.distance > 9 {
						free++
					}
					if k := m.Teams[1-s].Slots[0]; k >= 0 && m.Players[k].P.Sub(m.Ball.P).Len() < 3.5 {
						intoKeeper++
					}
				}
				run++
				if run == 6 && look == 0 {
					look = m.Tick - 5
				}
			} else {
				run = 0
			}
			if !zone && m.attacking(s, p.P.X) >= Length-11 && math.Abs(p.P.Y-Width/2) > 5 {
				r.ZoneEntries++
				zone = true
				var ys []float64
				for k, j := range m.Teams[s].Slots {
					if k == 0 || j < 0 || j == owner || m.Players[j].Busy > m.Tick {
						continue
					}
					q := m.Players[j]
					if m.attacking(s, q.P.X) < Length-12 || math.Abs(q.P.Y-Width/2) > 6 || m.attacking(s, q.P.X) > m.lineAt(s)+.18 {
						continue
					}
					ys = append(ys, q.P.Y)
				}
				spread := false
				for _, y := range ys {
					for _, z := range ys {
						if math.Abs(y-z) > 3 {
							spread = true
						}
					}
				}
				if spread {
					r.TwoOptions++
				}
			}
		}
		if lastScored >= 0 && m.Restart == nil {
			if m.Stage == Interval || m.Stage == Finished || m.Tick-lastScored < 2*Hz {
				r.LastWhistle++
			} else {
				r.MaxRestart = max(r.MaxRestart, m.Tick-lastScored)
				r.RestartTicks += m.Tick - lastScored
			}
			lastScored = -1
		}
		for _, e := range m.Events[n:] {
			if e.Kind == "bounce" || e.Kind == "added" || e.Kind == "dribble" {
				continue
			}
			if head >= 0 {
				if e.Kind == "receive" || e.Kind == "header" || e.Kind == "intercept" || e.Kind == "save" {
					if e.Side == head {
						r.Kept++
					} else {
						r.Returned++
					}
				}
				head = -1
			}
			if air >= 0 {
				if e.Kind == "header" {
					r.HighToHead++
				}
				if e.Kind == "receive" && e.Actor == air {
					r.AirToTarget++
				}
				air = -1
			}
			if cut >= 0 {
				switch {
				case received < 0 && e.Kind == "receive" && e.Actor == target && e.Other == from:
					r.Arrived++
					back = cutX-m.attacking(e.Side, e.Spot[0]) >= 1
					if back {
						r.BackArrived++
						remember("backArrived", cut)
					}
					received = m.Tick
					remember("arrived", cut)
				case received >= 0 && e.Kind == "shot" && e.Actor == target && m.Tick-received <= 3*Hz:
					r.CutShots++
					shotCut = cut
					backShot, backFirst = back, back && received == m.Tick
					if backShot {
						r.BackShots++
						remember("backShot", cut)
					}
					if backFirst {
						r.BackFirst++
						remember("backDirect", cut)
					}
					remember("cut", cut)
					if received == m.Tick {
						r.CutFirst++
						remember("cutDirect", cut)
					}
					cut = -1
				default:
					if received < 0 && e.Kind == "intercept" {
						remember("cutBlocked", cut)
					}
					cut = -1
				}
			}
			if e.Kind == "goal" {
				lastScored = m.Tick
				if giftShot >= 0 && giftShot == e.Actor && m.Tick-givenAt < 10*Hz {
					r.KeeperGiftGoal++
				}
				giftShot = -1
				if firstKick >= 0 && e.Actor == firstKick {
					r.FirstGoals++
					remember("directGoal", m.Tick)
				}
				if shotCut >= 0 && e.Actor == target {
					r.CutGoals++
					if backShot {
						r.BackGoals++
						remember("backGoal", shotCut)
					}
					if backFirst {
						r.BackFirstGoals++
						remember("backFirstGoal", shotCut)
					}
					remember("cutGoal", shotCut)
				}
				remember("goal", m.Tick)
			}
			if e.Kind != "goal" && e.Kind != "shot" {
				if e.Kind != "intercept" {
					giftShot = -1
				}
				shotCut, firstKick = -1, -1
			}
			switch e.Kind {
			case "pass", "chip", "cross":
				origin = e.Restart
				if e.Restart != "" || e.Other < 0 {
					continue
				}
				if e.Kind != "pass" {
					if !m.Players[e.Actor].keeper() {
						r.OpenAir++
						air = e.Other
						if m.Players[e.Other].P.Sub(Vec{e.Spot[0], e.Spot[1]}).Len() < 13 {
							r.OpenAirShort++
						}
					}
					continue
				}
				q := m.Players[e.Other]
				x := m.attacking(e.Side, e.Spot[0])
				to := m.attacking(e.Side, q.P.X)
				if x >= Length-11 && math.Abs(e.Spot[1]-Width/2) > 5 && to >= Length-13 && to <= x-1 && math.Abs(q.P.Y-Width/2) < 5 {
					r.Cuts++
					cutX = x
					cut, target, from, received = m.Tick, e.Other, e.Actor, -1
				}
			case "shot":
				r.Shots++
				pos := Vec{e.Spot[0], e.Spot[1]}
				v := m.shootingView(e.Side, pos)
				if v.clear < .05 {
					r.Screened++
				}
				if v.distance > 11 {
					r.Long++
				}
				if v.angle < .4 {
					r.Narrow++
				}
				if e.Seq >= 2 && m.Events[e.Seq-2].OneTouch {
					r.FirstTime++
					if v.clear < .05 {
						r.FirstScreened++
						remember("screened", m.Tick)
					}
					if v.angle < .4 {
						r.FirstNarrow++
					}
					if v.distance > 11 {
						r.FirstLong++
					}
					if face.Dot(m.spot(e.Side, Length, Width/2).Sub(pos).Unit()) < 0 {
						r.FirstFacingAway++
					}
					if _, gap := m.nearest(1-e.Side, pos, -1, true); gap < 2 {
						r.FirstUnderPressure++
					}
					firstKick = e.Actor
					remember("first", m.Tick)
				}
			case "header":
				r.Header++
				if e.Other >= 0 && e.Seq < len(m.Events) && m.Events[e.Seq].Kind == "shot" && m.Events[e.Seq].Tick == m.Tick {
					continue
				}
				// The header's Other denotes the incoming player for a clearance
				// and the named receiver for a lay-off. Use the outgoing flight.
				if m.Ball.Flight == "head" && m.Ball.Intended < 0 && m.Ball.Last == e.Actor {
					r.Unaddressed++
					head = e.Side
					if m.attacking(e.Side, e.Spot[0]) < Length/3 {
						r.OwnThird++
					}
					_, gap := m.nearest(1-e.Side, Vec{e.Spot[0], e.Spot[1]}, -1, true)
					if gap > 3 {
						r.NoPressure++
						if origin == "throw" {
							r.UnmarkedThrow++
						} else if origin != "" {
							r.UnmarkedDead++
						} else if e.Other >= 0 && m.Players[e.Other].keeper() {
							r.UnmarkedKeeper++
						} else {
							r.UnmarkedOpen++
						}
						if e.Other >= 0 && m.Players[e.Other].Side == e.Side {
							r.UnmarkedOwn++
						} else {
							r.UnmarkedRival++
						}
						remember("freeHead", m.Tick)
					}
					remember("clear", m.Tick)
				}
			}
		}
		if lastScored == m.Tick && m.Restart != nil && m.Restart.Celebration != nil {
			r.Celebrations++
		}
	}
	r.Goals = m.Score[0] + m.Score[1]
	for _, t := range m.Teams {
		r.OnTarget += t.Stats.OnTarget
	}
	return r, nil
}
func TestBoxAudit(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	rows := make([]boxAudit, len(games))
	var wg sync.WaitGroup
	for start := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := start; n < len(games); n += 4 {
				r, err := observeBox(games[n], n+1)
				if err != nil {
					t.Error(err)
					continue
				}
				if r.BackArrived > r.Arrived || r.BackShots > r.BackArrived || r.BackGoals > r.BackShots || r.BackFirstGoals > r.BackFirst || r.Cuts < r.Arrived || r.Arrived < r.CutShots || r.CutShots < r.CutGoals || r.Looks != r.Finish+r.LayOff+r.Lost {
					t.Errorf("inconsistent attribution in %d", n)
				}
				rows[n] = r
			}
		}()
	}
	wg.Wait()
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "box.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
