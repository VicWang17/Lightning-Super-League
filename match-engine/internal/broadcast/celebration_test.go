package broadcast

import (
	"bytes"
	"match-engine/internal/pitch"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

// Stop the actual host during a goal celebration, resume with the spectator
// cursor, then compare the durable result to an unattended full simulation.
func TestRestartDuringCelebration(t *testing.T) {
	launch := sample()
	// The standard pitch/12 fixture is scoreless. Keep that match in
	// TestRestartDuringRecovery and exercise a scoring seed here.
	launch.Spec.Seed = 1989
	reference, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for reference.Stage != pitch.Finished && (reference.Restart == nil || reference.Restart.Celebration == nil || reference.Restart.Celebration.Scorer < 0) {
		reference.TickOnce()
	}
	if reference.Stage == pitch.Finished {
		t.Fatal("expected a goal")
	}
	scored := reference.Tick
	reference.Advance(scored + pitch.Hz)
	frame := reference.Frame()
	if frame.Ball.Kind != "net" {
		t.Fatal("missing celebration")
	}
	checkRestarts(t, launch, reference, frame)
}

// Resume once with the ball still at the attacker's feet and again during
// the resulting strike. A dropped or repeated touch changes the final bytes.
func TestRestartDuringDuel(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != pitch.Finished {
		before := m.Ball.Owner
		m.TickOnce()
		if before < 0 || m.Ball.Flight != "shot" || m.Ball.Launched != m.Tick {
			continue
		}
		at := m.Tick
		replay, err := pitch.New(launch.Spec)
		if err != nil {
			t.Fatal(err)
		}
		replay.Advance(at - 1)
		frame := replay.Frame()
		if replay.Ball.Owner != before {
			t.Fatal("changed possession before shot")
		}
		checkRestarts(t, launch, m, frame, m.Frame())
		return
	}
	t.Fatal("expected a controlled finish")
}

// No intervening public event while a player checks over his shoulder.
// Reconnect in flight and once the receiver has taken a controlling touch.
func TestRestartDuringPress(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var first pitch.Frame
	for m.Stage != pitch.Finished {
		m.TickOnce()
		c := m.Ball.Check
		if c == nil || c.Seen == 0 {
			continue
		}
		if c.Seen == m.Tick {
			first = m.Frame()
		}
		if m.Ball.Owner == c.Via && first.Tick == c.Seen && first.Tick < m.Tick {
			checkRestarts(t, launch, m, first, m.Frame())
			return
		}
	}
	t.Fatal("missing pre-reception observation")
}

func checkRestarts(t *testing.T, launch Launch, reference *pitch.Match, frames ...pitch.Frame) {
	t.Helper()
	reference.Advance(100000)
	expected, err := reference.Save()
	if err != nil {
		t.Fatal(err)
	}
	for _, speed := range []int{1, 30} {
		dir := t.TempDir()
		launch.Speed = speed
		var offset atomic.Int64
		now := func() time.Time { return time.Unix(1773333300, offset.Load()) }
		open := func() *Host {
			h, err := openAt(dir, now)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := h.Close(); err != nil {
					t.Error(err)
				}
			})
			return h
		}
		h := open()
		g, err := h.create("goal", launch)
		if err != nil {
			t.Fatal(err)
		}
		until := func(tick int) {
			t.Helper()
			rate := int64(speed * pitch.Hz)
			offset.Store((int64(tick)*int64(time.Second) + rate - 1) / rate)
			deadline := time.Now().Add(6 * time.Second)
			for g.snapshot().Frame.Tick != tick {
				if time.Now().After(deadline) {
					t.Fatalf("broadcast stalled before %d at speed %d", tick, speed)
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		seq := 0
		for _, frame := range frames {
			until(frame.Tick)
			if err = h.Close(); err != nil {
				t.Fatal(err)
			}
			h = open()
			g = h.lookup("goal")
			if g == nil || !reflect.DeepEqual(g.snapshot().Frame, frame) {
				t.Fatal("changed frame at reconnect", frame.Tick)
			}
			if seq != 0 {
				update, err := g.update(seq)
				if err != nil || len(update.Events) != frame.Seq-seq || !reflect.DeepEqual(update.Events, reference.Events[seq:frame.Seq]) {
					t.Fatal("lost, repeated or changed event", err)
				}
				if frame.Ball.Kind == "shot" && (len(update.Events) != 1 || update.Events[0].Kind != "shot" || update.Events[0].Seq != seq+1) {
					t.Fatal("lost or repeated shot")
				}
			}
			seq = frame.Seq
			t.Logf("%dx reconnected %d, cursor %d", speed, frame.Tick, seq)
		}
		until(reference.Tick)
		update, err := g.update(seq)
		if err != nil || len(update.Events) == 0 || update.Events[0].Seq != seq+1 || update.Frame.Score != reference.Score {
			t.Fatal("cursor", err)
		}
		if err = h.Close(); err != nil {
			t.Fatal(err)
		}
		final, err := Final(filepath.Join(dir, "goal.json"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := final.Save()
		if err != nil || !bytes.Equal(expected, got) {
			t.Fatal("diverged", speed, err)
		}
		t.Logf("%dx final %d, %d events", speed, reference.Tick, len(final.Events))
	}
}

func TestRestartDuringRecovery(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != pitch.Finished {
		m.TickOnce()
		if m.Restart == nil || m.Restart.Why != "throw" {
			continue
		}
		for _, p := range m.Players {
			if p.Mark > 0 && p.Strain > .1 {
				before := m.Frame()
				m.Advance(m.Restart.TakeAt + pitch.Hz)
				if m.Stage == pitch.Finished {
					t.Fatal("ended during throw")
				}
				checkRestarts(t, launch, m, before, m.Frame())
				return
			}
		}
	}
	t.Fatal("expected a marked throw with live fatigue")
}

func TestRestartDuringBreak(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	var stride pitch.Frame
	for m.Stage != pitch.Finished {
		m.TickOnce()
		c := m.Ball.Break
		if c == nil || c.Started > stride.Tick {
			stride = pitch.Frame{}
		}
		if c == nil {
			continue
		}
		if c.Drive > .45 {
			stride = m.Frame()
		}
		if stride.Tick > 0 && m.Ball.Flight == "pass" && m.Tick-m.Ball.Launched >= 4 {
			checkRestarts(t, launch, m, stride, m.Frame())
			return
		}
	}
	t.Fatal("no break with a running release")
}

func TestRestartDuringFinalTurn(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != pitch.Finished {
		m.TickOnce()
		a := m.Ball.Plan
		if a != nil && a.Turning {
			start := m.Frame()
			m.Advance(a.StrikeAt + 1)
			checkRestarts(t, launch, m, start, m.Frame())
			return
		}
	}
	t.Fatal("expected pass across the body")
}

func TestRestartDuringReplant(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != pitch.Finished {
		m.TickOnce()
		if m.Ball.PlantUntil > m.Tick {
			before := m.Frame()
			m.Advance(m.Ball.PlantUntil + 1)
			checkRestarts(t, launch, m, before, m.Frame())
			return
		}
	}
	t.Fatal("fixture never recovered from a pivot")
}

func TestRestartDuringTechnique(t *testing.T) {
	launch := sample()
	for _, kind := range []string{"spin", "push"} {
		m, err := pitch.New(launch.Spec)
		if err != nil {
			t.Fatal(err)
		}
		for m.Stage != pitch.Finished && !((kind == "spin" && m.Ball.Spin != 0) || (kind == "push" && m.Ball.Flight == "push")) {
			m.TickOnce()
		}
		if m.Stage == pitch.Finished {
			t.Fatal("no", kind)
		}
		frame := m.Frame()
		m.TickOnce()
		checkRestarts(t, launch, m, frame, m.Frame())
	}
}

func TestRestartDuringFirstContact(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != pitch.Finished && (m.Ball.Gather == nil || m.Players[m.Ball.Last].FootPhase == 0) {
		m.TickOnce()
	}
	if m.Stage == pitch.Finished {
		t.Fatal("no contested inward stroke")
	}
	frame := m.Frame()
	m.TickOnce()
	checkRestarts(t, launch, m, frame, m.Frame())
}

func TestRestartDuringReturn(t *testing.T) {
	launch := sample()
	m, err := pitch.New(launch.Spec)
	if err != nil {
		t.Fatal(err)
	}
	for m.Stage != pitch.Finished {
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			if e.Kind == "receive" && e.Flight == "push" && e.Other == e.Actor && m.Ball.Owner == e.Actor {
				frame := m.Frame()
				m.TickOnce()
				checkRestarts(t, launch, m, frame, m.Frame())
				return
			}
		}
	}
	t.Fatal("no successful knock-on")
}
