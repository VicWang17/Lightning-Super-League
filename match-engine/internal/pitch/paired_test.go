package pitch

import (
	"fmt"
	"match-engine/internal/domain"
	"testing"
)

// Each case shares its random seeds with the baseline and swaps ends. This is a
// diagnostic benchmark, not a win-rate target. Use -bench Paired -benchtime=1x.
func BenchmarkPaired(b *testing.B) {
	basic := balancedTactics()
	attack := domain.TacticalSetup{PassingStyle: 2, AttackWidth: 3, AttackTempo: 4, CrossingStrategy: 3, ShootingMentality: 4, DefensiveLineHeight: 4, PressingIntensity: 4, DefensiveCompactness: 1, MarkingStrategy: 2, OffsideTrap: 2, TacklingAggression: 3}
	for _, change := range []string{"equal", "formation", "tactics", "combined", "press", "line", "tempo", "shooting", "combined-v16", "formation-v16"} {
		b.Run(change, func(b *testing.B) {
			plan, form, opp := basic, "F01", 12
			switch change {
			case "formation":
				form = "F05"
			case "tactics":
				plan = attack
			case "combined":
				plan = attack
				form = "F05"
			case "press":
				plan.PressingIntensity = 4
			case "line":
				plan.DefensiveLineHeight = 4
			case "tempo":
				plan.AttackTempo = 4
			case "shooting":
				plan.ShootingMentality = 4
			case "combined-v16":
				plan = attack
				form = "F05"
				opp = 16
			case "formation-v16":
				form = "F05"
				opp = 16
			}
			for n := 0; n < b.N; n++ {
				var specs []Spec
				for seed := int64(80201); seed < 80265; seed++ {
					for side := 0; side < 2; side++ {
						var teams [2]domain.TeamSetup
						teams[side] = makeUniformTeam(side, 12, form, plan, nil)
						teams[1-side] = makeUniformTeam(1-side, opp, "F01", basic, nil)
						specs = append(specs, Spec{MatchID: fmt.Sprintf("paired-%d-%d", seed, side), Home: teams[0], Away: teams[1], Seed: seed})
					}
				}
				var w, d, gd, shots int
				for i, m := range runBatch(specs) {
					s := i % 2
					if m.Winner == s {
						w++
					} else if m.Winner < 0 {
						d++
					}
					gd += (1 - 2*s) * (m.HomeGoals - m.AwayGoals)
					shots += m.Shots[s] - m.Shots[1-s]
				}
				b.ReportMetric(float64(w), "wins/128")
				b.ReportMetric(float64(d), "draws/128")
				b.ReportMetric(float64(gd)/128, "GD/game")
				b.ReportMetric(float64(shots)/128, "shotDiff/game")
			}
		})
	}
}
