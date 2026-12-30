package pitch

import (
	"math"
	"sync"
	"testing"
)

// A shot's first outcome can be a frame, followed by a goal. Keep
// the first interaction separate from the official scoring ledger.
type flightSample struct {
	Game, Tick, Age                       int
	Type, Outcome                         string
	Distance, Height, Pace, Spin, Lateral float64
}

func observeKicks(m *Match, game int) []flightSample {
	var samples []flightSample
	var origin, normal Vec
	var pending *flightSample
	closeFlight := func(name string) {
		if pending == nil {
			return
		}
		pending.Outcome = name
		pending.Age = m.Tick - pending.Tick
		samples = append(samples, *pending)
		pending = nil
	}
	for m.Stage != Finished && m.Tick < 100000 {
		before := len(m.Events)
		m.TickOnce()
		b := m.Ball
		for _, e := range m.Events[before:] {
			switch e.Kind {
			case "goal", "post", "block", "deflection", "intercept", "receive", "header", "offside", "miscontrol", "goal_kick", "corner", "throw", "half", "end", "tackle":
				closeFlight(e.Kind)
			case "save":
				if e.Flight == "shot" {
					closeFlight("save")
				} else {
					closeFlight("claim")
				}
			case "shot", "pass", "cross", "chip":
				closeFlight("next")
				if e.Technique == "" || e.Technique == "through" {
					continue
				}
				kind := e.Technique
				if kind == "bend" {
					kind += "_" + e.Kind
				}
				origin = Vec{e.Spot[0], e.Spot[1]}
				aim := b.V.Unit()
				normal = Vec{-aim.Y, aim.X}
				pending = &flightSample{Game: game, Tick: e.Tick, Type: kind, Spin: b.Spin, Pace: math.Hypot(b.V.Len(), b.VZ),
					Height: e.Spot[2], Distance: origin.Sub(m.spot(e.Side, Length, Width/2)).Len()}
			}
		}
		if pending != nil {
			if m.Restart != nil {
				closeFlight("dead")
				continue
			}
			if b.Gather == nil {
				pending.Height = max(pending.Height, b.Z)
				pending.Lateral = max(pending.Lateral, math.Abs(normal.Dot(b.P.Sub(origin))))
			}
		}
	}
	if m.Stage != Finished {
		panic("unfinished match")
	}
	closeFlight("end")
	return samples
}

func TestSpaceFlightLedger(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	samples := make([][]flightSample, len(specs))
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := k; i < len(specs); i += 4 {
				m, err := New(specs[i])
				if err != nil {
					t.Error(err)
					return
				}
				samples[i] = observeKicks(m, i+1)
			}
		}()
	}
	wg.Wait()
	var all []flightSample
	for _, items := range samples {
		all = append(all, items...)
	}
	if !t.Failed() {
		writeLineRows(t, dir, "kicks.json", all)
	}
}
