package pitch

import (
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
)

// A shot after a cancelled pass belongs to that carrier only until he
// loses the ball. Do not attribute one shot to multiple abandoned turns.
type turnLog struct {
	Starts, Repeat, Cancel, Shot, Quick, Snap, Sideways, Won, Forced, Longest int
}
type switchState struct{ N, Received, Progress, Through, Pressed int }
type relayRecord struct {
	Options                                                                         [4]switchState
	Seed, Side, Width, Compact                                                      int
	Turns                                                                           [2]turnLog
	Shots, Against, HighLoss, FastAgainst, HighShot, Central, BadCover, CoveredShot int
	Checks, Replaced, Handed, Forward                                               int
	Switched, Inside, Advanced, Alone                                               int
}

func relaySpec(seed, side, w, c int) Spec {
	_, v := studyPresets()
	spec := labSpec(seed, side)
	a, b := v[0], v[1]
	a[width], b[compact] = w, c
	teamAt(&spec, side).Tactics = setupLab(a)
	teamAt(&spec, 1-side).Tactics = setupLab(b)
	return spec
}

func centralCover(m *Match, s int, at Vec) int {
	goal := m.spot(s, 0, Width/2)
	dir := goal.Sub(at).Unit()
	n := 0
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 {
			continue
		}
		p := &m.Players[i]
		d := p.P.Sub(at)
		if d.Dot(dir) > 1 && d.Sub(dir.Times(d.Dot(dir))).Len() < 4 && p.Busy <= m.Tick+5 {
			n++
		}
	}
	return n
}
func relayMeasure(m *Match, r *relayRecord, samples func(*Match, string, int)) {
	s := r.Side
	turnCount, abort, loss, wideTick := 0, 0, 0, 0
	var xc, startX float64
	var mode int
	carried := -1
	var source Vec
	var changed, open, uncovered bool
	var last, via, from, third, replaced, incoming int
	via, from, third = -1, -1, -1
	for m.Stage != Finished && m.Tick < 100000 {
		b := m.Ball
		owner, n := b.Owner, len(m.Events)
		dir := Vec{}
		if owner >= 0 {
			dir = m.Players[owner].Facing
		}
		prior := -1
		if b.Check != nil {
			prior = b.Check.Third
		}
		m.TickOnce()
		if owner >= 0 {
			a := 0
			if m.Players[owner].Side != s {
				a = 1
			}
			d := &r.Turns[a]
			if p := m.Ball.Plan; p != nil && p.Turning && b.Plan == nil {
				turnCount++
				d.Starts++
				d.Longest = max(d.Longest, turnCount)
				if turnCount > 1 {
					d.Repeat++
				}
				samples(m, "turn", 1-a)
			}
			if b.Plan != nil && b.Plan.Turning && m.Ball.Plan == nil {
				if m.Ball.Owner == owner {
					d.Cancel++
					abort = m.Tick
				}
				if m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side != m.Players[owner].Side {
					d.Won++
				}
			}
			for _, e := range m.Events[n:] {
				if e.Actor == owner && e.Kind == "shot" && abort > 0 {
					d.Shot++
					if m.Tick-abort <= 15 {
						d.Quick++
					}
					if m.Tick-abort <= 2 {
						d.Snap++
					}
					if dir.Dot(m.spot(e.Side, Length, Width/2).Sub(b.P).Unit()) < .45 {
						d.Sideways++
					}
					if m.Tick-abort <= 2 && dir.Dot(m.spot(e.Side, Length, Width/2).Sub(b.P).Unit()) < .45 {
						d.Forced++
					}
				}
			}
		}
		if owner != m.Ball.Owner {
			turnCount, abort = 0, 0
		}
		if c := m.Ball.Check; c != nil && m.Players[c.Via].Side == s && m.Ball.Owner < 0 {
			if prior < 0 {
				r.Checks++
				samples(m, "check", 1)
			} else if c.Third != prior {
				r.Replaced++
				incoming = c.Third + 1
			}
		}
		for _, e := range m.Events[n:] {
			at := Vec{e.Spot[0], e.Spot[1]}
			x := m.attacking(e.Side, at.X)
			switch e.Kind {
			case "half", "end", "throw", "goal_kick", "corner", "foul", "offside", "goal":
				loss, wideTick = 0, 0
				changed, open = false, false
				via, from, third, replaced, incoming = -1, -1, -1, 0, 0
			case "shot":
				if e.Side == s {
					r.Shots++
				} else {
					r.Against++
					if loss > 0 && m.Tick-loss <= 5*Hz {
						r.FastAgainst++
						if x > 2*Length/3 && math.Hypot(Length-x, at.Y-Width/2) < 8 {
							r.HighShot++
						}
						if !uncovered {
							r.CoveredShot++
						}
					}
				}
				loss, wideTick = 0, 0
				via, from, third = -1, -1, -1
			case "intercept", "tackle", "block", "save", "header", "miscontrol", "deflection":
				if e.Side == s {
					loss = 0
				}
				if e.Side != s && (e.Kind == "tackle" || e.Kind == "intercept") && x > 2*Length/3 {
					loss = m.Tick
					uncovered = centralCover(m, s, at) == 0
					if uncovered {
						r.BadCover++
					}
					if math.Abs(at.Y-Width/2) < 7 {
						r.Central++
					}
					r.HighLoss++
					if m.Ball.Owner == e.Actor {
						samples(m, "loss", 0)
					}
				}
				wideTick, replaced, incoming = 0, 0, 0
				via, from, third = -1, -1, -1
				changed, open = false, false
			case "pass", "chip", "cross":
				if e.Side != s {
					wideTick = 0
					changed, open = false, false
					continue
				}
				loss = 0
				if e.Actor == via && e.Other != from {
					third = e.Other
				} else {
					third = -1
				}
				source, last, incoming = at, e.Other, 0
				open = e.Other >= 0 && e.Restart == "" && changedFlank(at.Y-Width/2, m.Players[e.Other].P.Y-Width/2)
				open = open && m.Ball.Intended == last
				if open {
					mode = 0
					// Is there time to hit a ball across the press? Does
					// the weak side have a second runner if it gets there?
					if m.chaseBall(1-s, at).arrival > .50 {
						mode++
					}
					flank := m.Players[last].P
					for k, i := range m.Teams[s].Slots {
						if i < 0 || k == 0 || i == e.Actor || i == last {
							continue
						}
						z := m.Players[i].P
						if z.Sub(flank).Size2() < 11*11 && math.Abs(z.Y-Width/2)+1 < math.Abs(flank.Y-Width/2) && m.Players[i].Busy <= m.Tick+4 {
							mode += 2
							break
						}
					}
					r.Options[mode].N++
					samples(m, "switch", 1)
				}
			case "receive":
				if e.Side != s {
					wideTick = 0
					continue
				}
				loss = 0
				if e.Actor == third && e.Other == via && third >= 0 {
					if third+1 == replaced {
						r.Handed++
					}
					if x > xc+3 {
						r.Forward++
					}
				}
				via, from, xc, replaced, incoming = e.Actor, e.Other, x, incoming, 0
				if open && e.Actor == last && changedFlank(source.Y-Width/2, at.Y-Width/2) {
					r.Switched++
					carried = mode
					r.Options[mode].Received++
					if m.chaseBall(1-s, at).arrival < .5 {
						r.Options[mode].Pressed++
					}
					count, _ := m.exits(e.Actor, e.Other, at)
					if count > 0 {
						r.Options[mode].Through++
						r.Inside++
					}
					if m.chaseBall(1-s, at).arrival < .5 && count == 0 {
						r.Alone++
					}
					wideTick, startX = m.Tick, x
					changed = true
				}
				open = false
				if m.Ball.Owner == e.Actor && x < Length/2 && math.Abs(at.Y-Width/2) > 6 && m.chaseBall(1-s, at).arrival < 1.25 {
					samples(m, "flank", 1)
				}
			}
		}
		if changed && wideTick > 0 && m.Tick-wideTick <= 5*Hz && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == s && m.attacking(s, m.Ball.P.X) >= startX+5 {
			r.Advanced++
			r.Options[carried].Progress++
			changed = false
		}
	}
	if m.Stage != Finished || r.Shots != m.Teams[s].Stats.Shots || r.Against != m.Teams[1-s].Stats.Shots {
		panic("shot ledger diverged")
	}
}

