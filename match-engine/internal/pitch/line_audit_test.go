package pitch

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type lineSample struct {
	Game, Repeat                                                                     int
	Chances, Shots, Inside, Goals                                                    [6]int // deep, middle, high, throw, other restart, other change
	Pairs, Flat, PairShots, FlatShots, FirstThrow, FreeThrow, MarkedThrow, LongThrow int
	Broken, MarkedBreak, OpenBreak, BreakShots, Drop, Stopped, Attempts, Actual      int
}
type attackTrace struct {
	side, kind, from, to, first, run, broken int
	start, launch, firstX                    float64
	pending, throw, flat                     bool
}

func (a *attackTrace) event(m *Match, e Event, r *lineSample) {
	switch e.Kind {
	case "pass", "chip", "cross", "shot", "tackle", "receive", "intercept", "save", "block", "deflection", "header", "miscontrol":
	default:
		return
	}
	x := m.attacking(e.Side, e.Spot[0])
	if a.side != e.Side || e.Restart != "" {
		if a.broken > 0 && m.Tick-a.broken <= 2*Hz && a.side != e.Side {
			r.Stopped++
		}
		*a = attackTrace{side: e.Side, kind: 5, first: -1}
		switch {
		case e.Restart == "throw":
			a.kind = 3
		case e.Restart != "":
			a.kind = 4
		case e.Kind == "intercept" || e.Kind == "tackle":
			a.kind = 1
			if mm(x) < Length/3 {
				a.kind = 0
			} else if mm(x) > 2*Length/3 {
				a.kind = 2
			}
		}
		r.Chances[a.kind]++
	}
	switch e.Kind {
	case "pass", "chip", "cross":
		if a.pending || e.Actor != a.to || e.Other != a.from || a.run == 0 {
			a.run = 0
			a.start = x
		}
		a.from, a.to, a.launch, a.first, a.pending, a.throw = e.Actor, e.Other, x, -1, true, e.Restart == "throw"
		if a.throw && e.Other >= 0 {
			q := &m.Players[e.Other]
			if q.P.Sub(m.Ball.P).Len() > 15 {
				r.LongThrow++
			}
			if m.countMarks(e.Side, e.Other) > 0 {
				r.MarkedThrow++
			}
			if _, gap := m.nearest(1-e.Side, q.P, -1, false); gap >= 3 {
				r.FreeThrow++
			}
		}
		if e.Restart == "" && x < Length/2 && a.broken == 0 {
			c := m.chaseBall(1-e.Side, m.Ball.P)
			if c.first >= 0 && c.arrival < .85 {
				a.first = c.first
				a.firstX = m.attacking(e.Side, m.Players[c.first].P.X)
				r.Attempts++
			}
		}
	case "receive":
		if a.pending && e.Actor == a.to && e.Other == a.from {
			a.run++
			if a.run == 4 {
				r.Pairs++
				if x-a.start < 3 {
					r.Flat++
					a.flat = true
				}
			}
			if a.throw {
				r.FirstThrow++
			}
			if a.first >= 0 && x > a.launch+4 && x > a.firstX+1 && x > m.attacking(e.Side, m.Players[a.first].P.X)+1 {
				a.broken = m.Tick
				r.Broken++
				if m.countMarks(e.Side, e.Actor) > 0 {
					r.MarkedBreak++
				}
				c := m.chaseBall(1-e.Side, Vec{e.Spot[0], e.Spot[1]})
				if c.arrival > .8 {
					r.OpenBreak++
				}
			}
		} else {
			a.run = 0
		}
		a.pending = false
	case "shot":
		r.Shots[a.kind]++
		if math.Hypot(Length-x, e.Spot[1]-Width/2) < 8 {
			r.Inside[a.kind]++
		}
		if a.broken > 0 && m.Tick-a.broken <= 8*Hz {
			r.BreakShots++
		}
		if a.flat {
			r.FlatShots++
		}
		if a.run >= 4 {
			r.PairShots++
		}
		a.pending = false
		a.run = 0
	default:
		a.pending = false
		a.run = 0
	}
}
func (m *Match) countMarks(s, j int) int {
	n := 0
	for _, i := range m.Teams[1-s].Slots {
		if i >= 0 && m.Players[i].Mark == j+1 {
			n++
		}
	}
	return n
}

func auditLines(m *Match, game, repeat int) lineSample {
	r := lineSample{Game: game, Repeat: repeat}
	a := attackTrace{side: -1}
	for m.Stage != Finished && m.Tick < 100000 {
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			a.event(m, e, &r)
			if e.Kind == "goal" && e.Side == a.side {
				r.Goals[a.kind]++
			}
		}
	}
	r.Actual = m.Score[0] + m.Score[1]
	return r
}

func TestLineAudit(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	n := 1
	if os.Getenv("LSL_CONFIRM") == "1" {
		n = 3
	}
	rows := make([]lineSample, len(specs)*n)
	var wg sync.WaitGroup
	for thread := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := thread; i < len(rows); i += 4 {
				k, a := i%len(specs), i/len(specs)
				g := specs[k]
				g.Seed ^= int64(894740113 * a)
				m, err := studyMatch(g)
				if err != nil {
					t.Error(err)
					return
				}
				rows[i] = auditLines(m, k+1, a)
				sum := 0
				for _, x := range rows[i].Shots {
					sum += x
				}
				if m.Stage != Finished || sum != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots {
					t.Error(k, sum)
					return
				}
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	writeLineRows(t, dir, "lines.json", rows)
}
func writeLineRows(t *testing.T, dir, name string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
