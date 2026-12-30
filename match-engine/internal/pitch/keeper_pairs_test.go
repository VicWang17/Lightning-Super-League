package pitch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Start both paths at the first 20 Hz sample after a real kick. The positions,
// inertia, ball and PRNG are identical. Stop on first intervention, not on the
// next scoring play. This removes changes to shot selection from the comparison.
// In-flight collisions and the old shot-specific contact rules travel with
// the version. This is a diagnostic, not a supported save conversion.
func flightOutcome(raw []byte, version string) (string, error) {
	var m Match
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", err
	}
	m.Version = version
	for range 20 * Hz {
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "added", "bounce", "post":
				continue
			case "save":
				if m.Ball.Owner == e.Actor {
					return "hold", nil
				}
				return "parry", nil
			default:
				return e.Kind, nil
			}
		}
		if m.Stage == Finished {
			return "end", nil
		}
	}
	return "", fmt.Errorf("unresolved shot at %d", m.Tick)
}

type pairedShot struct {
	Game, Tick int
	Distance   float64
	Old, New   string
}

func pairFlights(s Spec, id int, version string) ([]pairedShot, error) {
	m, err := NewReplay(s, version)
	if err != nil {
		return nil, err
	}
	var out []pairedShot
	for m.Stage != Finished {
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			if e.Kind != "shot" || m.Ball.Flight != "shot" || m.Ball.Last != e.Actor {
				continue
			}
			// Discard the past commentary in the diagnostic copies only.
			snapshot := *m
			snapshot.Events = nil
			raw, err := json.Marshal(&snapshot)
			if err != nil {
				return nil, err
			}
			a, err := flightOutcome(raw, "pitch/9")
			if err != nil {
				return nil, err
			}
			b, err := flightOutcome(raw, Version)
			if err != nil {
				return nil, err
			}
			v := m.shootingView(e.Side, Vec{e.Spot[0], e.Spot[1]})
			out = append(out, pairedShot{id, m.Tick, mm(v.distance), a, b})
		}
	}
	return out, nil
}

func TestPairedShots(t *testing.T) {
	d := studyDir(t)
	jobs := lockedStudy(t)
	for _, v := range []string{"pitch/9", Version} {
		results := make([][]pairedShot, len(jobs))
		var wg sync.WaitGroup
		for k := range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := k; i < len(jobs); i += 4 {
					rows, err := pairFlights(jobs[i], i+1, v)
					if err != nil {
						t.Error(err)
						continue
					}
					results[i] = rows
				}
			}()
		}
		wg.Wait()
		old, newer := 0, 0
		var all []pairedShot
		for _, r := range results {
			all = append(all, r...)
			for _, s := range r {
				if s.Old == "goal" {
					old++
				}
				if s.New == "goal" {
					newer++
				}
			}
		}
		raw, err := json.Marshal(all)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(d, "paired"+filepath.Base(v)+".json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		t.Logf("starting at %s releases: %d paired, goals old %d new %d", v, len(all), old, newer)
	}
}

// Held-out seeds, mirrored fixtures, all players level 12. Cross shape,
// release instructions and opponent, then move shooting mentality alone.
func TestFinishPanel(t *testing.T) {
	studyDir(t)
	_, preset := studyPresets()
	var jobs []studyJob
	add := func(label, shape string, own, rival Tactics) {
		for k := 194101; k < 194165; k++ {
			for side := range 2 {
				s := labSpec(k, side)
				teamAt(&s, side).FormationID = shape
				teamAt(&s, side).Tactics = setupLab(own)
				teamAt(&s, 1-side).Tactics = setupLab(rival)
				jobs = append(jobs, studyJob{label, k, side, s})
			}
		}
	}
	for _, shape := range []string{"F01", "F02"} {
		for _, rival := range []int{0, 1} {
			a := preset[0]
			add(fmt.Sprintf("%s.base.%d", shape, rival), shape, a, preset[rival])
			a[tempo], a[passing] = 4, 0
			add(fmt.Sprintf("%s.direct.%d", shape, rival), shape, a, preset[rival])
		}
	}
	for _, v := range []int{0, 4} {
		a := preset[0]
		a[shooting] = v
		add(fmt.Sprintf("shoot.%d", v), "F01", a, preset[0])
	}
	runStudy(t, "finish", jobs)
}
