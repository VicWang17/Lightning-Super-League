package pitch

import (
	"fmt"
	"math"
	"testing"
)

// Test-only interventions after an ordinary controlled reception. No change
// to trap, possession, stats, player speed or the match decision functions.
// A commitment can be tackled or go offside before the strike.
func planOutlet(m *Match, from, via int, trial string) bool {
	p, b := &m.Players[via], &m.Ball
	s := p.Side
	if p.keeper() || p.Busy > m.Tick || b.Plan != nil || m.Restart != nil || m.attacking(s, p.P.X) > Length*2/3 {
		return false
	}
	_, gap := m.nearest(1-s, p.P, -1, true)
	j := -1
	loft := false
	if trial != "switch" && gap <= 2.7 {
		j, _ = thirdCandidate(m, from, via)
		if j >= 0 && p.Facing.Dot(m.Players[j].P.Sub(b.P).Unit()) < 0 {
			j = -1
		}
	}
	if trial != "relay" && j < 0 {
		j = farCandidate(m, via)
		if j < 0 || j == from {
			return false
		}
		q := &m.Players[j]
		route := m.lead(p, q, b.P)
		delta := route.point.Sub(b.P)
		if delta.X*m.SideSign(s) < 0 || delta.Unit().Dot(p.Facing) < 0 {
			return false
		}
		ground := m.passingWindow(p, q, b.P, route)
		if min(ground.receive, ground.lane) < 0 {
			air := m.loftWindow(p, q, b.P, route)
			if min(air.receive, air.lane) < 0 {
				return false
			}
			loft = true
		}
	}
	if j < 0 {
		return false
	}
	dest := m.lead(p, &m.Players[j], b.P).point
	turn := 1 - clamp(dest.Sub(b.P).Unit().Dot(p.Facing), -1, 1)
	// Use pitch/6's planting time plus one scan. This is not a promise
	// that all of these passes are desirable, or a first-touch mechanic.
	delay := 4 + int(math.Ceil((.31-.14*p.Pass+.07*turn)*Hz))
	b.Plan = &Release{j, m.Tick + delay, dest, loft, false, false}
	return true
}

// A 2x2 comparison with independent seeds under both a high press
// and a balanced opponent. Reverse the home side at each seed.
func TestOutletPolicy(t *testing.T) {
	dir := studyDir(t)
	names, presets := studyPresets()
	var jobs []studyJob
	trials := map[string]string{}
	for _, rival := range []int{0, 1} {
		for _, trial := range []string{"reference", "relay", "switch", "both"} {
			label := fmt.Sprintf("%s-%s", trial, names[rival])
			if trial != "reference" {
				trials[label] = trial
			}
			for seed := 167901; seed < 167965; seed++ {
				for s := range 2 {
					g := labSpec(seed, s)
					teamAt(&g, s).Tactics = setupLab(presets[2])
					teamAt(&g, 1-s).Tactics = setupLab(presets[rival])
					jobs = append(jobs, studyJob{label, seed, s, g})
				}
			}
		}
	}
	runRouteAudit(t, dir, jobs, "policies", trials)
}

// Held-out short-passing alternatives. Keep the passing and finishing
// instructions fixed. Replicate the direct escape against both a low block
// and a high press so the tactical cost is measurable.
func TestBuildupChoices(t *testing.T) {
	dir := studyDir(t)
	names, a := studyPresets()
	var jobs []studyJob
	for _, rival := range []int{1, 4} {
		for _, arm := range []string{"short", "short.wide", "short.quick", "short.both", "short.both.F02", "base.F02", "direct.F02"} {
			tactic, shape := a[2], "F01"
			switch arm {
			case "short.wide":
				tactic[width] = 4
			case "short.quick":
				tactic[tempo] = 4
			case "short.both", "short.both.F02":
				tactic[width], tactic[tempo] = 4, 4
				if arm == "short.both.F02" {
					shape = "F02"
				}
			case "base.F02", "direct.F02":
				tactic, shape = a[0], "F02"
				if arm == "direct.F02" {
					tactic[tempo], tactic[passing] = 4, 0
				}
			}
			for seed := 180701; seed < 180733; seed++ {
				for s := range 2 {
					g := labSpec(seed, s)
					teamAt(&g, s).Tactics = setupLab(tactic)
					teamAt(&g, s).FormationID = shape
					teamAt(&g, 1-s).Tactics = setupLab(a[rival])
					jobs = append(jobs, studyJob{arm + "-" + names[rival], seed, s, g})
				}
			}
		}
	}
	runRouteAudit(t, dir, jobs, "choices", nil)
}
