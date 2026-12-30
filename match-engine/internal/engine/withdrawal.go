package engine

import (
	"errors"
	"match-engine/internal/domain"
	"math/rand/v2"
)

// DiagnoseWithdrawal conditions the existing contact-injury table on an
// actual forced substitution. It never rolls for another injury and does
// not consume the on-field random stream. Only for the pitch lab.
func DiagnoseWithdrawal(r *rand.Rand, player *domain.PlayerRuntime, action string) (string, int, int, error) {
	parts := CandidateParts[action]
	rates, ok := BaseInjuryRates[action]
	if !ok || len(parts) == 0 {
		return "", 0, 0, errors.New("missing contact injury table")
	}
	part, wear := "", -1.
	for _, candidate := range parts {
		if w := GetBodyWearValue(&player.BodyWear, candidate); w > wear {
			part, wear = candidate, w
		}
	}
	dist := getSeverityDistribution(min(100, wear+.5*GetBodyWearValue(&player.MatchWear, part)))
	// All three base rates have the same wear and trait multiplier, which
	// cancels in the conditional probability given a medium or major injury.
	moderate, major := rates[1]+rates[0]*dist[1], rates[2]+rates[0]*dist[2]
	if moderate+major <= 0 {
		return "", 0, 0, errors.New("zero withdrawal probability")
	}
	level := 2
	if r.Float64()*(moderate+major) < major {
		level = 3
	}
	if _, ok := RecoveryRanges[part][level]; !ok || InjuryNames[part][level] == "" {
		return "", 0, 0, errors.New("unknown recovery range")
	}
	return part, level, RandomRecoveryDays(r, part, level), nil
}
