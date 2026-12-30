package pitch

import "match-engine/internal/engine"

// Reuse the roster's quality decoder once at kickoff. Trial coefficients
// modify a local action only, never a team's score or result directly.
type Skills map[string]float64

func loadSkills(input []string) Skills {
	if len(input) == 0 {
		return nil
	}
	out := Skills{}
	for _, skill := range engine.ParseSkills(input) {
		out[skill.Name] = max(out[skill.Name], [4]float64{.6, .8, 1, 1.3}[skill.Quality])
	}
	return out
}

func (p *Player) accuracy(distance float64, wide, lofted bool) float64 {
	ability := p.Pass
	if wide {
		ability = p.Cross
	}
	if distance >= 17 {
		ability += .10 * p.Skills["长传调度"]
	} else if !lofted {
		ability += .08 * p.Skills["手术刀传球"]
	}
	return min(1, ability*p.power())
}

func (p *Player) finishing(distance float64, penalty bool) float64 {
	ability := p.Finish*.65 + p.Strike*.35
	if penalty {
		ability += .11 * p.Skills["点球专家"]
	} else if distance >= 14 {
		ability += .12 * p.Skills["远射重炮"]
	} else if distance <= 6 {
		ability += .08 * p.Skills["抢点专家"]
	}
	return min(1, ability*p.power())
}
