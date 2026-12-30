package scorecard_test

import (
	"testing"

	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
)

func TestRejectAlteredShootoutAndStopClockAtWhistle(t *testing.T) {
	for seed := int64(1); seed <= 80; seed++ {
		spec := makeSpec(seed, true)
		m, err := pitch.New(spec)
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(200000)
		if m.Result != "penalties" {
			continue
		}
		report, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatal(err)
		}
		var stop, first int
		for i, e := range m.Events {
			if e.Kind == "shootout" {
				stop = e.Tick
			}
			if e.Kind == "penalty_result" {
				first = i
				break
			}
		}
		if stop == 0 || first == 0 {
			t.Fatal("missing shootout")
		}
		for _, p := range m.Players {
			if p.OutAt < 0 && p.OnAt == 0 {
				if got := findPlayer(t, report, p.ID).Played; got != stop-pitch.Break {
					t.Fatalf("played %d want %d", got, stop-pitch.Break)
				}
			}
		}
		kick := m.Events[first]
		for _, change := range []func(*pitch.Event){
			func(e *pitch.Event) { e.PenaltyScore = nil },
			func(e *pitch.Event) { e.PenaltyScore = &[2]int{2, 0} },
			func(e *pitch.Event) { e.Actor = e.Other },
			func(e *pitch.Event) { e.Side = 1 - e.Side },
		} {
			m.Events[first] = kick
			change(&m.Events[first])
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Fatal("accepted altered kick")
			}
		}
		return
	}
	t.Fatal("missing deterministic shootout fixture")
}

func TestCannotCreatePhantomMinutesByMovingTheBreak(t *testing.T) {
	spec := makeSpec(205, false)
	m := syntheticMatch(t, spec)
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	finishSynthetic(m)
	if _, err := scorecard.Build(m, spec); err != nil {
		t.Fatal(err)
	}
	m.Events[2].Tick++
	if _, err := scorecard.Build(m, spec); err == nil {
		t.Fatal("accepted altered interval")
	}
}
