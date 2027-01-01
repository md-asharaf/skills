package rules

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	SettingsFile = "agent-setup.json"
	knownFile    = "scripts/checks/known-problems.json"
	partner      = "duplication-partner"
)

var (
	CodeRules     = strings.Fields("comment suppression type-bypass fn-length nesting params file-length duplication test-path test-quality diff-tests")
	SetupChecks   = strings.Fields("gates ci ci-secret-scan secret-scan types-and-lint architecture migrations ui-checks spelling rule-check rule-answers project-memory guides commit-message agent-links")
	Levels        = []string{"full", "light", "client"}
	neverExcepted = []string{"rule-check", "secret-scan", "ci-secret-scan", "agent-links"}
	settingNames  = []string{"level", "checks", "exceptions"}
	problemLine   = regexp.MustCompile(`^(.+?):\d+ ([a-z-]+): `)
	duplicateOf   = regexp.MustCompile(` code lines duplicate (.+):\d+$`)
)

type fields map[string]json.RawMessage

type allowance struct {
	pattern *regexp.Regexp
	rule    string
}

type allowances []allowance

func (a allowances) covers(path, rule string) bool {
	return slices.ContainsFunc(a, func(item allowance) bool {
		return (item.rule == "" || item.rule == rule) && item.pattern.MatchString(path)
	})
}

func globPattern(glob string) (*regexp.Regexp, error) {
	quoted := regexp.QuoteMeta(glob)
	quoted = strings.NewReplacer(`\*`, `.*`, `\?`, `.`, `\[`, `[`, `\]`, `]`).Replace(quoted)
	return regexp.Compile(`(?s)^` + quoted + `$`)
}

type AllowedPath struct{ Glob, Rule, Reason string }

func AllowedPaths(listing string) []AllowedPath {
	var found []AllowedPath
	for line := range strings.Lines(listing) {
		entry, reason, _ := strings.Cut(line, "#")
		words := strings.Fields(entry)
		if len(words) == 0 {
			continue
		}
		item := AllowedPath{Glob: words[0], Reason: strings.TrimSpace(reason)}
		if len(words) > 1 {
			item.Rule = words[1]
		}
		found = append(found, item)
	}
	return found
}

func (p project) allowances(listing string) allowances {
	text, _ := p.readAny(listing)
	var found allowances
	for _, item := range AllowedPaths(text) {
		if pattern, err := globPattern(item.Glob); err == nil {
			found = append(found, allowance{pattern, item.Rule})
		}
	}
	return append(found, p.exceptions()...)
}

func (p project) readAny(name string) (string, bool) {
	if filepath.IsAbs(name) {
		return readFile(name)
	}
	return p.read(name)
}

func (p project) exceptions() allowances {
	text, _ := p.read(SettingsFile)
	var settings fields
	var reasons map[string]string
	if json.Unmarshal([]byte(text), &settings) != nil || len(SettingsProblems(settings)) > 0 || json.Unmarshal(settings["exceptions"], &reasons) != nil {
		return nil
	}
	everything := regexp.MustCompile(``)
	var found allowances
	for name := range reasons {
		if slices.Contains(CodeRules, name) {
			found = append(found, allowance{everything, name})
		}
	}
	return found
}

func SettingsProblems(settings map[string]json.RawMessage) []string {
	var found []string
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		if !slices.Contains(settingNames, name) {
			found = append(found, fmt.Sprintf("unknown setting '%s' (expected %s)", name, strings.Join(settingNames, ", ")))
		}
	}
	var level, checks string
	if raw := settings["level"]; raw != nil && (json.Unmarshal(raw, &level) != nil || !slices.Contains(Levels, level)) {
		found = append(found, "level must be one of "+strings.Join(Levels, ", "))
	}
	if raw := settings["checks"]; raw != nil && (json.Unmarshal(raw, &checks) != nil || strings.TrimSpace(checks) == "") {
		found = append(found, "checks must be the command that runs this project's checks")
	}
	if raw := settings["exceptions"]; raw != nil {
		found = append(found, exceptionProblems(raw)...)
	}
	return found
}

func exceptionProblems(raw json.RawMessage) []string {
	var exceptions fields
	if json.Unmarshal(raw, &exceptions) != nil || exceptions == nil {
		return []string{"exceptions must map a check name to a reason"}
	}
	known := slices.Concat(SetupChecks, CodeRules)
	var found []string
	for _, name := range slices.Sorted(maps.Keys(exceptions)) {
		var reason string
		unreadable := json.Unmarshal(exceptions[name], &reason) != nil
		switch {
		case !slices.Contains(known, name):
			found = append(found, fmt.Sprintf("unknown exception '%s' (expected one of %s)", name, strings.Join(known, ", ")))
		case name == "rule-check":
			found = append(found, "rule-check cannot be excepted; name one rule: "+strings.Join(CodeRules, ", "))
		case slices.Contains(neverExcepted, name):
			found = append(found, name+" cannot be excepted")
		case unreadable || strings.TrimSpace(reason) == "":
			found = append(found, "exception "+name+" needs a reason")
		}
	}
	return found
}

type counts map[string]map[string]int

func (c counts) add(path, rule string) {
	if c[path] == nil {
		c[path] = map[string]int{}
	}
	c[path][rule]++
}

func countProblems(found []string) counts {
	total := counts{}
	for _, problem := range found {
		if parts := problemLine.FindStringSubmatch(problem); parts != nil {
			total.add(parts[1], parts[2])
		}
	}
	return total
}

func KnownProblems(recorded string) map[string]int {
	var known counts
	if json.Unmarshal([]byte(recorded), &known) != nil {
		return nil
	}
	total := map[string]int{}
	for _, file := range known {
		for rule, count := range file {
			if rule != partner {
				total[rule] += count
			}
		}
	}
	return total
}

func (p project) dropKnown(found []string) []string {
	text, _ := p.read(knownFile)
	var known counts
	if json.Unmarshal([]byte(text), &known) != nil || len(known) == 0 {
		return found
	}
	current := countProblems(found)
	return slices.DeleteFunc(slices.Clone(found), func(problem string) bool {
		parts := problemLine.FindStringSubmatch(problem)
		if parts == nil || known[parts[1]] == nil {
			return false
		}
		limit := known[parts[1]][parts[2]]
		if p.staged && parts[2] == "duplication" {
			limit += known[parts[1]][partner]
		}
		return current[parts[1]][parts[2]] <= limit
	})
}

func (p project) recordKnown(found []string) (recorded, files int, err error) {
	total := countProblems(found)
	for _, problem := range found {
		if problemLine.MatchString(problem) {
			recorded++
		}
		if other := duplicateOf.FindStringSubmatch(problem); other != nil {
			total.add(other[1], partner)
		}
	}
	target := filepath.Join(p.root, knownFile)
	if len(total) == 0 {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return 0, 0, err
		}
		return 0, 0, nil
	}
	data, err := json.MarshalIndent(total, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(target), 0o755)
	}
	if err == nil {
		err = os.WriteFile(target, append(data, '\n'), 0o644)
	}
	return recorded, len(total), err
}
