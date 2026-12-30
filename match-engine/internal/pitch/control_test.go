package pitch

import (
	"bytes"
	"encoding/json"
	"testing"
)

func setting(key string, rev, x int) Request {
	return Request{key, rev, Change{Values: map[string]int{"pressing_intensity": x}}}
}

func TestDeadBallAndAnchors(t *testing.T) {
	m := match(t, 12)
	m.Advance(3 * Hz)
	if m.Restart != nil {
		t.Fatal("kickoff not taken")
	}
	first := setting("one", 0, 3)
	ack, e := m.Submit(0, first)
	if e != nil || ack.State != "pending" {
		t.Fatal(ack, e)
	}
	if _, e = m.Submit(0, setting("too-far", 1, 4)); e == nil {
		t.Fatal("accepted +2 in play")
	}
	if _, e = m.Submit(0, setting("stale", 0, 1)); e == nil {
		t.Fatal("lost edit")
	}
	if _, e = m.Submit(0, setting("one", 0, 1)); e == nil {
		t.Fatal("reused key")
	}
	if last, err := m.Submit(0, first); last != ack || err != nil {
		t.Fatal("retry changed command")
	}
	if _, e = m.Submit(0, Request{"mid", 1, Change{Values: map[string]int{"marking_strategy": 1}}}); e == nil {
		t.Fatal("midfield-only change")
	}
	second := setting("two", 1, 1)
	_, err := m.Submit(0, second)
	if err != nil || m.Teams[0].Current[press] != 2 {
		t.Fatal("changed before break", err)
	}
	m.stop(1, "free", Vec{40, 20}, 2*Hz)
	if m.Teams[0].Current[press] != 1 || m.Teams[0].Handled["one"].State != "replaced" || m.Teams[0].Handled["two"].State != "applied" {
		t.Fatal("wrong revision")
	}
	if _, e = m.Submit(0, setting("blocked", 3, 2)); e == nil {
		t.Fatal("cooldown ignored")
	}
	if _, e = m.Submit(1, setting("other", 0, 3)); e != nil {
		t.Fatal("another side must be independent", e)
	}
	m.Tick = m.Teams[0].BlockedUntil
	if _, e = m.Submit(0, setting("again", 3, 0)); e == nil {
		t.Fatal("cumulative offset")
	}
	if _, e = m.Submit(0, setting("edge", 3, 2)); e != nil {
		t.Fatal(e)
	}
	m.endPeriod()
	t0 := &m.Teams[0]
	mid := setting("mid-change", t0.Revision, 4)
	mid.Values["offside_trap"] = 2
	mid.Shape = "F04"
	if _, err = m.Submit(0, mid); err != nil {
		t.Fatal(err)
	}
	if t0.Shape != "F04" || t0.BlockedUntil != 0 {
		t.Fatal("interval not free")
	}
	m.Advance(m.Tick + Break - 1)
	if m.Stage != Interval || m.Frame().Interval != 1 {
		t.Fatal("short break")
	}
	m.TickOnce()
	if m.Stage != Second || t0.Base[press] != 4 {
		t.Fatal("wrong base")
	}
	if _, e = m.Submit(0, setting("back", t0.Revision, 2)); e == nil {
		t.Fatal("second half reverted past one notch")
	}
	if _, e = m.Submit(0, setting("notch", t0.Revision, 3)); e != nil {
		t.Fatal(e)
	}
}

func TestSubstitutionInjuryRed(t *testing.T) {
	m := match(t, 28)
	t0 := &m.Teams[0]
	// Home indices 0-7 start. 8-14 are initially unused substitutes.
	invalid := Request{"invalid", 0, Change{Subs: []Swap{{"甲1", "甲9"}, {"甲2", "甲9"}}}}
	if _, e := m.Submit(0, invalid); e == nil || t0.Count != 0 || t0.Revision != 0 {
		t.Fatal("partial double substitution")
	}
	change := Request{"sub", 0, Change{Subs: []Swap{{"甲1", "甲9"}}}}
	if _, e := m.Submit(0, change); e != nil {
		t.Fatal(e)
	}
	if t0.Count != 1 || m.Players[1].active() || !m.Players[9].active() {
		t.Fatal("invalid first substitution")
	}
	// Necessary injuries can bypass cooldown, never select a previously used player.
	m.injury(2)
	if t0.Count != 2 || t0.Slots[2] == 9 || t0.Slots[2] == 1 {
		t.Fatal("duplicate substitute")
	}
	m.injury(3)
	m.injury(4)
	if t0.Count != 3 || len(m.Frame().Actors) != 15 {
		t.Fatal("exhausted substitutions")
	}
	m.dismiss(t0.Slots[0])
	if t0.Slots[0] < 0 || len(m.Frame().Actors) != 14 || m.Players[0].Status != "red" {
		t.Fatal("dismissal")
	}
	audit(t, m)
	m.Advance(3500)
	audit(t, m)
}