func TestRelayReview(t *testing.T) {
	dir := studyDir(t)
	rows := []relayRecord{}
	start, count := 758501, 64
	if os.Getenv("LSL_EXTRA") == "1" {
		start, count = 924031, 32
	}
	for _, w := range []int{2, 4} {
		for _, c := range []int{0, 2} {
			if os.Getenv("LSL_PILOT") == "1" && (w != 4 || c != 2) {
				continue
			}
			for seed := start; seed < start+count; seed++ {
				for side := range 2 {
					rows = append(rows, relayRecord{Width: w, Compact: c, Seed: seed, Side: side})
				}
			}
		}
	}
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := worker; idx < len(rows); idx += 4 {
				r := &rows[idx]
				m, err := studyMatch(relaySpec(r.Seed, r.Side, r.Width, r.Compact))
				if err != nil {
					t.Error(err)
					return
				}
				relayMeasure(m, r, func(*Match, string, int) {})
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, dir, "live.json", rows)
		t.Log(len(rows), "completed")
	}
}

func TestRelayMovie(t *testing.T) {
	dir := studyDir(t)
	var seed, side, w, c, tick, span int
	if _, err := fmt.Sscanf(os.Getenv("LSL_MOVIE"), "%d,%d,%d,%d,%d,%d", &seed, &side, &w, &c, &tick, &span); err != nil {
		t.Skip("choose a segment")
	}
	m, err := studyMatch(relaySpec(seed, side, w, c))
	if err != nil {
		t.Fatal(err)
	}
	m.Advance(tick)
	var frames []Frame
	n := len(m.Events)
	for i := 0; i <= span; i++ {
		frames = append(frames, m.Frame())
		m.TickOnce()
	}
	writeLineRows(t, dir, "movie.json", map[string]any{"info": m.Info(), "frames": frames, "events": m.Events[n:], "tick": tick})
}

