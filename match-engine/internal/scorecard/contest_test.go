package scorecard_test

import (
	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
	"testing"
)

func TestContestLedger(t *testing.T) {
	for _, owner := range []int{2, 3, 15, -1} {
		spec := makeSpec(84, false)
		m := syntheticMatch(t, spec)
		m.Players[2].Challenges++
		appendEvent(m, pitch.Event{Tick: 10, Time: 10, Stage: pitch.First, Kind: "clearance", Actor: 4, Other: -1})
		m.Teams[0].Stats.Clearances++
		appendEvent(m, pitch.Event{Tick: 99, Time: 99, Stage: pitch.First, Kind: "poke", Technique: "slide", Actor: 2, Other: 15})
		win := owner == 2 || owner == 3
		if win {
			appendEvent(m, pitch.Event{Tick: 120, Time: 120, Stage: pitch.First, Kind: "tackle", Flight: "poke", Actor: 2, Other: 15})
			m.Teams[0].Stats.Tackles++
		}
		if owner >= 0 {
			appendEvent(m, pitch.Event{Tick: 120, Time: 120, Stage: pitch.First, Kind: "receive", Flight: "loose", Side: m.Players[owner].Side, Actor: owner, Other: -1})
		} else {
			appendEvent(m, pitch.Event{Tick: 120, Time: 120, Stage: pitch.First, Kind: "throw", Side: 1, Actor: -1, Other: -1})
		}
		appendEvent(m, pitch.Event{Tick: 30000, Time: 30000, Stage: pitch.First, Kind: "half", Side: -1, Actor: -1, Other: -1})
		appendEvent(m, pitch.Event{Tick: 36000, Time: 30000, Stage: pitch.Second, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		out, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatal(err)
		}
		p := findPlayer(t, out, m.Players[2].ID)
		q := findPlayer(t, out, m.Players[15].ID)
		c := findPlayer(t, out, m.Players[4].ID)
		touches := 1
		if owner == 2 {
			touches++
		}
		if p.Tackles != 1 || (p.TacklesWon == 1) != win || p.Touches != touches || (q.Turnovers == 1) != win || c.Clearances != 1 || c.Passes != 0 || out.Stats["clearances_home"] != 1 {
			t.Fatal(owner, p, q, c)
		}
		if win {
			m.Events[4].Side = 1
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Error("accepted credit without same-side recovery")
			}
			m.Events[4].Side = 0
			m.Events[2].Other = 16
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Error("accepted unrelated tackle")
			}
		}
	}
}

func TestLayerCredit(t *testing.T) {
	for _, kind := range []string{"save", "block", "deflection", "claim"} {
		for _, actor := range []int{0, 4, 15} {
			spec := makeSpec(84, false)
			m := syntheticMatch(t, spec)
			appendEvent(m, pitch.Event{Tick: 10, Time: 10, Stage: pitch.First, Kind: "shot", Side: 1, Actor: 16, Other: -1})
			m.Teams[1].Stats.Shots++
			first := pitch.Event{Tick: 14, Time: 14, Stage: pitch.First, Kind: kind, Flight: "shot", Actor: 2, Other: 16}
			if kind == "block" {
				m.Teams[0].Stats.Interceptions++
			}
			if kind == "save" || kind == "claim" {
				first.Actor = 0
				if kind == "claim" {
					first.Kind = "save"
					first.Flight = "claim"
				} else {
					m.Teams[0].Stats.Saves++
					m.Teams[1].Stats.OnTarget++
				}
			}
			appendEvent(m, first)
			appendEvent(m, pitch.Event{Tick: 20, Time: 20, Stage: pitch.First, Kind: "miscontrol", Side: 1, Actor: 17, Other: first.Actor, Flight: "loose"})
			appendEvent(m, pitch.Event{Tick: 28, Time: 28, Stage: pitch.First, Kind: "receive", Flight: "loose", Side: m.Players[actor].Side, Actor: actor, Other: -1, Technique: "rebound"})
			appendEvent(m, pitch.Event{Tick: 30000, Time: 30000, Stage: pitch.First, Kind: "half", Side: -1, Actor: -1, Other: -1})
			appendEvent(m, pitch.Event{Tick: 36000, Time: 30000, Stage: pitch.Second, Kind: "start", Side: 1, Actor: 19, Other: -1})
			finishSynthetic(m)
			out, err := scorecard.Build(m, spec)
			if err != nil {
				t.Fatal(kind, actor, err)
			}
			gather := findPlayer(t, out, m.Players[actor].ID)
			original := findPlayer(t, out, m.Players[first.Actor].ID)
			shooter := findPlayer(t, out, m.Players[16].ID)
			if gather.Interceptions != 0 || gather.Touches == 0 || original.Turnovers != 0 || (original.Saves == 1) != (kind == "save") || (original.Blocks == 1) != (kind == "block") || (shooter.ShotsOnTarget == 1) != (kind == "save") {
				t.Fatal(kind, actor, gather, original, shooter)
			}
			m.Events[4].Other = first.Actor
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Fatal("accepted double credit")
			}
			m.Events[4].Other = -1
			m.Events[4].Flight = "pass"
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Fatal("credited a delivery as a rebound")
			}
			m.Events[4].Flight = "loose"
			m.Events[2].Kind = "miscontrol"
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Fatal("accepted invented rebound")
			}
		}
	}
}
