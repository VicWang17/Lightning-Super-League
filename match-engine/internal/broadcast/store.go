// Package broadcast runs one authoritative simulation per trial. The API
// gateway is the sole client of this local, owner-only socket.
package broadcast

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"match-engine/internal/pitch"
)

var validID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

const format = 1

type record struct {
	Format  int
	Trial   string
	Started int64
	Speed   int
	Match   json.RawMessage
}

type envelope struct {
	Check  uint32
	Record json.RawMessage
}

// A successful rename is the commit point. If syncing the directory then
// fails, the reader must still see the new record. Retrying the same key
// after loss of the response returns the saved receipt.
func persist(dir string, r record) (committed bool, err error) {
	body, err := json.Marshal(r)
	if err != nil {
		return false, err
	}
	data, err := json.Marshal(envelope{crc32.ChecksumIEEE(body), body})
	if err != nil {
		return false, err
	}
	target := filepath.Join(dir, r.Trial+".json")
	directory, err := os.Open(dir)
	if err != nil {
		return false, err
	}
	defer directory.Close()
	tmp, err := os.CreateTemp(dir, ".checkpoint-")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return false, err
	}
	if err = os.Rename(tmp.Name(), target); err != nil {
		return false, err
	}
	return true, directory.Sync()
}

func readRecord(path string, now time.Time) (record, *pitch.Match, error) {
	var env envelope
	var r record
	data, err := os.ReadFile(path)
	if err != nil {
		return r, nil, err
	}
	if err = json.Unmarshal(data, &env); err != nil {
		return r, nil, err
	}
	if crc32.ChecksumIEEE(env.Record) != env.Check {
		return r, nil, errors.New("存档校验失败")
	}
	if err = json.Unmarshal(env.Record, &r); err != nil {
		return r, nil, err
	}
	if !validID.MatchString(r.Trial) || filepath.Base(path) != r.Trial+".json" || r.Format != format || !speedOK(r.Speed) || r.Started <= 0 {
		return r, nil, fmt.Errorf("无效的试赛存档 %s", filepath.Base(path))
	}
	m, err := pitch.Recover(r.Match)
	if err != nil {
		return r, nil, err
	}
	// A wall-clock correction must never unwind an acknowledged instruction.
	// Retain the persisted tick until the clock catches up (Advance is strictly
	// forward-only). Larger discrepancies still require operator inspection.
	const clockSlack = 500 * time.Millisecond
	if elapsed(now.Add(clockSlack), r.Started, r.Speed) < m.Tick {
		return r, nil, errors.New("主机时间早于已保存进度，检查系统时钟")
	}
	return r, m, nil
}

// Final opens one committed checkpoint without starting a host or advancing
// a tick. A result is never inferred by playing out a missing final section.
func Final(path string) (*pitch.Match, error) {
	_, m, err := readRecord(path, time.Now())
	if err != nil {
		return nil, err
	}
	if m.Stage != pitch.Finished || !pitch.Reportable(m.Version) || m.Events[len(m.Events)-1].Kind != "end" {
		return nil, errors.New("仅可结算本版本的完整终场记录")
	}
	return m, nil
}

func speedOK(v int) bool { return v >= 1 && v <= 600 }

func elapsed(now time.Time, started int64, speed int) int {
	// Even a very old archive cannot overflow the tick conversion.
	dt := min(max(now.Sub(time.Unix(0, started)), 0), 24*time.Hour)
	return int(int64(dt) * int64(speed) * pitch.Hz / int64(time.Second))
}
