package pitch

import (
	"encoding/json"
	"math"
	"os"
	"sync"
	"testing"
)

// Read the observable sweep and ledger only. No match decisions read this.
func layerWatch(t *testing.T, m *Match, r *rebuildRow) {
	r.Totals, r.Example = map[string]int{}, map[string]int{}
	var save, attack, free, keeper, shot int
	var source string
	for m.Stage != Finished && m.Tick < 100000 {
		n := len(m.Events)
		b := m.Ball
		m.TickOnce()
		now := m.Tick
		add := func(k string) { r.add(k, now) }
		if m.Ball.Owner >= 0 && b.Owner < 0 && b.rebound() {
			p := m.Players[m.Ball.Owner]
			if !p.keeper() {
				add("direct")
				if p.P.Sub(b.P).Len() > .45+(b.V.Len()+p.V.Len())*Step {
					add("remote")
				}
			}
		}
		if b.Spill && m.Ball.Owner >= 0 && m.Restart == nil {
			// More than one event can occur on this step. The board may
			// announce added time, or a header can start a new flight.
			held, redirect := false, false
			for _, k := range m.Events[n:] {
				if k.Kind == "header" && k.Other == -1 {
					redirect = true
				}
				if k.Kind == "receive" && k.Actor == m.Ball.Owner {
					held = k.Technique == "rebound" && k.Other == -1 || redirect && k.Flight == "head" && k.Technique != "rebound"
				}
			}
			if !held || m.Ball.Spill {
				t.Errorf("uncredited rebound %d/%d/%d", r.Game, r.Seed, now)
			}
		}
		if b.isShot() && b.Last >= 0 && m.Teams[1-m.Players[b.Last].Side].Slots[0] >= 0 {
			g := m.Players[m.Teams[1-m.Players[b.Last].Side].Slots[0]]
			if g.Busy > now && g.pose(now) != "dive" && g.P.Sub(b.P).Len() < 2.5 {
				add("busySteps")
			}
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "receive":
				if e.Technique == "rebound" {
					if e.Other != -1 || e.Actor < 0 || m.Ball.Owner != e.Actor {
						t.Errorf("invalid rebound game %d tick %d", r.Game, now)
					}
					add("recovered")
				}
			case "shot":
				add("shot")
				shot = now
				if save > 0 && now-save <= 3*Hz && attack == e.Side {
					add("follow")
					if now-save <= Hz {
						add("quick")
					}
					if keeper >= 0 && m.Players[keeper].Busy > now {
						add("recoverShot")
					}
				}
			case "save":
				if e.Flight == "shot" {
					add("saved")
				}
				if save > 0 && now-save <= 3*Hz && e.Actor == keeper && shot > save && e.Flight == "shot" {
					add("twice")
				}
				if m.Ball.Flight == "parry" && m.Ball.Launched == now && m.Ball.Last == e.Actor {
					add("parry")
					save, attack, keeper = now, 1-e.Side, e.Actor
				}
			case "deflection", "block":
				if b.isShot() && e.Side != m.Players[b.Last].Side {
					add("screen")
				}
			case "goal":
				if save > 0 && now-save <= 3*Hz && e.Side == attack {
					add("reboundGoal")
				}
			}
		}
		if free > 0 {
			if m.Ball.Owner >= 0 {
				add(source + "Held")
				r.Totals[source+"Ticks"] += now - free
				free = 0
			} else if now-free >= 3*Hz || m.Restart != nil {
				free = 0
			}
		}
		if m.Ball.Launched == now && m.Ball.rebound() {
			source, free = m.Ball.Flight, now
			add(source + "Free")
		}
		if m.Restart != nil || m.Stage == Interval || m.Stage == Finished {
			save, free = 0, 0
		}
	}
	if m.Stage != Finished || r.Totals["shot"] != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots || r.Totals["saved"] != m.Teams[0].Stats.Saves+m.Teams[1].Stats.Saves {
		t.Errorf("ledger drift game %d", r.Game)
	}
}