func TestRelayFocus(t *testing.T) {
	dir := studyDir(t)
	found := map[string]bool{}
	for seed := 758501; seed < 758565; seed++ {
		m, err := studyMatch(relaySpec(seed, 0, 4, 2))
		if err != nil {
			t.Fatal(err)
		}
		abort, tries := 0, 0
		for m.Stage != Finished {
			n, b := len(m.Events), m.Ball
			m.TickOnce()
			if b.Owner != m.Ball.Owner {
				tries = 0
			}
			if b.Plan != nil && b.Plan.Turning && m.Ball.Plan == nil && b.Owner == m.Ball.Owner {
				abort = m.Tick
				tries++
			}
			save := func(key string) {
				if found[key] {
					return
				}
				found[key] = true
				start := max(0, m.Tick-50)
				a, err := studyMatch(relaySpec(seed, 0, 4, 2))
				if err != nil {
					t.Fatal(err)
				}
				a.Advance(start)
				var frames []Frame
				h := len(a.Events)
				for u := 0; u <= 151; u++ {
					frames = append(frames, a.Frame())
					o := a.Ball.Owner
					if o >= 0 && (a.Ball.Plan != nil || u >= 46 && u <= 50) {
						p := a.Players[o]
						aim := a.spot(p.Side, Length, Width/2).Sub(a.Ball.P).Unit()
						t.Logf("%s %d owner %d facing %.2f foot %.2f challenge %.2f ready %d", key, a.Tick, o, p.Facing.Dot(aim), a.Ball.P.Sub(p.P).Dot(aim), a.chaseBall(1-p.Side, a.Ball.P).arrival, p.Decision-a.Tick)
					}
					a.TickOnce()
				}
				t.Log(key, seed, start)
				writeLineRows(t, dir, key+".json", map[string]any{"frames": frames, "events": a.Events[h:], "info": a.Info(), "tick": start})
			}
			for _, e := range m.Events[n:] {
				if e.Kind == "shot" && e.Side == 1 && m.Tick-abort <= 2 {
					save("instant")
				}
				if e.Kind == "intercept" && e.Side == 1 && e.Actor == m.Ball.Owner && m.attacking(1, e.Spot[0]) > Length-16 && centralCover(m, 0, m.Ball.P) == 0 {
					save("bare")
				}
			}
			if tries >= 3 {
				save("repeat")
			}
			if b.Owner != m.Ball.Owner {
				abort = 0
			}
			if len(found) == 3 {
				return
			}
		}
	}
}

