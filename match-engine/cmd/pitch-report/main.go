// Command pitch-report joins trusted kickoff specs with a completed local round.
// It cannot start, simulate, advance or write a match. Consumers must check
// the exit status before posting ANY of the JSON lines in stdout.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"match-engine/internal/broadcast"
	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
	"os"
	"path/filepath"
	"regexp"
)

func project(dir, group string, input io.Reader, output io.Writer) error {
	if dir == "" || !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,42}$").MatchString(group) {
		return errors.New("invalid directory or group")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	pattern := regexp.MustCompile("^" + group + "-[0-9]{3}\\.json$")
	count := 0
	for _, entry := range entries {
		if pattern.MatchString(entry.Name()) {
			if !entry.Type().IsRegular() {
				return fmt.Errorf("not a regular checkpoint %s", entry.Name())
			}
			count++
		}
	}
	scan := bufio.NewScanner(input)
	scan.Buffer(make([]byte, 65536), 4<<20)
	enc := json.NewEncoder(output)
	version := ""
	seen := map[string]bool{}
	for scan.Scan() {
		var spec pitch.Spec
		if err := json.Unmarshal(scan.Bytes(), &spec); err != nil {
			return err
		}
		if spec.MatchID == "" || seen[spec.MatchID] || len(seen) >= count {
			return errors.New("duplicate or unpaired fixture")
		}
		seen[spec.MatchID] = true
		name := fmt.Sprintf("%s-%03d.json", group, len(seen))
		game, err := broadcast.Final(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if version != "" && game.Version != version {
			return fmt.Errorf("%s: mixed simulation versions", name)
		}
		version = game.Version
		result, err := scorecard.Build(game, spec)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if result.Resolution == "abandoned" {
			return fmt.Errorf("%s: 需先裁定中止比赛的计分规则", name)
		}
		if err := enc.Encode(result); err != nil {
			return err
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if count == 0 || len(seen) != count {
		return errors.New("incomplete fixture group")
	}
	return nil
}
func main() {
	dir := flag.String("dir", "", "local checkpoint directory")
	group := flag.String("group", "", "ordered round name")
	flag.Parse()
	if err := project(*dir, *group, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
