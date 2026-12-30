package pitch

import (
	"encoding/json"
	"testing"
)

// Select by the state before observing any subsequent play. Both branches
// start fresh as pitch/11 has no short-term load history. These are local
// comparisons of decisions, not estimators of complete match outcomes.
type lineResult struct {
	Lost, Shot, Touch, Pair, Advance, Third bool
	Metres                                  float64
}
type lineFork struct {
	Game, Tick, Side int
	Kind, Clip       string
	Old, New         lineResult
}

func playLine(t *testing.T, start *Match, v string, f lineFork, clip bool) lineResult {
	t.Helper()
	copyMatch := *start
	copyMatch.Events = nil
	raw, err := copyMatch.Save()
	if err != nil {
		t.Fatal(err)
	}
	var m Match
	if err = json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m.Version = v
	if f.Kind == "throw" && m.readsLines() {
		m.defendThrow()
	}
	var frames []Frame
	var r lineResult
	x := m.attacking(f.Side, m.Ball.P.X)
	from, to := -1, -1
	first := true
	done := false
	for n := 0; n <= 8*Hz && m.Stage != Finished; n++ {
		if clip {
			frames = append(frames, m.Frame())
		}
		if n == 8*Hz || done && !clip {
			break
		}
		seq := len(m.Events)
		m.TickOnce()
		if done {
			continue
		}
		for _, e := range m.Events[seq:] {
			switch e.Kind {
			case "bounce", "post", "added", "dribble":
				continue
			case "foul", "throw", "goal_kick", "corner", "half", "end", "offside", "goal":
				done = true
			}
			if done {
				break
			}
			if e.Side != f.Side {
				r.Lost = true
				done = true
				break
			}
			switch e.Kind {
			case "pass", "chip", "cross":
				if first {
					from, to = e.Actor, e.Other
					first = false
				}
			case "receive":
				if e.Actor == to && e.Other == from {
					r.Touch = true
				}
				if r.Touch && e.Actor == from && e.Other == to {
					r.Pair = true
				}
			case "shot":
				r.Shot = true
				done = true
			}
		}
		if !done && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == f.Side {
			at := m.attacking(f.Side, m.Ball.P.X)
			r.Metres = max(r.Metres, mm(at-x))
			r.Advance = r.Metres >= 8
			r.Third = r.Third || at > 2*Length/3
		}
	}
	if clip {
		writeLineRows(t, studyDir(t), f.Clip+v[6:]+".json", map[string]any{"frames": frames, "events": m.Events, "fixture": f.Game, "tick": f.Tick, "info": m.Info()})
	}
	return r
}
func TestLineForks(t *testing.T) {
	dir := studyDir(t)
	var rows []lineFork
	shown := map[string]bool{}
	for k, g := range lockedStudy(t) {
		if k >= 32 {
			break
		}
		m, err := NewReplay(g, "pitch/11")
		if err != nil {
			t.Fatal(err)
		}
		a := attackTrace{side: -1}
		var counts lineSample
		per := map[string]int{}
		last := -8 * Hz
		for m.Stage != Finished && m.Tick < 100000 {
			seq := len(m.Events)
			m.TickOnce()
			kind := ""
			side := -1
			for _, e := range m.Events[seq:] {
				a.event(m, e, &counts)
				switch {
				case e.Kind == "throw" && m.Restart != nil && m.Restart.Why == "throw":
					kind, side = "throw", e.Side
				case e.Kind == "receive" && a.broken == m.Tick:
					kind, side = "break", e.Side
				case e.Kind == "receive" && a.run == 2:
					kind, side = "pair", e.Side
				case e.Kind == "intercept" || e.Kind == "tackle":
					x := m.attacking(e.Side, e.Spot[0])
					if x >= Length/2 {
						continue
					}
					out := 0
					for j, i := range m.Teams[1-e.Side].Slots {
						if i >= 0 && j != 0 && m.attacking(e.Side, m.Players[i].P.X) < x-1 {
							out++
						}
					}
					if out >= 2 {
						kind, side = "counter", e.Side
					}
				}
			}
			if kind == "" || m.Tick-last < 8*Hz || per[kind] >= 12 || m.PeriodTick > Half-8*Hz || kind != "throw" && (m.Ball.Owner < 0 || m.Players[m.Ball.Owner].Side != side) {
				continue
			}
			last = m.Tick
			per[kind]++
			f := lineFork{Game: k + 1, Tick: m.Tick, Kind: kind, Side: side}
			f.Old = playLine(t, m, "pitch/11", f, false)
			f.New = playLine(t, m, Version, f, false)
			switch {
			case kind == "throw" && f.Old.Touch && f.New.Lost && !f.New.Touch:
				f.Clip = "throw"
			case kind == "break" && f.Old.Advance && !f.New.Advance && f.New.Lost:
				f.Clip = "cover"
			case kind == "counter" && f.Old.Lost && !f.Old.Advance && f.New.Metres >= 13 && !f.New.Lost:
				f.Clip = "counter"
			case kind == "pair" && f.Old.Pair && !f.New.Pair && f.New.Advance && !f.New.Lost:
				f.Clip = "pair"
			case kind == "break" && !f.Old.Advance && f.New.Advance && f.New.Shot:
				f.Clip = "risk"
			}
			if f.Clip != "" && !shown[f.Clip] {
				shown[f.Clip] = true
				t.Log(f)
				if playLine(t, m, "pitch/11", f, true) != f.Old || playLine(t, m, Version, f, true) != f.New {
					t.Fatal("video diverged")
				}
			} else {
				f.Clip = ""
			}
			rows = append(rows, f)
		}
		if m.Stage != Finished {
			t.Fatal("stalled", k)
		}
	}
	writeLineRows(t, dir, "forks.json", rows)
}