// Track foul exposure independently of tactical outcomes. Identical squads
// and the same three random streams as the locked shot audit.
type closeRelease struct {
	Tick, From, To, Exits                                           int
	UnderPressure, Return, Turning, AfterTurn, Received, PlayedBack bool
	Gap                                                             float64
}
type contestRecord struct {
	Contacts                                                        []closeRelease
	Game, Seed, Version                                             int
	Fouls, Tackles, Yellow, Red, Injuries, Challenges, Shots, Goals int
	PivotAttempts, PivotInjuries, PivotRed                          int
}

func TestRelayContests(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	rows := make([]contestRecord, len(specs)*6)
	var wg sync.WaitGroup
	for job := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := job; k < len(rows); k += 4 {
				game, seed := k%len(specs), (k/len(specs))%3
				g := specs[game]
				g.Seed ^= int64(894740113 * seed)
				v := 14 + k/(3*len(specs))
				if os.Getenv("LSL_SPACE_CONTESTS") == "4" {
					v += 4
				} else if os.Getenv("LSL_SPACE_CONTESTS") == "3" {
					v += 3
				} else if os.Getenv("LSL_SPACE_CONTESTS") == "2" {
					v += 2
				} else if os.Getenv("LSL_SPACE_CONTESTS") == "1" {
					v++
				}
				m, err := NewReplay(g, fmt.Sprintf("pitch/%d", v))
				if err != nil {
					t.Error(err)
					return
				}
				r := &rows[k]
				r.Version, r.Game, r.Seed = v, game+1, seed
				turned, source := false, -1
				for m.Stage != Finished && m.Tick < 100000 {
					b := &m.Ball
					exposed := b.PlantUntil > 0 || b.Plan != nil && b.Plan.Turning
					turned = turned || exposed
					before, owner := len(m.Events), b.Owner
					var attempts, injured, red int
					if exposed {
						red = m.Teams[0].Stats.Red + m.Teams[1].Stats.Red
						injured = m.Teams[0].Stats.Injuries + m.Teams[1].Stats.Injuries
						for i := range m.Players {
							attempts += m.Players[i].Challenges
						}
					}
					m.TickOnce()
					for _, e := range m.Events[before:] {
						var c *closeRelease
						if len(r.Contacts) > 0 {
							c = &r.Contacts[len(r.Contacts)-1]
						}
						switch e.Kind {
						case "receive":
							if c != nil && c.From == e.Other && c.To == e.Actor && m.Tick-c.Tick <= 2 && e.Flight == "pass" {
								c.Received = true
							}
							source = e.Other
						case "pass", "cross", "chip":
							if c != nil && c.Received && c.To == e.Actor && c.From == e.Other && source == c.From && m.Tick-c.Tick <= 2*Hz {
								c.PlayedBack = true
							}
							at := Vec{e.Spot[0], e.Spot[1]}
							if e.Other >= 0 && e.Kind == "pass" && e.Restart == "" && m.attacking(e.Side, at.X) >= 2*Length/3 {
								q := &m.Players[e.Other]
								gap := q.P.Sub(at).Len()
								if gap <= .65+.30*q.Touch {
									n, _ := m.exits(e.Actor, e.Other, at)
									r.Contacts = append(r.Contacts, closeRelease{Tick: m.Tick, From: e.Actor, To: e.Other, Exits: n, UnderPressure: m.chaseBall(1-e.Side, at).arrival < .5, Return: source == e.Other, Turning: exposed, AfterTurn: turned, Gap: gap})
								}
							}
							source = -1
						case "tackle", "miscontrol", "save", "intercept", "block", "goal", "throw", "corner", "offside", "foul", "shot", "header":
							source = -1
						}
					}
					if owner != b.Owner {
						turned = false
					}
					if exposed {
						for i := range m.Players {
							r.PivotAttempts += m.Players[i].Challenges
						}
						r.PivotAttempts -= attempts
						r.PivotRed += m.Teams[0].Stats.Red + m.Teams[1].Stats.Red - red
						r.PivotInjuries += m.Teams[0].Stats.Injuries + m.Teams[1].Stats.Injuries - injured
					}
				}
				if m.Stage != Finished {
					t.Error("unfinished")
					return
				}
				for i := range m.Players {
					r.Challenges += m.Players[i].Challenges
				}
				for s := range 2 {
					a := m.Teams[s].Stats
					r.Fouls += a.Fouls
					r.Tackles += a.Tackles
					r.Yellow += a.Yellow
					r.Red += a.Red
					r.Injuries += a.Injuries
					r.Shots += a.Shots
					r.Goals += m.Score[s]
				}
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, dir, "contests.json", rows)
	}
}

