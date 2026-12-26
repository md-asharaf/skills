package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const gateUsage = "usage: agent-standards review-gate id|check|record --report <file>"

var (
	reviewedPaths = []string{
		"agentic-engineering-standard/enforcement/", "agentic-engineering-standard/scripts/", "agentic-engineering-standard/tools/",
		"agentic-engineering-standard/agents/", ".github/",
	}
	blockerWord = regexp.MustCompile(`(?i)blocker`)
	noBlockers  = regexp.MustCompile(`(?i)^\W*blockers\W*:\W*0\W*$`)
	reviewedID  = regexp.MustCompile(`(?im)^\W*reviewed\W*:\W*([0-9a-f]{16})\W*$`)
)

type record struct {
	Changes []string `json:"changes"`
	Report  string   `json:"report"`
}

func Gate(args []string, out io.Writer) (int, error) {
	if len(args) == 0 || args[0] == "record" && (len(args) != 3 || args[1] != "--report") || args[0] != "record" && len(args) > 1 {
		return 2, errors.New(gateUsage)
	}
	changes, err := stagedChanges()
	if err != nil {
		return 1, err
	}
	if args[0] == "check" {
		return checkReviewed(changes)
	}
	if len(changes) == 0 {
		return 1, fmt.Errorf("review-gate: no changes that need a review are staged")
	}
	switch args[0] {
	case "id":
		_, err := fmt.Fprintln(out, reviewID(changes))
		return 0, err
	case "record":
		return saveRecord(changes, args[2], out)
	}
	return 2, errors.New(gateUsage)
}

func git(root string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = root
	var problem bytes.Buffer
	command.Stderr = &problem
	answer, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(problem.String()))
	}
	return string(answer), nil
}

func stagedChanges() ([]string, error) {
	listing, err := git("", "diff", "--cached", "--raw", "-z", "--no-abbrev", "--no-renames", "--no-relative", "--ignore-submodules=none")
	if err != nil {
		return nil, err
	}
	var changes []string
	fields := strings.Split(listing, "\x00")
	for index := 0; index+1 < len(fields); index += 2 {
		name := fields[index+1]
		if needsReview(name) {
			changes = append(changes, fields[index]+"\t"+name)
		}
	}
	slices.Sort(changes)
	return changes, nil
}

func needsReview(name string) bool {
	isRuleText := strings.Contains(name, "/") && strings.HasSuffix(name, ".md")
	return isRuleText || slices.ContainsFunc(reviewedPaths, func(start string) bool { return strings.HasPrefix(name, start) })
}

func reviewID(changes []string) string {
	sum := sha256.Sum256([]byte(strings.Join(changes, "\x00")))
	return hex.EncodeToString(sum[:])[:16]
}

func recordsFolder() (string, error) {
	common, err := git("", "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Join(strings.TrimSpace(common), "gate-reviews"), err
}

func reviewedChanges() ([]string, error) {
	folder, err := recordsFolder()
	if err != nil {
		return nil, err
	}
	places, err := filepath.Glob(filepath.Join(folder, "*.json"))
	if err != nil {
		return nil, err
	}
	var changes []string
	for _, place := range places {
		data, err := os.ReadFile(place)
		var saved record
		if err != nil || json.Unmarshal(data, &saved) != nil || saved.Changes == nil {
			return nil, fmt.Errorf("review-gate: unreadable record %s; remove it and record that review again", place)
		}
		for _, change := range saved.Changes {
			changes = append(changes, change, hexName(change))
		}
	}
	return changes, nil
}

func hexName(change string) string { return hex.EncodeToString([]byte(change)) }

func checkReviewed(changes []string) (int, error) {
	if len(changes) == 0 {
		return 0, nil
	}
	reviewed, err := reviewedChanges()
	if err != nil {
		return 1, err
	}
	var missing []string
	for _, change := range changes {
		if !slices.Contains(reviewed, change) && !slices.Contains(reviewed, hexName(change)) {
			_, name, _ := strings.Cut(change, "\t")
			missing = append(missing, "  "+strings.ToValidUTF8(name, "?"))
		}
	}
	if len(missing) == 0 {
		return 0, nil
	}
	return 1, fmt.Errorf("review-gate: these staged files have no recorded review of this exact change:\n%s\nStage the change, have `standards-reviewer` review it, then run `agent-standards review-gate record --report <file>`", strings.Join(missing, "\n"))
}

func reportProblem(report, wanted string) string {
	count := 0
	for line := range strings.Lines(strings.ReplaceAll(report, "_", "")) {
		if !blockerWord.MatchString(line) {
			continue
		}
		count++
		if !noBlockers.MatchString(strings.TrimRight(line, "\r\n")) {
			count = 0
			break
		}
	}
	if count == 0 {
		return "the report must state `Blockers: 0` on its own line and not mention blockers anywhere else"
	}
	found := reviewedID.FindAllStringSubmatch(report, -1)
	if len(found) == 0 || slices.ContainsFunc(found, func(match []string) bool { return !strings.EqualFold(match[1], wanted) }) {
		return "the report must contain `Reviewed: " + wanted + "`, the id of the changes staged now"
	}
	return ""
}

func saveRecord(changes []string, reportFile string, out io.Writer) (int, error) {
	report, err := os.ReadFile(reportFile)
	if err != nil {
		return 1, err
	}
	id := reviewID(changes)
	if problem := reportProblem(string(report), id); problem != "" {
		return 1, fmt.Errorf("review-gate: not recorded, %s", problem)
	}
	folder, err := recordsFolder()
	if err != nil {
		return 1, err
	}
	saved := record{Report: strings.ToValidUTF8(string(report), "?")}
	for _, change := range changes {
		if strings.ToValidUTF8(change, "") != change {
			change = hexName(change)
		}
		saved.Changes = append(saved.Changes, change)
	}
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return 1, err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return 1, err
	}
	place := filepath.Join(folder, id+".json")
	if err := os.WriteFile(place, append(data, '\n'), 0o644); err != nil {
		return 1, err
	}
	_, err = fmt.Fprintf(out, "review-gate: recorded %d reviewed file(s) in %s\n", len(changes), place)
	return 0, err
}
