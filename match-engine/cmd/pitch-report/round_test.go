package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"match-engine/internal/broadcast"
	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
	"os"
	"path/filepath"
	"testing"
)

// A published accelerated fixture must match a fresh uninterrupted step
// from the same locked input, including the random stream and every event.
func TestBroadcastMatchesOffline(t *testing.T) {
	file, dir, key := os.Getenv("LSL_ROUND"), os.Getenv("LSL_TRIAL_DIR"), os.Getenv("LSL_TRIAL_PREFIX")
	if file == "" || dir == "" || key == "" {
		t.Skip("requires a complete local round")
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	version := ""
	games, events, goals := 0, 0, 0
	for scan.Scan() {
		games++
		var spec pitch.Spec
		if err = json.Unmarshal(scan.Bytes(), &spec); err != nil {
			t.Fatal(err)
		}
		match, err := broadcast.Final(filepath.Join(dir, fmt.Sprintf("%s-%03d.json", key, games)))
		if err != nil {
			t.Fatalf("%d: %s", games, err)
		}
		if version != "" && match.Version != version {
			t.Fatal("mixed simulation versions")
		}
		version = match.Version
		other, err := pitch.NewReplay(spec, match.Version)
		if err != nil {
			t.Fatal(err)
		}
		other.Advance(100000)
		raw, err := match.Save()
		if err != nil {
			t.Fatal(err)
		}
		expected, err := other.Save()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(raw, expected) {
			for k := 0; k < min(len(raw), len(expected)); k++ {
				if raw[k] != expected[k] {
					t.Logf("first differing byte %d: %s vs %s", k, raw[max(0, k-30):min(k+30, len(raw))], expected[max(0, k-30):min(k+30, len(expected))])
					break
				}
			}
			t.Fatalf("fixture %d diverged at %d vs %d, identical input: %t", games, match.Tick, other.Tick, other.InputDigest == match.InputDigest)
		}
		if _, err = scorecard.Build(match, spec); err != nil {
			t.Fatalf("game %d: %s", games, err)
		}
		events += len(match.Events)
		goals += match.Score[0] + match.Score[1]
	}
	if scan.Err() != nil || games != 128 {
		t.Fatal(games, scan.Err())
	}
	t.Logf("%s: %d fixtures, %d events, %d goals. Broadcast, offline and signed-off results agree.", version, games, events, goals)
}