func TestLayerAudit(t *testing.T) {
	d := studyDir(t)
	specs, repeats := carrySamples(t)
	rows := make([]rebuildRow, len(specs)*repeats)
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := w; k < len(rows); k += 4 {
				seed, game := k/len(specs), k%len(specs)
				spec := specs[game]
				spec.Seed ^= int64(seed * 894740113)
				m, err := studyMatch(spec)
				if err != nil {
					t.Error(err)
					return
				}
				rows[k].Game, rows[k].Seed = game+1, seed
				layerWatch(t, m, &rows[k])
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, d, "layers.json", rows)
	}
}

type layerFork struct {
	Game, Tick int
	Phase      string
	Old, New   layerOutcome
}

// Keep the exported comparison fields stable. Record extra diagnostic
// counts separately to also measure conditional rates per fixture.
type layerOutcome struct {
	state                                                                         layerState
	Shot, Near, Goal, Save, Parry, Block, Passive, Quick, OtherShot, BusyShot     int
	Controlled, Recovery, FirstTicks, FirstOwn, FirstRival, Open, Layer, Observed int
	Lost, Advance, Drive, Third, Back, Beyond, CarryPast, Clear, NextPass         int
}

// Five rays across the mouth of goal. Count only players between ball
// and goal. Two covering rows must be at different depths, not teammates
// standing beside one another on a single line.
func layered(m *Match, s int, at Vec) (bool, bool) {
	narrow, deep := 0, false
	for k := -2; k <= 2; k++ {
		goal := m.spot(s, 0, Width/2+float64(k)*GoalSpan*.22)
		dir := goal.Sub(at).Unit()
		minD, maxD := 100., 0.
		for slot, j := range m.Teams[s].Slots {
			if slot == 0 || j < 0 {
				continue
			}
			p := &m.Players[j]
			d := p.P.Sub(at)
			t := d.Dot(dir)
			if t < .22 || t >= goal.Sub(at).Len() {
				continue
			}
			if math.Abs(d.X*dir.Y-d.Y*dir.X) > .44 {
				continue
			}
			minD, maxD = min(minD, t), max(maxD, t)
		}
		if maxD > 0 {
			narrow++
		}
		if maxD-minD > 1.3 {
			deep = true
		}
	}
	return narrow == 0, deep
}

func layerPhase(m *Match) (string, int) {
	b := m.Ball
	if m.Restart != nil || (m.Stage != First && m.Stage != Second) || b.Last < 0 || b.Launched != m.Tick {
		return "", 0
	}
	s := m.Players[b.Last].Side
	if b.isShot() {
		return "shot", s
	}
	if b.Flight == "parry" {
		return "parry", 1 - s
	}
	if b.Flight == "deflection" && m.attacking(s, b.P.X) < 15 {
		return "ricochet", 1 - s
	}
	if b.Scramble != nil && m.attacking(s, b.P.X) < 14 {
		return "poke", 1 - s
	}
	if b.Owner < 0 || m.Players[b.Owner].keeper() || len(m.Events) == 0 {
		return "", 0
	}
	e := m.Events[len(m.Events)-1]
	if e.Kind == "receive" && e.Flight == "pass" && e.Other >= 0 && m.attacking(s, b.P.X) < Length-15 {
		rival := m.chaseBall(1-s, b.P)
		if rival.arrival < 1.1 {
			return "pressed", s
		}
		return "space", s
	}
	if (e.Kind == "tackle" || e.Kind == "intercept" || e.Kind == "receive" && e.Other < 0) && m.attacking(s, b.P.X) > Length-34 {
		return "loss", s
	}
	return "", 0
}

type layerState struct {
	InFront, Beat, KeptBeat, SentWide, Unsettled int
}
type layerContrast struct {
	Game, Tick int
	Phase      string
	Old, New   layerState
}