func TestPlansAndNoAutonomy(t *testing.T) {
	input := pair(45)
	input.Plans[0] = []Plan{{Minute: 1, Score: "trailing", Change: Change{Subs: []Swap{{"甲1", "甲9"}}}}}
	m, e := New(input)
	if e != nil {
		t.Fatal(e)
	}
	m.Score = [2]int{0, 1}
	m.PeriodTick = 59 * Hz
	m.runPlans()
	if m.Teams[0].Count != 0 {
		t.Fatal("early trigger")
	}
	m.PeriodTick = 60 * Hz
	m.runPlans()
	if m.Teams[0].Count != 1 || m.Teams[1].Count != 0 {
		t.Fatal("plan not executed")
	}
	m.runPlans()
	if m.Teams[0].Count != 1 || m.Teams[1].Initial != m.Teams[1].Current {
		t.Fatal("unrequested adjustment")
	}
}
func TestRestoredPendingAndPublicBoundary(t *testing.T) {
	m := match(t, 421)
	m.Advance(3 * Hz)
	req := setting("only-once", 0, 1)
	if _, e := m.Submit(0, req); e != nil {
		t.Fatal(e)
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Recover(raw)
	if err != nil {
		t.Fatal(err)
	}
	if a, e := reopened.Submit(0, req); e != nil || a.State != "pending" {
		t.Fatal("lost idempotency across restart", e, a)
	}
	for _, target := range []int{350, 18000, 31900, 38000, 101000} {
		m.Advance(target)
		reopened.Advance(target)
		before, _ := m.Save()
		after, _ := reopened.Save()
		if !bytes.Equal(before, after) {
			t.Fatalf("replay diverged at %d", target)
		}
		reopened, err = Recover(after)
		if err != nil {
			t.Fatal(err)
		}
		public, _ := json.Marshal([]any{m.Info(), m.Frame(), m.Events})
		for _, secret := range []string{"pressing_intensity", "tactics_setup", "Fitness", "Stamina", "Skills", "Random", "only-once", "submitted", "Pending", "Fingerprint"} {
			if bytes.Contains(public, []byte(secret)) {
				t.Fatalf("private %s leaked", secret)
			}
		}
		if a, err := m.Since(len(m.Events)); len(a) != 0 || err != nil {
			t.Fatal("current cursor")
		}
		if _, err := m.Since(len(m.Events) + 1); err == nil {
			t.Fatal("future cursor")
		}
	}
	if _, err := Recover(raw[:len(raw)-1]); err == nil {
		t.Fatal("truncated save")
	}
}
func TestKnockout(t *testing.T) {
	m := match(t, 17)
	m.Knockout = true
	m.Stage = Second
	m.PeriodTick = Half
	m.endPeriod()
	if m.Stage != ExtraA {
		t.Fatal(m.Stage)
	}
	m.Advance(Extra - 1)
	if m.Stage != ExtraA {
		t.Fatal("missing extra time")
	}
	for m.Stage == ExtraA {
		m.TickOnce()
	}
	if m.Stage != ExtraB {
		t.Fatal(m.Stage)
	}
	m.Score = [2]int{2, 2}
	m.PeriodTick = Extra
	m.endPeriod()
	if m.Stage != Shootout {
		t.Fatal("no shootout")
	}
	if _, e := m.Submit(0, setting("late", 0, 1)); e == nil {
		t.Fatal("late command")
	}
	m.Advance(m.Tick + 10*60*Hz)
	if m.Stage != Finished || m.Winner < 0 || m.Result != "penalties" || m.Penalties[m.Winner] <= m.Penalties[other(m.Winner)] || m.Score != [2]int{2, 2} {
		t.Fatal("incorrect shootout", m.Score, m.Penalties, m.Stage)
	}
}

func TestReplaceOrderWithOriginalSettings(t *testing.T) {
	m := match(t, 12)
	m.Advance(3 * Hz)
	blank := Request{Key: "nothing", Revision: 0}
	if _, err := m.Submit(0, blank); err == nil {
		t.Fatal("first blank instruction accepted")
	}
	if _, err := m.Submit(0, setting("change", 0, 3)); err != nil {
		t.Fatal(err)
	}
	tm := &m.Teams[0]
	deadline := tm.BlockedUntil
	base := tm.Slots
	reset := Request{Key: "original", Revision: tm.Revision}
	first, err := m.Submit(0, reset)
	if err != nil || first.State != "pending" {
		t.Fatalf("restore last confirmed settings before dead ball: %v", err)
	}
	if _, err := m.Submit(0, reset); err != nil {
		t.Fatal(err)
	}
	m.stop(1, "free", Vec{40, 20}, 2*Hz)
	if tm.Slots != base || tm.Current[press] != 2 || tm.Count != 0 || tm.Pending != nil || tm.BlockedUntil != deadline || tm.Handled["change"].State != "replaced" || tm.Handled["original"].State != "applied" {
		t.Fatal("replacement changed initial settings or bypassed cooldown")
	}
	if _, err := m.Submit(0, setting("double", tm.Revision, 3)); err == nil {
		t.Fatal("lost cooldown")
	}
}
