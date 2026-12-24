package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const designsFolder = "docs/designs/"

var (
	mustLine  = regexp.MustCompile(`^\s*- \[([ xX])\] Must: (.+)$`)
	otherMust = regexp.MustCompile(`(?i)^\s*[-*+]\s*\[.?\]\W*must\W*:`)
	codeFence = regexp.MustCompile("^\\s*(?:```|~~~)")
)

type AcceptanceLine struct {
	Number      int
	Text        string
	IsDone      bool
	isMalformed bool
	parts       map[string]string
}

func AcceptanceLines(text string) []AcceptanceLine {
	var found []AcceptanceLine
	isExample := false
	for index, row := range strings.Split(text, "\n") {
		if codeFence.MatchString(row) {
			isExample = !isExample
			continue
		}
		match := mustLine.FindStringSubmatch(strings.TrimRight(row, "\r"))
		if isExample || match == nil && !otherMust.MatchString(row) {
			continue
		}
		line := AcceptanceLine{Number: index + 1, Text: strings.TrimSpace(row), isMalformed: match == nil, parts: map[string]string{}}
		if line.isMalformed {
			found = append(found, line)
			continue
		}
		line.IsDone = match[1] != " "
		for _, part := range strings.Split(match[2], " | ")[1:] {
			name, value, _ := strings.Cut(part, ":")
			line.parts[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
		found = append(found, line)
	}
	return found
}

func (l AcceptanceLine) WasRun() bool {
	seen, isRun := strings.CutPrefix(l.parts["proof"], "run:")
	return isRun && strings.TrimSpace(seen) != ""
}

func (l AcceptanceLine) problem() string {
	switch {
	case l.isMalformed:
		return "an acceptance line is written as `- [ ] Must: ... | fails when: ...`"
	case l.parts["fails when"] == "":
		return "a `Must:` line says what a failure looks like (`| fails when: ...`)"
	case l.IsDone && l.parts["open"] != "":
		return "a line with an open question is not done; settle the question first"
	case l.IsDone && l.parts["proof"] == "":
		return "a finished `Must:` line names its proof (`| proof: <test, or the run and what was seen>`)"
	}
	return ""
}

func checkAcceptance(root string) []string {
	names := []string{"TASK.md"}
	if entries, err := os.ReadDir(filepath.Join(root, designsFolder)); err == nil {
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) == ".md" {
				names = append(names, designsFolder+entry.Name())
			}
		}
	}
	var problems []string
	for _, name := range names {
		text, _ := readFile(filepath.Join(root, name))
		for _, line := range AcceptanceLines(text) {
			if problem := line.problem(); problem != "" {
				problems = append(problems, fmt.Sprintf("%s:%d acceptance: %s", name, line.Number, problem))
			}
		}
	}
	return problems
}
