package pitch

import (
	"math"
	"os"
	"sync"
	"testing"
)

// Measure actual control, not the designated receiver or last toucher.
type defenceAudit struct {
	Game, Seed     int
	Count, Example map[string]int
}

func (r *defenceAudit) add(k string, tick int) {
	r.Count[k]++
	if _, ok := r.Example[k]; !ok {
		r.Example[k] = tick
	}
}
func watchDefence(m *Match, r *defenceAudit, t *testing.T) {
	r.Count, r.Example = map[string]int{}, map[string]int{}
	var kind string
	out, side, at, passer := -1, -1, -1, -1
	var poke, team, defender int
	var fromPush bool
	runner, started := -1, -1
	last, origin := -1, ""
	for m.Stage != Finished && m.Tick < 100000 {
		b, n := m.Ball, len(m.Events)
		m.TickOnce()
		a := m.Ball
		if a.Attempt != nil && b.Attempt == nil {
			name := "stand"
			if a.Attempt.Slide {
				name = "slide"
			}
			r.add(name, m.Tick)
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "dribble":
				if e.Flight == "push" {
					runner, started = e.Actor, m.Tick
					r.add("push", started)
				}
			case "poke":
				r.add("poke", m.Tick)
				fromPush = false
				poke, team, defender = m.Tick, e.Side, e.Actor
				if e.Flight == "push" {
					fromPush = true
					r.add("pushPoke", m.Tick)
				} else {
					r.add(e.Technique+"Poke", m.Tick)
				}
			case "tackle":
				if e.Flight == "poke" {
					r.add("wonPoke", poke)
				} else if e.Technique == "stand" {
					r.add("clean", m.Tick)
				}
			case "miscontrol":
				if e.Flight == "loose" && (b.Scramble != nil || poke == m.Tick) {
					r.add("rebound", m.Tick)
				}
				if e.Actor == e.Other && e.Flight == "push" {
					r.add("overrun", m.Tick)
				}
			case "foul":
				if b.Attempt != nil && b.Attempt.Slide {
					r.add("slideFoul", m.Tick)
				}
			case "clearance", "pass", "chip", "cross":
				if e.Kind == "clearance" {
					r.add("clear", m.Tick)
				}
				if b.Owner >= 0 && m.attacking(e.Side, e.Spot[0]) <= Length/3 && m.Restart == nil && e.Restart == "" {
					if e.Kind == "clearance" {
						kind = "wide"
					} else {
						q := m.Players[e.Other]
						if q.keeper() {
							kind = "keeper"
						} else if (q.P.X-e.Spot[0])*m.SideSign(e.Side) < 0 {
							kind = "back"
						} else if q.P.Sub(Vec{e.Spot[0], e.Spot[1]}).Len() < 12 {
							kind = "short"
						} else {
							kind = "forward"
						}
					}
					side, at, out, passer = e.Side, m.Tick, m.Tick, e.Actor
					r.add(kind, at)
				}
				if b.Owner == e.Actor && math.Hypot(Length-m.attacking(e.Side, e.Spot[0]), e.Spot[1]-Width/2) <= 17 {
					r.add("finalPass", m.Tick)
				}
			case "shot":
				if m.Tick-last < 5*Hz && last >= 0 {
					r.add("shot_"+origin, last)
				}
				if m.Tick-at < 4*Hz && at >= 0 && e.Side != side {
					r.add(kind+"Concede", at)
				}
			}
			switch e.Kind {
			case "poke", "foul", "clearance", "throw", "corner", "goal_kick", "intercept", "tackle", "save", "block", "miscontrol", "offside":
				last, origin = m.Tick, e.Kind
			}
			if out >= 0 && m.Tick > out && e.Kind == "receive" && e.Other == passer && e.Side == side && (e.Flight == "pass" || e.Flight == "cross" || e.Flight == "chip") {
				r.add(kind+"Complete", at)
			}
		}
		if runner >= 0 {
			switch {
			case a.Owner >= 0:
				if a.Owner == runner {
					r.add("runnerControl", started)
				} else if m.Players[a.Owner].Side != m.Players[runner].Side {
					r.add("pushLost", started)
				} else {
					r.add("mateControl", started)
				}
				runner = -1
			case m.Restart != nil || m.Stage == Finished || m.Stage == Interval:
				r.add("pushDead", started)
				runner = -1
			}
		}
		if (b.Scramble != nil || poke == m.Tick) && a.Scramble == nil {
			if a.Owner >= 0 {
				if poke == m.Tick {
					r.add("instant", poke)
				}
				if m.Players[a.Owner].Side == team {
					if a.Owner != defender {
						r.add("teamWins", poke)
					}
					r.add("regain", poke)
					if fromPush {
						r.add("pushWon", poke)
					}
				} else {
					r.add("survived", poke)
				}
			} else {
				r.add("deadPoke", poke)
			}
		}
		if out >= 0 && m.Tick > out {
			if a.Owner >= 0 {
				if m.Players[a.Owner].Side == side {
					r.add(kind+"Keep", at)
				} else {
					r.add(kind+"Lose", at)
					if m.attacking(side, a.P.X) < Length/3 {
						r.add(kind+"Danger", at)
					}
				}
				out = -1
			} else if m.Restart != nil || m.Stage == Finished || m.Stage == Interval {
				r.add(kind+"Out", at)
				out = -1
			}
		}
	}
	if m.Stage != Finished || r.Count["runnerControl"]+r.Count["pushLost"]+r.Count["mateControl"]+r.Count["pushDead"] != r.Count["push"] || r.Count["wonPoke"] != r.Count["regain"] || r.Count["poke"] != r.Count["regain"]+r.Count["survived"]+r.Count["deadPoke"] || r.Count["clear"] != m.Teams[0].Stats.Clearances+m.Teams[1].Stats.Clearances {
		t.Errorf("game %d, disputed ledger %v", r.Game, r.Count)
	}
	for _, p := range m.Players {
		r.Count["attempts"] += p.Challenges
	}
	for _, s := range m.Teams {
		r.Count["won"] += s.Stats.Tackles
	}
}

func TestDefenceAudit(t *testing.T) {
	d := studyDir(t)
	specs, repeat := carrySamples(t)
	if os.Getenv("LSL_PILOT") == "1" {
		specs = specs[:16]
		repeat = 1
	}
	rows := make([]defenceAudit, len(specs)*repeat)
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
				rows[n].Game, rows[n].Seed = k+1, seed
				watchDefence(m, &rows[n], t)
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, d, "defence.json", rows)
	}
}
