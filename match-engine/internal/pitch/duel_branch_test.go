package pitch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Diagnostic forks only. Select old possessions ending in a shot, then
// branch two seconds earlier with identical player/ball state and RNG.
// Do not interpret this selected population as a conversion-rate sample.
type duelResult struct {
	Game, Tick, Side, Original, Shooter, Delay, Passes int
	Before, After                                      string
}

func playFork(raw []byte, version string, r shotTrace, clip bool) (duelResult, []byte, error) {
	var m Match
	var frames []Frame
	o := duelResult{Game: r.Game, Tick: r.Tick, Side: r.Side, Before: r.Result, After: "kept", Shooter: -1}
	if err := json.Unmarshal(raw, &m); err != nil {
		return o, nil, err
	}
	m.Version = version
	o.Original = m.Ball.Owner
	stop := false
	for (m.Tick <= r.Tick+2*Hz || !clip && o.Shooter >= 0 && !stop && m.Tick < r.Tick+22*Hz) && m.Stage != Finished {
		if clip {
			frames = append(frames, m.Frame())
		}
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			if stop {
				break
			}
			switch e.Kind {
			case "added", "bounce", "post":
				continue
			case "corner", "goal_kick", "throw", "offside", "foul", "half", "end", "goal":
				o.After, stop = e.Kind, true
				continue
			}
			if e.Side != r.Side {
				if o.Shooter >= 0 {
					o.After = e.Kind
				} else {
					o.After = "lost"
				}
				stop = true
			} else if o.Shooter >= 0 {
				o.After, stop = e.Kind, true
			} else if e.Kind == "shot" {
				o.Shooter, o.Delay, o.After = e.Actor, e.Tick-r.Tick, "flight"
			} else if e.Kind == "pass" || e.Kind == "cross" || e.Kind == "chip" {
				o.Passes++
			}
		}
		if !clip && stop {
			break
		}
	}
	if !clip {
		return o, nil, nil
	}
	b, err := json.Marshal(map[string]any{"frames": frames, "tick": r.Tick, "info": m.Info(), "events": m.Events, "fixture": r.Game})
	return o, b, err
}
func TestDuelBranches(t *testing.T) {
	dir := studyDir(t)
	if os.Getenv("LSL_REFERENCE") != "pitch/9" {
		t.Skip("requires pitch/9 observations")
	}
	var rows []duelResult
	seen := map[string]bool{}
	for id, g := range lockedStudy(t) {
		shots, err := traceShots(g, id+1)
		if err != nil {
			t.Fatal(err)
		}
		m, err := NewReplay(g, "pitch/9")
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range shots {
			if r.Action == "penalty" || r.Tick < 40 {
				continue
			}
			m.Advance(r.Tick - 40)
			if m.Restart != nil || m.Ball.Owner < 0 || m.Players[m.Ball.Owner].Side != r.Side {
				continue
			}
			snap := *m
			snap.Events = nil
			raw, err := json.Marshal(&snap)
			if err != nil {
				t.Fatal(err)
			}
			a, _, err := playFork(raw, "pitch/9", r, false)
			if err != nil {
				t.Fatal(err)
			}
			if a.Shooter < 0 || a.Delay != 0 {
				continue
			}
			if a.After != r.Result {
				t.Fatalf("control differs %v / %v", a, r)
			}
			b, _, err := playFork(raw, Version, r, false)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, b)
			key := ""
			if r.Goal && b.After == "lost" {
				key = "turn"
			}
			if r.Goal && (b.After == "block" || b.After == "deflection") {
				key = "screen"
			}
			if r.Goal && b.After == "save" {
				key = "stop"
			}
			if !r.Goal && b.After == "goal" && b.Passes > a.Passes {
				key = "square"
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			for label, v := range map[string]string{"Before": "pitch/9", "After": Version} {
				_, film, err := playFork(raw, v, r, true)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, key+label+".json"), film, 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Log(key, a, b)
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "branches.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("controlled", len(rows))
}

// Reproduce an actual ball that passed close to the planted leg of a
// recovering defender. Only switch versions after the old shot left the
// foot. Also log the last event chain if a period ends on a live kick.
func TestDuelIncident(t *testing.T) {
	if os.Getenv("LSL_DUEL_INCIDENT") != "1" {
		t.Skip("requires December 29 locked fixtures")
	}
	specs := lockedStudy(t)
	m, err := NewReplay(specs[5], "pitch/9")
	if err != nil {
		t.Fatal(err)
	}
	m.Advance(10297)
	if !m.Ball.isShot() {
		t.Fatal("different locked input")
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"pitch/9", Version} {
		fork, err := Recover(raw)
		if err != nil {
			t.Fatal(err)
		}
		fork.Version = v
		n := len(fork.Events)
		fork.Advance(10299)
		hit := false
		for _, e := range fork.Events[n:] {
			t.Log(v, e.Tick, e.Kind, e.Actor, e.Spot)
			if e.Kind == "deflection" && e.Actor == 1 {
				hit = true
			}
		}
		if hit != (v == Version) || fork.Ball.Owner >= 0 {
			t.Fatalf("unexpected shin response %s", v)
		}
	}
	last, err := New(specs[123])
	if err != nil {
		t.Fatal(err)
	}
	last.Advance(100000)
	for _, e := range last.Events[len(last.Events)-6:] {
		t.Log(e.Tick, e.Kind, e.Restart, e.Spot)
	}
}

// Start both branches with exactly the same spot kick. Only undo
// commitment in the control. Preserve random state and all ball motion.
func TestDuelSpotKicks(t *testing.T) {
	dir := studyDir(t)
	type spot struct {
		Seed, Side                int
		LaunchY, LaunchZ, KeeperY float64
		Path, Wait, Choice        string
	}
	var results []spot
	for seed := 233701; seed < 234725; seed++ {
		for s := range 2 {
			m, err := New(labSpec(seed, s))
			if err != nil {
				t.Fatal(err)
			}
			m.stop(s, "penalty", m.spot(s, Length-9, Width/2), 7*Hz)
			for m.Restart != nil && m.Tick < 30*Hz {
				m.TickOnce()
			}
			if !m.Ball.isShot() {
				t.Fatal("kick never taken", seed)
			}
			b := m.Ball
			k := m.Teams[1-s].Slots[0]
			g := &m.Players[k]
			row := spot{Seed: seed, Side: s, LaunchY: mm(b.V.Y), LaunchZ: mm(b.VZ), Path: "wide"}
			if in, wood := goalPath(b, Step, m.ownEnd(1-s)); in {
				row.Path = "in"
			} else if wood {
				row.Path = "wood"
			}
			raw, err := m.Save()
			if err != nil {
				t.Fatal(err)
			}
			row.Choice, err = flightOutcome(raw, Version)
			if err != nil {
				t.Fatal(err)
			}
			row.Wait = row.Choice
			if g.pose(m.Tick) == "dive" && g.Started == m.Tick {
				row.KeeperY = mm(g.V.Y)
				g.V, g.Busy, g.Started, g.Duration, g.Activity = Vec{}, 0, 0, 0, ""
				wait, err := m.Save()
				if err != nil {
					t.Fatal(err)
				}
				row.Wait, err = flightOutcome(wait, Version)
				if err != nil {
					t.Fatal(err)
				}
			}
			results = append(results, row)
		}
	}
	buf, err := json.Marshal(results)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "spot.json"), buf, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("mirrored spot kicks", len(results))
}
