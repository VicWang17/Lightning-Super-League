package scorecard_test

import (
	"testing"

	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
)

func TestShotLedger(t *testing.T) {
	for _, outcome := range []string{"post_in", "post_out", "wide", "save"} {
		spec := makeSpec(84, false)
		m := syntheticMatch(t, spec)
		g := m.Teams[1].Slots[0]
		add := func(tick int, kind, flight string, side, actor, other int) {
			appendEvent(m, pitch.Event{Tick: tick, Time: tick, Stage: pitch.First, Kind: kind, Flight: flight, Side: side, Actor: actor, Other: other})
		}
		add(10, "pass", "", 0, 2, 3)
		add(23, "receive", "pass", 0, 3, 2)
		add(27, "shot", "", 0, 3, -1)
		a := &m.Teams[0].Stats
		a.Passes++
		a.Completed++
		a.Shots++
		if outcome == "post_in" || outcome == "post_out" {
			add(34, "post", "shot", 0, 3, -1)
		}
		switch outcome {
		case "post_in":
			m.Score[0]++
			a.OnTarget++
			add(35, "goal", "shot", 0, 3, -1)
		case "save":
			m.Teams[1].Stats.Saves++
			a.OnTarget++
			add(35, "save", "shot", 1, g, 3)
		default:
			add(35, "save", "claim", 1, g, 3)
		}
		add(30000, "half", "", -1, -1, -1)
		appendEvent(m, pitch.Event{Tick: 36000, Time: 30000, Stage: pitch.Second, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		out, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatal(outcome, err)
		}
		p, q, k := findPlayer(t, out, m.Players[2].ID), findPlayer(t, out, m.Players[3].ID), findPlayer(t, out, m.Players[g].ID)
		if q.Shots != 1 || q.Goals != m.Score[0] || p.Assists != q.Goals || p.KeyPasses != 1 || q.ShotsOnTarget != a.OnTarget || k.Saves != m.Teams[1].Stats.Saves {
			t.Fatal(outcome, p, q, k)
		}
		if a.OnTarget == 0 && out.Events[len(m.Events)-4].Type != "KEEPER_CLAIM" {
			t.Fatal("mislabelled keeper contact", outcome)
		}
	}
}
