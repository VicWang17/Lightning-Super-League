package pitch

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Includes the private random stream, command state and complete event list.
// Compare hashes from before and after changing the replay dispatch.
func TestBoxReplay(t *testing.T) {
	dir := studyDir(t)
	file, err := os.Create(filepath.Join(dir, "replay.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	specs := lockedStudy(t)
	results := make([]string, len(specs))
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := worker; k < len(specs); k += 4 {
				s := specs[k]
				m, err := studyMatch(s)
				if err != nil {
					t.Error(err)
					return
				}
				m.Advance(100000)
				raw, err := m.Save()
				if err != nil || m.Stage != Finished {
					t.Error(k, err)
					return
				}
				results[k] = fmt.Sprintf("%03d %s %x\n", k+1, m.Version, sha256.Sum256(raw))
			}
		}()
	}
	wg.Wait()
	for _, row := range results {
		if _, err = file.WriteString(row); err != nil {
			t.Fatal(err)
		}
	}
}