// Reproduce the same possession, including the RNG before any options
// are ranked. The pilot build uses a test overlay from the study report.
func TestRelayLongest(t *testing.T) {
	dir := studyDir(t)
	mode := os.Getenv("LSL_TURN")
	if mode != "pilot" && mode != "replay" {
		t.Skip("see repeat.py")
	}
	path := dir + "/before-turn.json"
	if mode == "pilot" {
		m, err := studyMatch(relaySpec(758521, 1, 2, 0))
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(24605)
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Recover(raw)
	if err != nil {
		t.Fatal(err)
	}
	start := m.Tick
	owner := m.Ball.Owner
	if start != 24605 || owner < 0 || m.Ball.Plan != nil {
		t.Fatal("unexpected pilot state", start, owner)
	}
	turns, closed := 0, 0
	n := len(m.Events)
	for m.Ball.Owner == owner && m.Tick-start < 200 {
		b := m.Ball
		m.TickOnce()
		a := m.Ball.Plan
		if a == nil || !a.Turning || b.Plan != nil {
			continue
		}
		p, q := &m.Players[owner], &m.Players[a.Receiver]
		d := m.lead(p, q, m.Ball.P)
		w := m.passingWindow(p, q, m.Ball.P, d)
		if a.Loft {
			w = m.loftWindow(p, q, m.Ball.P, d)
		}
		turns++
		if m.closedTurn(p, d.point.Sub(m.Ball.P), w) {
			closed++
		}
		t.Logf("%s %d to %d lane %.3f receive %.3f block %.2f", mode, m.Tick, a.Receiver, w.lane, w.receive, m.closeBlock(p.Side, m.Ball.P, d.point.Sub(m.Ball.P)))
	}
	t.Log(mode, "turns", turns, "closed", closed, "end", m.Tick, m.Ball.Flight)
	for _, e := range m.Events[n:] {
		t.Log(e.Tick, e.Kind, e.Actor, e.Other)
	}
	if mode == "pilot" && turns != 21 || mode == "replay" && (closed > 0 || turns >= 21 || m.Ball.Owner == owner) {
		t.Fatal("unexpected sequence")
	}
}