func playLayer(m *Match, s int, phase string) (r layerOutcome) {
	b := m.Ball
	from := m.sourceOfTouch(b.Owner)
	marker := m.chaseBall(1-s, b.P).first
	sign := m.SideSign(s)
	beatAt := 0
	if marker >= 0 && b.Owner >= 0 {
		delta := m.Players[marker].P.Sub(b.P)
		if delta.X*sign > .3 && delta.Len() <= 4 && math.Abs(delta.Y) <= 2.5 && !m.Players[marker].keeper() {
			r.state.InFront = 1
		}
	}
	count := 4 * Hz
	if phase == "shot" {
		count = 2 * Hz
		r.Shot = 1
	}
	first := b.Owner >= 0
	seenPass := -1
	for step := 1; step <= count; step++ {
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "pass", "cross", "chip":
				if e.Side == s && e.Actor == b.Owner && r.NextPass == 0 {
					r.NextPass = 1
					seenPass = e.Other
				}
			case "receive":
				if e.Side == s && seenPass >= 0 && e.Other == b.Owner && e.Actor == seenPass {
					if e.Actor == from {
						r.Back = 1
					} else {
						r.Third = 1
					}
					if (e.Spot[0]-b.P.X)*sign > 4 {
						r.Beyond = 1
					}
					seenPass = -1
				}
			case "shot":
				if e.Side == s {
					r.Shot = 1
					if step <= Hz {
						r.Quick = 1
					}
					if m.spot(s, Length, Width/2).Sub(Vec{e.Spot[0], e.Spot[1]}).Len() < 8 {
						r.Near = 1
					}
					if g := m.Teams[1-s].Slots[0]; g >= 0 && m.Players[g].Busy > m.Tick {
						r.BusyShot = 1
					}
				} else {
					r.OtherShot = 1
				}
			case "save":
				if e.Side != s && e.Flight == "shot" {
					r.Save = 1
				}
			case "deflection":
				if e.Side != s {
					r.Passive = 1
				}
			case "block":
				if e.Side != s {
					r.Block = 1
				}
			case "goal":
				if e.Side == s {
					r.Goal = 1
				}
			}
		}
		z := m.Ball
		if z.Flight == "parry" && z.Launched == m.Tick {
			r.Parry = 1
		}
		if m.Stage == Finished || m.Stage == Interval || m.Restart != nil {
			if !first && m.Restart != nil && (m.Restart.Why == "throw" || m.Restart.Why == "corner" || m.Restart.Why == "goal_kick") {
				r.state.SentWide = 1
			}
			break
		}
		if z.Owner >= 0 {
			side := m.Players[z.Owner].Side
			if !first {
				r.Controlled, r.FirstTicks = 1, step
				if side == s {
					r.FirstOwn = 1
				} else {
					r.FirstRival = 1
				}
				first = true
			}
			if side != s {
				r.Lost = 1
				break
			}
			advance := (z.P.X - b.P.X) * sign
			if advance > 4 {
				r.Advance = 1
			}
			if b.Owner >= 0 && b.Owner == z.Owner && m.Ball.Launched == b.Launched {
				if advance > 3 {
					r.Drive = 1
				}
				if marker >= 0 && (m.Players[marker].P.X-z.P.X)*sign < -.6 && advance > 2 {
					r.CarryPast = 1
					if r.state.InFront == 1 && beatAt == 0 {
						beatAt = step
						r.state.Beat = 1
					}
				}
			}
			if beatAt > 0 && step >= beatAt+Hz/2 && z.Owner == b.Owner && z.Launched == b.Launched && (m.Players[marker].P.X-z.P.X)*sign < -.6 {
				r.state.KeptBeat = 1
			}
			if step == Hz {
				r.Observed = 1
				open, deep := layered(m, 1-s, z.P)
				if open {
					r.Open = 1
				}
				if deep {
					r.Layer = 1
				}
				if m.chaseBall(1-s, z.P).arrival > .6 {
					r.Clear = 1
				}
			}
			if step == 2*Hz {
				r.Recovery = 1
			}
		}
	}
	if !first && m.Restart == nil && m.Stage != Finished && m.Stage != Interval {
		r.state.Unsettled = 1
	}
	return
}

func TestLayerForks(t *testing.T) {
	d := studyDir(t)
	specs := lockedStudy(t)
	if os.Getenv("LSL_PILOT") == "1" {
		specs = specs[:8]
	}
	all := make([][]layerFork, len(specs))
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for g := w; g < len(specs); g += 4 {
				m, err := NewReplay(specs[g], "pitch/20")
				if err != nil {
					t.Error(err)
					return
				}
				last := map[string]int{}
				for m.Stage != Finished && m.Tick < 100000 {
					m.TickOnce()
					tag, side := layerPhase(m)
					if tag == "" || m.Tick < last[tag] {
						continue
					}
					last[tag] = m.Tick + Hz*46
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
					startLayerBranch(&y)
					all[g] = append(all[g], layerFork{g + 1, m.Tick, tag, playLayer(&x, side, tag), playLayer(&y, side, tag)})
				}
			}
		}()
	}
	wg.Wait()
	var rows []layerFork
	for _, g := range all {
		rows = append(rows, g...)
	}
	if !t.Failed() {
		t.Logf("%d paired restarts", len(rows))
		writeLineRows(t, d, "duels.json", rows)
		if os.Getenv("LSL_OMIT") == "" {
			var extra []layerContrast
			for _, row := range rows {
				extra = append(extra, layerContrast{row.Game, row.Tick, row.Phase, row.Old.state, row.New.state})
			}
			writeLineRows(t, d, "transitions.json", extra)
		}
	}
}

