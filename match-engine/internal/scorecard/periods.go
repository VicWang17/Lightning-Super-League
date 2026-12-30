package scorecard

import (
	"errors"

	"match-engine/internal/pitch"
)

// The official clock freezes during added time and breaks. Validate the
// boundaries before deriving played ticks from the monotonic event clock.
func verifyPeriods(m *pitch.Match) error {
	next := pitch.First
	interval := -1
	for i, e := range m.Events {
		switch e.Kind {
		case "start":
			if e.Stage != next {
				return errors.New("开球阶段不符")
			}
			switch next {
			case pitch.First:
				if i != 0 || e.Tick != 0 || e.Time != 0 {
					return errors.New("开球时间不符")
				}
				next = pitch.Interval
			case pitch.Second:
				if interval < 0 || e.Tick-interval != pitch.Break || e.Time != pitch.Half {
					return errors.New("中场休息时间不符")
				}
				next = pitch.ExtraA
			case pitch.ExtraA:
				if !m.Knockout || e.Time != 2*pitch.Half {
					return errors.New("加时赛开球异常")
				}
				next = pitch.ExtraB
			case pitch.ExtraB:
				if e.Time != 2*pitch.Half+pitch.Extra {
					return errors.New("加时下半场开球异常")
				}
				next = pitch.Shootout
			default:
				return errors.New("重复开球")
			}
		case "half":
			if next != pitch.Interval || e.Stage != pitch.First || e.Time != pitch.Half || e.Tick != pitch.Half+e.Added {
				return errors.New("半场结束时间不符")
			}
			interval = e.Tick
			next = pitch.Second
		case "shootout":
			if next != pitch.Shootout {
				return errors.New("点球决胜前缺少加时赛")
			}
			next = pitch.Finished
		case "end":
			if i != len(m.Events)-1 || e.Stage != pitch.Finished {
				return errors.New("意外终场")
			}
			if m.Result == "abandoned" {
				continue
			}
			want := map[string]pitch.Stage{"regular": pitch.ExtraA, "extra_time": pitch.Shootout, "penalties": pitch.Finished}
			clock := 2 * pitch.Half
			if m.Result != "regular" {
				clock += 2 * pitch.Extra
			}
			if next != want[m.Result] || e.Time != clock {
				return errors.New("终场阶段与裁决不符")
			}
		}
	}
	return nil
}
