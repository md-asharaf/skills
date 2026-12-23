package guard

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

func stateFolder() (string, error) {
	if state := os.Getenv("XDG_STATE_HOME"); state != "" {
		return filepath.Join(state, "agent-guard"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "agent-guard"), err
}

func Report(_ []string, out io.Writer) (int, error) {
	folder, err := stateFolder()
	if err != nil {
		return 2, err
	}
	counts := map[Verdict]int{}
	for _, name := range []string{"decisions.old", "decisions.jsonl"} {
		if err := count(filepath.Join(folder, name), counts); err != nil {
			return 2, err
		}
	}
	if len(counts) == 0 {
		_, err := fmt.Fprintln(out, "The guard has not refused anything yet")
		return 0, err
	}
	common := slices.SortedFunc(maps.Keys(counts), func(a, b Verdict) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a.Reason, b.Reason))
	})
	for _, verdict := range common {
		if _, err := fmt.Fprintf(out, "%5d  %-5s  %s\n", counts[verdict], verdict.Decision, verdict.Reason); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

func count(name string, counts map[Verdict]int) error {
	file, err := os.Open(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var entry logEntry
		if json.Unmarshal(lines.Bytes(), &entry) != nil || entry.Decision == "" {
			entry = logEntry{Decision: "unreadable", Reason: "damaged log line"}
		}
		counts[Verdict{entry.Decision, entry.Reason}]++
	}
	return lines.Err()
}
