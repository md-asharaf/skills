package rules

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	auditFile = "docs/AUDIT_BACKLOG.md"
	taskFile  = "TASK.md"
)

var (
	auditTypes  = []string{"FIX", "VERIFY", "DECIDE", "WATCH"}
	itemNumber  = regexp.MustCompile(`^[A-Z]+-?\d+$`)
	auditHeader = regexp.MustCompile(`(?i)^\| *ID *\| *Type *\|`)
	separator   = regexp.MustCompile(`^\|(?: *:?-+:? *\|)+ *$`)
	hidesRows   = regexp.MustCompile("\\||```|~~~|<!--")
	countLine   = regexp.MustCompile(`(?m)^- FIX: \d+ \| VERIFY: \d+ \| DECIDE: \d+ \| WATCH: \d+ \| Total: \d+$`)
	openItems   = regexp.MustCompile(`Open items \(\d+\)`)
)

type auditCounts struct{ line, open string }

func auditRow(row string) (id, kind string, isRow bool) {
	cells := strings.Split(strings.Trim(strings.TrimSpace(row), "|"), "|")
	if !strings.HasPrefix(row, "|") || len(cells) < 2 {
		return "", "", false
	}
	return strings.TrimSpace(cells[0]), strings.TrimSpace(cells[1]), true
}

func countAudit(text string) (counts auditCounts, problems []string) {
	actual, total := map[string]int{}, 0
	for index, row := range strings.Split(text, "\n") {
		id, kind, isRow := auditRow(row)
		if !isRow || !itemNumber.MatchString(id) {
			continue
		}
		if !slices.Contains(auditTypes, kind) {
			problems = append(problems, fmt.Sprintf("%s:%d type '%s' is not one of %s", auditFile, index+1, kind, strings.Join(auditTypes, ", ")))
			continue
		}
		actual[kind]++
		total++
	}
	line := "- "
	for _, kind := range auditTypes {
		line += fmt.Sprintf("%s: %d | ", kind, actual[kind])
	}
	return auditCounts{fmt.Sprintf("%sTotal: %d", line, total), fmt.Sprintf("Open items (%d)", total)}, problems
}

func unclearPart(text string) string {
	lines := strings.Split(text, "\n")
	start := slices.IndexFunc(lines, auditHeader.MatchString)
	if start < 0 {
		return "no table starts with the columns ID and Type"
	}
	seen, counted := map[string]bool{}, false
	for index, row := range lines {
		id, kind, _ := auditRow(row)
		isClear := false
		switch {
		case index < start:
			isClear = !hidesRows.MatchString(row)
		case index == start:
			isClear = true
		case index == start+1:
			isClear = separator.MatchString(row)
		case countLine.MatchString(row):
			isClear, counted = !counted, true
		case itemNumber.MatchString(id) && slices.Contains(auditTypes, kind):
			isClear, seen[id] = !seen[id], true
		default:
			isClear = strings.TrimSpace(row) == "" || strings.TrimSpace(row) == "## Counts"
		}
		if !isClear {
			return fmt.Sprintf("line %d is not a clear part of the open items table", index+1)
		}
	}
	return ""
}

func checkAudit(root string) []string {
	text, found := readFile(filepath.Join(root, auditFile))
	if !found {
		return nil
	}
	counts, problems := countAudit(text)
	if !strings.Contains(text, "## Counts") {
		problems = append(problems, auditFile+": missing '## Counts'")
	}
	reported := countLine.FindString(text)
	if reported == "" {
		return append(problems, auditFile+": invalid or missing count line")
	}
	advice := "expected '" + counts.line + "'"
	if unclear := unclearPart(text); unclear != "" {
		advice = "the numbers are not written for you because " + unclear
	}
	if reported != counts.line {
		problems = append(problems, auditFile+": Counts do not match the open items table; "+advice)
	}
	task, _ := readFile(filepath.Join(root, taskFile))
	if written := openItems.FindString(task); written != "" && written != counts.open {
		problems = append(problems, fmt.Sprintf("%s: '%s' does not match %s, which gives '%s'", taskFile, written, auditFile, counts.open))
	}
	return problems
}

func WriteCounts(root string, names []string) error {
	names = project{root: root}.named(names)
	if !slices.Contains(names, auditFile) && !slices.Contains(names, taskFile) {
		return nil
	}
	list, isOwn := ownFile(root, auditFile)
	text := string(list)
	if !isOwn || !countLine.MatchString(text) || unclearPart(text) != "" {
		return nil
	}
	counts, _ := countAudit(text)
	err := replaceOnly(root, auditFile, list, countLine, counts.line)
	if task, isOwn := ownFile(root, taskFile); isOwn {
		err = errors.Join(err, replaceOnly(root, taskFile, task, openItems, counts.open))
	}
	return err
}

func ownFile(root, name string) ([]byte, bool) {
	place := filepath.Join(root, name)
	actual, err := filepath.EvalSymlinks(place)
	if err != nil || actual != place {
		return nil, false
	}
	data, err := os.ReadFile(place)
	return data, err == nil
}

func replaceOnly(root, name string, before []byte, pattern *regexp.Regexp, wanted string) error {
	spans := pattern.FindAllIndex(before, -1)
	if len(spans) != 1 || string(before[spans[0][0]:spans[0][1]]) == wanted {
		return nil
	}
	place := filepath.Join(root, name)
	info, err := os.Stat(place)
	if err != nil {
		return err
	}
	after := slices.Concat(before[:spans[0][0]], []byte(wanted), before[spans[0][1]:])
	return replaceFile(place, before, after, info.Mode().Perm())
}

func replaceFile(place string, before, after []byte, mode os.FileMode) (err error) {
	draft, err := os.CreateTemp(filepath.Dir(place), ".counts-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(draft.Name()))
		}
	}()
	_, err = draft.Write(after)
	if err = errors.Join(err, draft.Chmod(mode), draft.Close()); err != nil {
		return err
	}
	current, err := os.ReadFile(place)
	if err != nil {
		return err
	}
	if !slices.Equal(current, before) {
		return fmt.Errorf("%s changed at the same moment; save it again", place)
	}
	return os.Rename(draft.Name(), place)
}
