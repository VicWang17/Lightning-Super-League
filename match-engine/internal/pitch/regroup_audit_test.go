package pitch

import (
	"encoding/json"
	"math"
	"os"
	"sync"
	"testing"
)

// Observe completed events and actual positions. No decisions read this data.
type rebuildRow struct {
	Game, Seed      int
	Totals, Example map[string]int
}

func (r *rebuildRow) add(k string, t int) {
	r.Totals[k]++
	if _, ok := r.Example[k]; !ok {
		r.Example[k] = t
	}
}

// A body counts as a screen only if it is physically goal-side inside
// the corridor, not just instructed to return to it.
func blockCount(m *Match, s int, point Vec) (close, cover int) {
	goal := m.spot(s, 0, Width/2).Sub(point)
	axis := goal.Unit()
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 {
			continue
		}
		rel := m.Players[i].P.Sub(point)
		if rel.Size2() < 2.4*2.4 {
			close++
		}
		along := rel.Dot(axis)
		if along > 1 && along < goal.Len() && math.Abs(rel.X*axis.Y-rel.Y*axis.X) < 1.6 {
			cover++
		}
	}
	return
}

func reviewScrambles(t *testing.T, m *Match, r *rebuildRow) {
	r.Totals = map[string]int{}
	r.Example = map[string]int{}
	var attempt [36]int
	var poke, returnTick, side, won, source, slot, lastVictim int
	var start float64
	var waiting bool
	for m.Stage != Finished && m.Tick < 100000 {
		b, n := m.Ball, len(m.Events)
		m.TickOnce()
		a, now := m.Ball, m.Tick
		if a.Attempt != nil && b.Attempt == nil {
			i := a.Attempt.Defender
			r.add("attempt", now)
			if attempt[i] != 0 && now-attempt[i] <= Hz {
				r.add("repeat1", now)
			}
			if attempt[i] != 0 && now-attempt[i] <= 2*Hz {
				r.add("repeat2", now)
			}
			attempt[i] = now
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "foul":
				r.add("foul", now)
				r.add("foul_"+e.Technique, now)
				if e.Technique == "second" && !b.secondBall() || (e.Technique == "charge" || e.Technique == "trip") && e.Other != b.Owner {
					t.Fatalf("wrong foul context %d %d", r.Game, m.Tick)
				}
			case "penalty":
				r.add("penalty", now)
			case "miscontrol":
				if e.Technique == "planted" {
					r.add("ricochet", now)
				}
			case "poke":
				poke = now
				lastVictim = e.Other
				r.add("poke", now)
				if returnTick > 0 && now-returnTick <= Hz {
					r.add("repoke", now)
				}
			case "receive":
				if e.Flight == "pass" && e.Actor >= 0 && e.Other >= 0 && !m.Players[e.Actor].keeper() && m.attacking(e.Side, e.Spot[0]) < Length/3 && !e.OneTouch {
					// Count every settled reception. Keep tracking to the
					// next action or loss, never attribute a later phase to it.
					r.add("recv", now)
					source = e.Other
					slot = e.Actor
					won = now
					start = e.Spot[0]
					if m.Players[source].keeper() {
						r.add("fromGK", now)
					}
				}
			case "shot":
				if returnTick > 0 && now-returnTick <= 2*Hz && e.Side == side {
					r.add("scrambleShot", now)
				}
			case "pass", "chip", "cross":
				if won != 0 && now-won <= Hz && slot == e.Actor && e.Restart == "" {
					if source == e.Other {
						r.add("return1", now)
					} else {
						r.add("third", now)
						if m.Players[source].keeper() {
							r.add("keeperThird", now)
						}
						if e.Other >= 0 && (m.Players[e.Other].P.X-start)*m.SideSign(e.Side) > 2 {
							r.add("thirdForward", now)
						}
					}
				}
				won = 0
			}
		}
		if a.Owner < 0 || a.Owner != slot || now-won > Hz {
			won = 0
		}
		if waiting && now-returnTick <= Hz && a.Owner >= 0 && m.Players[a.Owner].Side != side {
			r.add("lost1", returnTick)
			waiting = false
		}
		if returnTick > 0 && now-returnTick == Hz && waiting && a.Owner >= 0 && m.Players[a.Owner].Side == side {
			count, cover := blockCount(m, 1-side, a.P)
			r.add("at1", returnTick)
			if cover == 0 {
				r.add("open1", returnTick)
			}
			if count >= 2 {
				r.add("double1", returnTick)
			}
		}
		if poke > 0 && a.Scramble == nil {
			if a.Owner >= 0 {
				r.add("controlled", poke)
				r.Totals["ticks"] += now - poke
				if now-poke > Hz {
					r.add("long", poke)
				}
				if a.Owner == lastVictim {
					r.add("victim", poke)
				}
				side = m.Players[a.Owner].Side
				returnTick = now
				waiting = true
			} else {
				r.add("dead", poke)
			}
			poke = 0
		}
		if m.Restart != nil || m.Stage == Interval || m.Stage == Finished {
			won, returnTick = 0, 0
			waiting = false
		}
	}
	if m.Stage != Finished || r.Totals["poke"] != r.Totals["controlled"]+r.Totals["dead"] || m.Teams[0].Stats.Fouls+m.Teams[1].Stats.Fouls != r.Totals["foul"] {
		t.Errorf("incomplete %v", r)
	}
}

