package pitch

import (
	"fmt"
	"os"
	"testing"
)

// A short, deterministic development panel. The full confirmatory study
// uses independent seeds from the existing factor/pressure/bypass harness.
func TestSpacePanel(t *testing.T) {
	studyDir(t)
	names, presets := studyPresets()
	base, high := presets[0], presets[1]
	start, n := 131101, 12
	if os.Getenv("LSL_CONFIRM") == "1" {
		start, n = 142801, 64
	}
	var jobs []studyJob
	add := func(name string, a, b Tactics, shape string, level int) {
		for k := start; k < start+n; k++ {
			for s := range 2 {
				g := labSpec(k, s)
				teamAt(&g, s).Tactics = setupLab(a)
				teamAt(&g, s).FormationID = shape
				*teamAt(&g, 1-s) = makeUniformTeam(1-s, level, "F01", setupLab(b), nil)
				jobs = append(jobs, studyJob{name, k, s, g})
			}
		}
	}
	for idx, a := range presets[:7] {
		name := names[idx]
		add(name+"-base", a, base, "F01", 12)
		if idx >= 2 {
			add(name+"-press", a, high, "F01", 12)
		}
	}
	add("press-strong", high, base, "F01", 16)
	add("base-strong", base, base, "F01", 16)
	for _, key := range []int{marking, offside, press, line} {
		a := base
		a[key] = high[key]
		add(Key[key], a, base, "F01", 12)
	}
	for _, shape := range []string{"F01", "F02", "F07"} {
		a := base
		a[tempo], a[passing] = 4, 0
		add(fmt.Sprintf("direct.%s-press", shape), a, high, shape, 12)
	}
	runStudy(t, "panel", jobs)
}

// A sensitivity discovered while checking the compactness value of the
// attacking preset. One slider, two opponents, previously unused seeds.
func TestSpaceCompactness(t *testing.T) {
	studyDir(t)
	names, presets := studyPresets()
	var jobs []studyJob
	for _, rival := range []int{0, 1} {
		for k := 0; k <= 2; k++ {
			attacking := presets[6]
			attacking[compact] = k
			for seed := 159301; seed < 159365; seed++ {
				for side := range 2 {
					g := labSpec(seed, side)
					teamAt(&g, side).Tactics = setupLab(attacking)
					teamAt(&g, 1-side).Tactics = setupLab(presets[rival])
					jobs = append(jobs, studyJob{fmt.Sprintf("all.%d-%s", k, names[rival]), seed, side, g})
				}
			}
		}
	}
	runStudy(t, "compactness", jobs)
}
