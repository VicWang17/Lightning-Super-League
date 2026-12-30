package broadcast

import (
	"match-engine/internal/pitch"
	"testing"
)

func TestRestartDuringContest(t *testing.T) {
	launch := sample()
	for _, state := range []string{"stand", "slide", "scramble", "clearance"} {
		t.Run(state, func(t *testing.T) {
			m, err := pitch.New(launch.Spec)
			if err != nil {
				t.Fatal(err)
			}
			for m.Stage != pitch.Finished {
				m.TickOnce()
				b := m.Ball
				if state == "scramble" && b.Scramble != nil || state == "clearance" && b.Flight == "clearance" || b.Attempt != nil && (state == "slide" && b.Attempt.Slide || state == "stand" && !b.Attempt.Slide) {
					frame := m.Frame()
					m.TickOnce()
					checkRestarts(t, launch, m, frame, m.Frame())
					return
				}
			}
			t.Fatal("missing live contest", state)
		})
	}
}

func TestRestartDuringRebuild(t *testing.T) {
	launch := sample()
	for k := range 8 {
		launch.Spec.Seed += int64(k)
		m, err := pitch.New(launch.Spec)
		if err != nil {
			t.Fatal(err)
		}
		for m.Stage != pitch.Finished {
			n := len(m.Events)
			m.TickOnce()
			for _, e := range m.Events[n:] {
				if e.Kind == "foul" && e.Technique != "" {
					frame := m.Frame()
					m.TickOnce()
					checkRestarts(t, launch, m, frame, m.Frame())
					return
				}
			}
		}
	}
	t.Fatal("missing live foul")
}

func TestRestartDuringLayer(t *testing.T) {
	launch := sample()
	for k := range 8 {
		launch.Spec.Seed += int64(k)
		m, err := pitch.New(launch.Spec)
		if err != nil {
			t.Fatal(err)
		}
		for m.Stage != pitch.Finished {
			m.TickOnce()
			if m.Ball.Spill {
				frame := m.Frame()
				m.TickOnce()
				checkRestarts(t, launch, m, frame, m.Frame())
				return
			}
		}
	}
	t.Fatal("missing live rebound")
}