func TestRebuildAudit(t *testing.T) {
	d := studyDir(t)
	specs, repeat := carrySamples(t)
	a := make([]rebuildRow, len(specs)*repeat)
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := w; k < len(a); k += 4 {
				seed := k / len(specs)
				g := k % len(specs)
				s := specs[g]
				s.Seed ^= int64(894740113 * seed)
				m, err := studyMatch(s)
				if err != nil {
					t.Error(err)
					return
				}
				a[k].Game = g + 1
				a[k].Seed = seed
				reviewScrambles(t, m, &a[k])
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, d, "rebuild.json", a)
	}
}

type splitRebuild struct {
	Game, Tick int
	Phase      string
	Old, New   afterBreak
}
type afterBreak struct {
	// Chain counts require the named receiver, not just a teammate,
	// on each leg. A one-touch pass is also a reception.
	FirstHeld, SecondPlayed, BackHeld, LinkHeld, LinkGain                                                                                int
	Victim, PokeSide, Mate, VictimShot, PokeShot, MateShot, RegainDanger, DangerShot                                                     int
	Pass, Forward, Return, Third, ThirdKept, Progress, Lost, Shot, Near, Foul, Out, Poke, Control, Ticks, Open, Double, Observed, Stable int
}

func reRun(z *Match, side int) (r afterBreak) {
	start := z.Ball.P.X
	launch := z.Tick
	owner := z.Ball.Owner
	from := z.sourceOfTouch(owner)
	first := owner
	duel := z.Ball.Scramble
	var chain int
	via, target := -1, -1
	next := -1
	wait := 0
	for k := 1; k <= Hz*4; k++ {
		n := len(z.Events)
		z.TickOnce()
		for _, e := range z.Events[n:] {
			switch e.Kind {
			case "pass", "chip", "cross":
				switch {
				case chain == 0 && e.Actor == owner && owner >= 0 && e.Other >= 0:
					via, chain = e.Other, 1
				case chain == 2 && e.Actor == via && e.Other >= 0:
					target, chain = e.Other, 3
					r.SecondPlayed = 1
				default:
					chain = -1
				}
				if e.Side == side && r.Pass == 0 {
					r.Pass = 1
					if e.Other == from && e.Actor == owner && from >= 0 {
						r.Return = 1
					}
					if e.Other >= 0 && (z.Players[e.Other].P.X-e.Spot[0])*z.SideSign(side) > 2 {
						r.Forward = 1
					}
					if from >= 0 && e.Other != from && e.Actor == owner {
						r.Third = 1
						next = e.Other
					}
				}
			case "receive":
				switch {
				case chain == 1 && e.Other == owner && e.Actor == via && e.Side == side:
					r.FirstHeld, chain = 1, 2
				case chain == 3 && e.Actor == target && e.Other == via && e.Side == side:
					if target == owner {
						r.BackHeld = 1
					} else if target != via {
						r.LinkHeld = 1
						if (e.Spot[0]-start)*z.SideSign(side) > 4 {
							r.LinkGain = 1
						}
					}
					chain = -1
				default:
					chain = -1
				}
				if e.Side == side && e.Actor == next && e.Other == owner {
					r.ThirdKept = 1
				}
			case "poke":
				chain = -1
				r.Poke = 1
			case "intercept", "tackle", "clearance", "miscontrol":
				chain = -1
			case "foul":
				r.Foul = 1
			case "shot":
				if e.Side == side {
					r.Shot = 1
					r.VictimShot, r.PokeShot, r.MateShot = r.Victim, r.PokeSide, r.Mate
					r.DangerShot = r.RegainDanger
					if z.spot(side, Length, Width/2).Sub(Vec{e.Spot[0], e.Spot[1]}).Len() < 8 {
						r.Near = 1
					}
				}
			}
		}
		if z.Restart != nil || z.Stage == Interval || z.Stage == Finished {
			r.Out = 1
			break
		}
		if i := z.Ball.Owner; i >= 0 {
			current := z.Players[i].Side
			if first < 0 {
				first = i
				wait = k
				r.Ticks = z.Tick - launch
				r.Control = 1
				// For a loose start, "lost" refers to the team which
				// recovered it, regardless of who poked it away.
				side = current
				if duel != nil {
					switch {
					case i == duel.Victim:
						r.Victim = 1
					case current == z.Players[duel.Defender].Side:
						r.PokeSide = 1
					default:
						r.Mate = 1
					}
					if z.attacking(side, z.Ball.P.X) > Length-12 {
						r.RegainDanger = 1
					}
				}
			}
			if current != side {
				r.Lost = 1
				break
			}
			if (z.Ball.P.X-start)*z.SideSign(side) > 4 {
				r.Progress = 1
			}
			if k == Hz+wait {
				r.Observed = 1
				count, cover := blockCount(z, 1-side, z.Ball.P)
				if count >= 2 {
					r.Double = 1
				}
				if cover == 0 {
					r.Open = 1
				}
			}
			if k == 2*Hz+wait {
				r.Stable = 1
			}
		}
	}
	return r
}

