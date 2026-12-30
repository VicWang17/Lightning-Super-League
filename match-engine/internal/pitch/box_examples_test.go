package pitch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Emit real frames from selected audited events for the existing Stadium.
// No additional player entry, canned trajectory or injected simulation state.
func TestBoxExamples(t *testing.T) {
	dir := studyDir(t)
	data, err := os.ReadFile(filepath.Join(dir, "box.json"))
	if err != nil {
		t.Fatal("run TestBoxAudit first", err)
	}
	var rows []boxAudit
	if err = json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	games := lockedStudy(t)
	if len(rows) != len(games) {
		t.Fatal("wrong round")
	}
	for _, name := range []string{"cutDirect", "cutGoal", "directGoal", "cutBlocked", "lost", "early", "freeHead", "clear", "goal", "screened", "hesitate", "gift", "backGoal", "backDirect", "backFirstGoal"} {
		for i, r := range rows {
			tick := r.Examples[name]
			if tick <= 0 {
				continue
			}
			m, err := studyMatch(games[i])
			if err != nil {
				t.Fatal(err)
			}
			m.Advance(tick - 2*Hz)
			var frames []Frame
			n := len(m.Events)
			end := tick + 3*Hz
			if name == "directGoal" || name == "goal" || name == "cutGoal" || name == "cutDirect" || name == "backGoal" || name == "backFirstGoal" {
				end = tick + 18*Hz
			}
			for m.Tick <= end && m.Stage != Finished {
				frames = append(frames, m.Frame())
				m.TickOnce()
			}
			raw, err := json.Marshal(map[string]any{"frames": frames, "info": m.Info(), "tick": tick, "events": m.Events[n:], "fixture": i + 1})
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
}