// The historical parry did not store Spill. Reconstruct its origin
// only for a comparison fork. Never rewrite a saved game.
func startLayerBranch(m *Match) {
	m.Version = Version
	if m.Ball.rebound() {
		m.Ball.Spill = ReboundSource(m.Events)
	}
}

// Separate outcome frequencies from contact timing. Keep the original
// distance screen, but also check the actual spot against the swept body.
func TestLayerChains(t *testing.T) {
	d := studyDir(t)
	specs, n := carrySamples(t)
	totals := make([]map[string]int, len(specs)*n)
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := w; index < len(totals); index += 4 {
				spec := specs[index%len(specs)]
				spec.Seed ^= int64((index / len(specs)) * 894740113)
				m, err := New(spec)
				if err != nil {
					t.Error(err)
					return
				}
				z := map[string]int{}
				totals[index] = z
				var old positions
				for m.Stage != Finished && m.Tick < 100000 {
					b, count := m.Ball, len(m.Events)
					if b.Spill || b.rebound() {
						for i := range m.Players {
							old[i] = m.Players[i].P
						}
					}
					m.TickOnce()
					if m.Ball.Spill && !ReboundSource(m.Events) {
						t.Errorf("no source game %d tick %d", index, m.Tick)
						break
					}
					for _, e := range m.Events[count:] {
						if e.Actor >= 0 && e.Kind == "save" && b.isShot() && m.Players[e.Actor].Started < m.Tick && b.Launched > m.Players[e.Actor].Started && m.resetting(&m.Players[e.Actor]) {
							z["reflex"]++
						}
						if e.Kind == "block" && e.Flight != "post" && e.Flight != "shot" {
							t.Error("bad block", e)
						}
						if e.Kind == "deflection" && (e.Flight == "shot" || e.Flight == "post") {
							z["body"]++
						}
						if e.Kind == "block" {
							z["leg"]++
						}
						if e.Kind == "shot" && e.Restart == "penalty" {
							z["taken"]++
						}
						if e.Kind == "penalty" {
							z["awarded"]++
						}
						if e.Technique != "rebound" {
							continue
						}
						z["total"]++
						if !ReboundSource(m.Events[:e.Seq-1]) || e.Actor < 0 || e.Other >= 0 || e.Kind != "receive" || e.OneTouch || e.Actor != m.Ball.Owner || m.Ball.Spill {
							t.Errorf("invalid credit %d %d", index, e.Seq)
							break
						}
						p := m.Players[e.Actor]
						if p.keeper() {
							z["keeper"]++
							continue
						}
						if !b.Spill {
							z["sameStep"]++
							continue
						}
						if b.Flight == "post" {
							z["frame"]++
							continue
						}
						x := Vec{e.Spot[0], e.Spot[1]}.Sub(old[e.Actor])
						v := p.P.Sub(old[e.Actor])
						gap := x.Sub(v.Times(clamp(x.Dot(v)/max(v.Size2(), 1e-12), 0, 1))).Len()
						if gap > .45000001 || e.Spot[2] > .47000001 {
							t.Errorf("out of reach %d %d gap %.5f h %.5f", index, e.Tick, gap, e.Spot[2])
							break
						}
						z["swept"]++
						if b.rebound() && p.P.Sub(b.P).Len() > .45+(b.V.Len()+p.V.Len())*Step {
							z["reviewed"]++
						}
					}
				}
				if m.Stage != Finished {
					t.Errorf("did not finish %d", index)
				}
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, d, "chains.json", totals)
	}
}
