package pitch

import (
	"fmt"
	"testing"
)

// New seed block. Separate the components of the press, then vary the
// opponent rather than reading an interaction off the baseline matchup.
func TestPressureStudy(t *testing.T) {
	studyDir(t)
	base := fromSetup(balancedTactics())
	high := Tactics{2, 2, 3, 2, 3, 0, 4, 4, 1, 2, 2, 3}
	var jobs []studyJob
	add := func(label, form string, a, b Tactics, level int) {
		for seed := 109301; seed < 109333; seed++ {
			for side := range 2 {
				g := labSpec(seed, side)
				teamAt(&g, side).Tactics = setupLab(a)
				*teamAt(&g, 1-side) = makeUniformTeam(1-side, level, form, setupLab(b), nil)
				jobs = append(jobs, studyJob{label, seed, side, g})
			}
		}
	}
	for mask := 0; mask < 16; mask++ {
		a := base
		for bit, key := range []int{press, line, marking, offside} {
			if mask&(1<<bit) != 0 {
				a[key] = high[key]
			}
		}
		add(fmt.Sprintf("defence.%02d", mask), "F01", a, base, 12)
	}
	// Keep both the successful and unsuccessful attempts to escape.
	for i := 1; i <= 8; i++ {
		form := fmt.Sprintf("F%02d", i)
		add("high."+form, form, high, base, 12)
	}
	for _, level := range []int{14, 16} {
		add(fmt.Sprintf("base.v%d", level), "F01", base, base, level)
		add(fmt.Sprintf("high.v%d", level), "F01", high, base, level)
	}
	for _, name := range []string{"outlets", "direct", "mirror", "line", "mark", "trap", "press", "defence"} {
		a := base
		switch name {
		case "outlets":
			a[width], a[tempo], a[passing] = 4, 3, 3
		case "direct":
			a[tempo], a[passing] = 4, 0
		case "mirror":
			a = high
		case "line":
			a[line] = 4
		case "mark":
			a[marking] = 2
		case "trap":
			a[offside] = 2
		case "press":
			a[press] = 4
		case "defence":
			a[press], a[line], a[marking], a[offside] = 4, 4, 2, 2
		}
		add("high."+name, "F01", high, a, 12)
	}
	runStudy(t, "pressure", jobs)
}

// Confirm the two most promising escapes on fresh seeds against different
// opponents. Inspect absolute outcomes and advantage over ordinary buildup.
func TestBypassStudy(t *testing.T) {
	studyDir(t)
	base := fromSetup(balancedTactics())
	direct := base
	direct[passing], direct[tempo] = 0, 4
	rivals := []Tactics{base, {2, 2, 3, 2, 3, 0, 4, 4, 1, 2, 2, 3}, {1, 1, 2, 2, 2, 0, 0, 0, 2, 0, 0, 0}}
	var jobs []studyJob
	for _, form := range []string{"F01", "F02", "F07"} {
		for idx, attacking := range []Tactics{base, direct} {
			for j, rival := range rivals {
				label := form + "." + []string{"ordinary", "direct"}[idx] + "." + []string{"base", "high", "low"}[j]
				for seed := 120301; seed < 120365; seed++ {
					for side := range 2 {
						g := labSpec(seed, side)
						teamAt(&g, side).Tactics = setupLab(attacking)
						teamAt(&g, side).FormationID = form
						teamAt(&g, 1-side).Tactics = setupLab(rival)
						jobs = append(jobs, studyJob{label, seed, side, g})
					}
				}
			}
		}
	}
	runStudy(t, "bypass", jobs)
}
