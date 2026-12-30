package scorecard_test

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"

	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
)

func TestFirstTimeAccounting(t *testing.T) {
	for _, lost := range []bool{false, true} {
		spec := makeSpec(84, false)
		m := syntheticMatch(t, spec)
		appendEvent(m, pitch.Event{Tick: 10, Time: 10, Stage: pitch.First, Kind: "pass", Actor: 2, Other: 3})
		m.Teams[0].Stats.Passes++
		if lost {
			appendEvent(m, pitch.Event{Tick: 23, Time: 23, Stage: pitch.First, Kind: "miscontrol", Flight: "pass", Actor: 3, Other: 2})
			appendEvent(m, pitch.Event{Tick: 32, Time: 32, Stage: pitch.First, Kind: "intercept", Flight: "loose", Actor: 15, Other: 3, Side: 1})
			m.Teams[1].Stats.Interceptions++
		} else {
			appendEvent(m, pitch.Event{Tick: 23, Time: 23, Stage: pitch.First, Kind: "receive", Flight: "pass", OneTouch: true, Actor: 3, Other: 2})
			appendEvent(m, pitch.Event{Tick: 23, Time: 23, Stage: pitch.First, Kind: "pass", Actor: 3, Other: 4})
			appendEvent(m, pitch.Event{Tick: 36, Time: 36, Stage: pitch.First, Kind: "receive", Flight: "pass", Actor: 4, Other: 3})
			m.Teams[0].Stats.Passes++
			m.Teams[0].Stats.Completed = 2
		}
		appendEvent(m, pitch.Event{Tick: 30000, Time: 30000, Stage: pitch.First, Kind: "half", Side: -1, Actor: -1, Other: -1})
		appendEvent(m, pitch.Event{Tick: 36000, Time: 30000, Stage: pitch.Second, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		out, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatal(err)
		}
		a, b := findPlayer(t, out, m.Players[2].ID), findPlayer(t, out, m.Players[3].ID)
		if b.Touches != 1 {
			t.Fatal("wrong contact count", b.Touches)
		}
		if lost {
			if a.PassesWon != 0 || b.Passes != 0 || b.Turnovers != 1 {
				t.Fatal("lost touch credited")
			}
		} else {
			if a.PassesWon != 1 || b.PassesWon != 1 || b.Passes != 1 {
				t.Fatal("missing pass credit")
			}
			m.Events[3].Tick++
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Fatal("accepted mismatched one-touch pass")
			}
		}
	}
}

// Cross-check engine counters against the individual event ledger.
func TestFirstTouchRound(t *testing.T) {
	src := os.Getenv("LSL_ROUND")
	if src == "" {
		t.Skip("needs isolated round")
	}
	f, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n, passes, completed, events, first, loose := 0, 0, 0, 0, 0, 0
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		n++
		var spec pitch.Spec
		if err = json.Unmarshal(lines.Bytes(), &spec); err != nil {
			t.Fatal(err)
		}
		m, err := pitch.New(spec)
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(100000)
		r, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatalf("fixture %d: %v", n, err)
		}
		for _, p := range r.Players {
			passes += p.Passes
			completed += p.PassesWon
		}
		events += len(r.Events)
		for _, e := range m.Events {
			if e.OneTouch {
				first++
			}
			if e.Kind == "miscontrol" {
				loose++
			}
		}
	}
	if n != 128 || lines.Err() != nil || first == 0 || loose == 0 {
		t.Fatal(n, lines.Err(), first, loose)
	}
	t.Logf("%d fixtures, %d events, %d/%d completed, %d first time, %d loose", n, events, completed, passes, first, loose)
}