func rebuildScene(m *Match) string {
	b := m.Ball
	if m.Restart != nil || m.Stage != First && m.Stage != Second {
		return ""
	}
	if b.Scramble != nil && b.Launched == m.Tick && b.Last == b.Scramble.Defender {
		return "loose"
	}
	if b.Owner < 0 || m.Players[b.Owner].keeper() || b.Plan != nil {
		return ""
	}
	side := m.Players[b.Owner].Side
	if b.Launched == m.Tick && len(m.Events) > 0 {
		e := m.Events[len(m.Events)-1]
		if e.Kind == "receive" && e.Other < 0 && e.Flight == "loose" {
			count, _ := blockCount(m, 1-side, b.P)
			if count >= 2 {
				return "crowded"
			}
			return "collected"
		}
		if e.Kind == "receive" && e.Flight == "pass" && e.Other >= 0 && m.attacking(side, b.P.X) < Length/3 && m.chaseBall(1-side, b.P).arrival < 1.25 {
			return "build"
		}
	}
	if b.Attempt != nil && b.Attempt.At == m.Tick+1 {
		return "foot"
	}
	if b.Attempt == nil && m.Tick-b.Launched >= 3 && m.attacking(side, b.P.X) < Length/3 {
		eta := m.chaseBall(1-side, b.P).arrival
		if eta > .30 && eta < .90 {
			return "prebuild"
		}
	}
	return ""
}

func TestRebuildForks(t *testing.T) {
	d := studyDir(t)
	specs := lockedStudy(t)
	if os.Getenv("LSL_PILOT") == "1" {
		specs = specs[:8]
	}
	all := make([][]splitRebuild, len(specs))
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for g := w; g < len(specs); g += 4 {
				m, err := NewReplay(specs[g], "pitch/19")
				if err != nil {
					t.Error(err)
					return
				}
				last := map[string]int{}
				for m.Stage != Finished && m.Tick < 100000 {
					m.TickOnce()
					tag := rebuildScene(m)
					if tag == "" || m.Tick < last[tag] {
						continue
					}
					last[tag] = m.Tick + Hz*36
					base := *m
					base.Events = m.Events[max(0, len(m.Events)-64):]
					raw, err := base.Save()
					if err != nil {
						t.Error(err)
						return
					}
					var x, y Match
					if json.Unmarshal(raw, &x) != nil || json.Unmarshal(raw, &y) != nil {
						t.Error("copy")
						return
					}
					y.Version = "pitch/20"
					side := m.Players[m.Ball.Last].Side
					if m.Ball.Owner >= 0 {
						side = m.Players[m.Ball.Owner].Side
					}
					all[g] = append(all[g], splitRebuild{g + 1, m.Tick, tag, reRun(&x, side), reRun(&y, side)})
				}
			}
		}()
	}
	wg.Wait()
	var rows []splitRebuild
	for _, g := range all {
		rows = append(rows, g...)
	}
	if !t.Failed() {
		t.Logf("%d paired restarts", len(rows))
		writeLineRows(t, d, "forks.json", rows)
	}
}