func TestFirstShotLedger(t *testing.T) {
	for _, flight := range []string{"pass", "chip", "cross"} {
		spec := makeSpec(84, false)
		m := syntheticMatch(t, spec)
		appendEvent(m, pitch.Event{Tick: 10, Time: 10, Stage: pitch.First, Kind: flight, Actor: 2, Other: 3})
		m.Teams[0].Stats.Passes++
		appendEvent(m, pitch.Event{Tick: 23, Time: 23, Stage: pitch.First, Kind: "receive", Flight: flight, OneTouch: true, Actor: 3, Other: 2})
		m.Teams[0].Stats.Completed++
		appendEvent(m, pitch.Event{Tick: 23, Time: 23, Stage: pitch.First, Kind: "shot", Actor: 3, Other: -1})
		m.Teams[0].Stats.Shots++
		m.Teams[0].Stats.OnTarget++
		m.Score[0]++
		appendEvent(m, pitch.Event{Tick: 30, Time: 30, Stage: pitch.First, Kind: "goal", Flight: "shot", Actor: 3, Other: -1})
		appendEvent(m, pitch.Event{Tick: 30000, Time: 30000, Stage: pitch.First, Kind: "half", Side: -1, Actor: -1, Other: -1})
		appendEvent(m, pitch.Event{Tick: 36000, Time: 30000, Stage: pitch.Second, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		out, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatal(err)
		}
		a, b := findPlayer(t, out, m.Players[2].ID), findPlayer(t, out, m.Players[3].ID)
		if a.PassesWon != 1 || a.KeyPasses != 1 || a.Assists != 1 || b.Touches != 1 || b.Shots != 1 || b.Goals != 1 || b.Passes != 0 {
			t.Fatalf("%s ledger: %+v %+v", flight, a, b)
		}
		m.Version = "pitch/7"
		if _, err = scorecard.Build(m, spec); err == nil {
			t.Fatal("old broadcast accepted direct shot")
		}
		m.Version = pitch.Version
		m.Events[1].Other = 4
		if _, err = scorecard.Build(m, spec); err == nil {
			t.Fatal("credited another player's pass")
		}
		m.Events[1].Other = 3
		m.Events[3].Spot[1]++
		if _, err = scorecard.Build(m, spec); err == nil {
			t.Fatal("accepted two locations for one contact")
		}
	}
}

func TestPushLedger(t *testing.T) {
	for _, winner := range []int{3, 4, 15} {
		spec := makeSpec(84, false)
		m := syntheticMatch(t, spec)
		add := func(time int, kind, flight string, a, b, side int) {
			appendEvent(m, pitch.Event{Tick: time, Time: time, Stage: pitch.First, Kind: kind, Flight: flight, Actor: a, Other: b, Side: side})
		}
		add(10, "pass", "", 2, 3, 0)
		add(22, "receive", "pass", 3, 2, 0)
		m.Teams[0].Stats.Passes++
		m.Teams[0].Stats.Completed++
		add(33, "dribble", "push", 3, -1, 0)
		if winner == 15 {
			add(48, "intercept", "push", 15, 3, 1)
			m.Teams[1].Stats.Interceptions++
		} else {
			add(48, "receive", "push", winner, 3, 0)
			add(57, "shot", "", winner, -1, 0)
			m.Teams[0].Stats.Shots++
			m.Teams[0].Stats.OnTarget++
			m.Score[0]++
			add(65, "goal", "shot", winner, -1, 0)
		}
		appendEvent(m, pitch.Event{Tick: 30000, Time: 30000, Stage: pitch.First, Kind: "half", Side: -1, Actor: -1, Other: -1})
		appendEvent(m, pitch.Event{Tick: 36000, Time: 30000, Stage: pitch.Second, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		out, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatal(err)
		}
		a, b := findPlayer(t, out, m.Players[2].ID), findPlayer(t, out, m.Players[3].ID)
		if b.Passes != 0 || b.PassesWon != 0 || a.PassesWon != 1 || b.Dribbles != 1 || b.Assists != 0 || (winner == 3) != (a.Assists == 1) || (winner == 3) != (b.DribblesWon == 1) || (winner == 15) != (b.Turnovers == 1) {
			t.Fatal("incorrect dribble or provider", winner, a, b)
		}
		if winner == 3 {
			m.Events[4].Other = 4
			if _, err = scorecard.Build(m, spec); err == nil {
				t.Fatal("accepted different dribbler")
			}
		}
	}
}
