package rules

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	geminiBytes       = 24000
	claudeBytes       = 40000
	antigravityTokens = 18000
	copilotFile       = ".github/copilot-instructions.md"
)

var (
	docsRoot     = []string{"README.md", "openapi.yaml", "openapi.yml", "openapi.json", "BACKLOG.md", "AUDIT_BACKLOG.md", "DECISIONS.md", "designs", "reports", "archive"}
	auditTypes   = []string{"FIX", "VERIFY", "DECIDE", "WATCH"}
	taskSections = []string{"## 1. Goal", "## 2. Active Task", "## 3. Queued Tasks", "## 4. Waiting on User / Blockers"}
	agentNames   = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"}
	include      = regexp.MustCompile(`^\s*@(?:\[[^\]]*\]\(([^)]+)\)|(\S+))\s*$`)
	largeTarget  = regexp.MustCompile(`(?:^|/)[^/\s]+/SKILL\.md$`)
	tokenPieces  = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+|[0-9]+|[^\w\s]`)
	trigger      = regexp.MustCompile(`(?m)^\s*trigger\s*:\s*['"]?(?:model_decision|manual|glob)\b`)
	header       = regexp.MustCompile(`(?s)\A\s*---\s*\n(.*?)\n\s*---`)
	itemNumber   = regexp.MustCompile(`^[A-Z]+-?\d+$`)
	countLine    = regexp.MustCompile(`(?m)^- FIX: (\d+) \| VERIFY: (\d+) \| DECIDE: (\d+) \| WATCH: (\d+) \| Total: (\d+)$`)
	openItems    = regexp.MustCompile(`Open items \((\d+)\)`)
	decision     = regexp.MustCompile(`^## ADR-\d{3,}: .+? \(\d{4}-\d{2}-\d{2}\)\s*$`)
	datedNames   = []struct {
		folder  string
		pattern *regexp.Regexp
		advice  string
	}{
		{"archive", regexp.MustCompile(`^(?:COMPLETED_\d{4}_\d{2}\.md|\..*)$`), "archive files are COMPLETED_YYYY_MM.md"},
		{"reports", regexp.MustCompile(`^(?:\d{4}_\d{2}_[a-z0-9_-]+\.md|benchmarks|\..*)$`), "reports are YYYY_MM_<topic>.md"},
	}
)

func isAgentFile(name string) bool {
	parts := strings.Split(name, "/")
	inRules := len(parts) >= 3 && parts[len(parts)-3] == ".agents" && parts[len(parts)-2] == "rules" && path.Ext(name) == ".md"
	return slices.Contains(agentNames, path.Base(name)) || name == copilotFile || inRules || (strings.HasPrefix(name, ".cursor/rules/") && path.Ext(name) == ".mdc")
}

func MemoryScope(names []string) (task, docs, agents bool) {
	task = slices.Contains(names, "TASK.md")
	docs = task || slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, "docs/") })
	return task, docs, slices.ContainsFunc(names, isAgentFile)
}

func checkTask(root string, most int) []string {
	text, found := readFile(filepath.Join(root, "TASK.md"))
	if !found {
		return nil
	}
	var problems []string
	if count := lineCount(text); count > most {
		problems = append(problems, fmt.Sprintf("TASK.md: %d lines, the limit is %d (move done work to docs/archive)", count, most))
	}
	lines := strings.Split(text, "\n")
	for _, section := range taskSections {
		if !slices.Contains(lines, section) {
			problems = append(problems, "TASK.md: missing section '"+section+"'")
		}
	}
	return problems
}

func agentFiles(root string) []string {
	var found []string
	err := filepath.WalkDir(root, func(place string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, place)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		isSkills := entry.Name() == "skills" && slices.Contains([]string{".agents", ".claude", ".cursor"}, path.Base(path.Dir(name)))
		if entry.IsDir() && (slices.Contains(SkippedDirs, entry.Name()) || isSkills) {
			return filepath.SkipDir
		}
		if !entry.IsDir() && isAgentFile(name) {
			found = append(found, name)
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return found
}

type badInclude struct {
	line   int
	target string
}

func expanded(root, file string, seen map[string]bool) (texts []string, bad []badInclude) {
	actual, err := filepath.EvalSymlinks(file)
	text, found := readFile(file)
	if err != nil || !found || seen[actual] {
		return nil, nil
	}
	seen[actual] = true
	texts = []string{text}
	fenced := false
	for index, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		match := include.FindStringSubmatch(line)
		if fenced || match == nil {
			continue
		}
		target := match[1] + match[2]
		if largeTarget.MatchString(target) {
			bad = append(bad, badInclude{index + 1, target})
		}
		place := filepath.Join(filepath.Dir(file), target)
		if strings.HasPrefix(place, root+string(filepath.Separator)) || strings.Contains(target, ".skills") {
			more, worse := expanded(root, place, seen)
			texts, bad = append(texts, more...), append(bad, worse...)
		}
	}
	return texts, bad
}

func tokens(text string) int {
	return max((len(text)*2+6)/7, len(tokenPieces.FindAllString(text, -1)))
}

func alwaysLoaded(root, name string) bool {
	if base := path.Base(name); base == "AGENTS.md" || base == "GEMINI.md" {
		return true
	}
	if !strings.Contains("/"+name, "/.agents/rules/") {
		return false
	}
	text, _ := readFile(filepath.Join(root, name))
	head := header.FindStringSubmatch(text)
	return head == nil || !trigger.MatchString(head[1])
}

func checkAgentFiles(root string, most int, allow allowances) []string {
	var problems []string
	total, seen := 0, map[string]bool{}
	for _, name := range agentFiles(root) {
		limit, tool := most, ""
		switch path.Base(name) {
		case "GEMINI.md":
			limit, tool = geminiBytes, "Antigravity"
		case "CLAUDE.md":
			limit, tool = claudeBytes, "Claude Code"
		}
		texts, bad := expanded(root, filepath.Join(root, name), map[string]bool{})
		for _, item := range bad {
			if !allow.covers(name, "agent-inline") {
				problems = append(problems, fmt.Sprintf("%s:%d oversized-inline-import: '%s' must be a path pointer, not an @ inline expansion", name, item.line, item.target))
			}
		}
		if allow.covers(name, "agent-size") || len(texts) == 0 {
			continue
		}
		if size := len(texts[0]); size > limit {
			problems = append(problems, fmt.Sprintf("%s: %d bytes, the limit is %d (move details to docs/ or pointer links)", name, size, limit))
		}
		if size := len(strings.Join(texts, "")); tool != "" && size > limit {
			problems = append(problems, fmt.Sprintf("%s: expanded size %d bytes exceeds %s limit %d", name, size, tool, limit))
		}
		if alwaysLoaded(root, name) {
			loaded, _ := expanded(root, filepath.Join(root, name), seen)
			for _, text := range loaded {
				total += tokens(text)
			}
		}
	}
	if total > antigravityTokens {
		problems = append(problems, fmt.Sprintf("Antigravity aggregate rules total ~%d tokens, exceeding %d-token budget", total, antigravityTokens))
	}
	return problems
}

func checkAudit(root string) []string {
	const name = "docs/AUDIT_BACKLOG.md"
	text, found := readFile(filepath.Join(root, name))
	if !found {
		return nil
	}
	var problems []string
	if !strings.Contains(text, "## Counts") {
		problems = append(problems, name+": missing '## Counts'")
	}
	actual, total := map[string]int{}, 0
	for index, row := range strings.Split(text, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(row), "|"), "|")
		if !strings.HasPrefix(row, "|") || len(cells) < 2 || !itemNumber.MatchString(strings.TrimSpace(cells[0])) {
			continue
		}
		kind := strings.TrimSpace(cells[1])
		if !slices.Contains(auditTypes, kind) {
			problems = append(problems, fmt.Sprintf("%s:%d type '%s' is not one of %s", name, index+1, kind, strings.Join(auditTypes, ", ")))
			continue
		}
		actual[kind]++
		total++
	}
	reported := countLine.FindStringSubmatch(text)
	if reported == nil {
		return append(problems, name+": invalid or missing count line")
	}
	differs := reported[5] != strconv.Itoa(total)
	for index, kind := range auditTypes {
		differs = differs || reported[index+1] != strconv.Itoa(actual[kind])
	}
	if differs {
		problems = append(problems, name+": Counts do not match the open items table")
	}
	task, _ := readFile(filepath.Join(root, "TASK.md"))
	if count := openItems.FindStringSubmatch(task); count != nil && count[1] != strconv.Itoa(total) {
		problems = append(problems, fmt.Sprintf("TASK.md: open-item count %s does not match AUDIT_BACKLOG.md count %d", count[1], total))
	}
	return problems
}

func checkDocs(root string, allow allowances) []string {
	entries, err := os.ReadDir(filepath.Join(root, "docs"))
	if err != nil {
		return checkAcceptance(root)
	}
	var problems []string
	for _, entry := range entries {
		name := entry.Name()
		if !slices.Contains(docsRoot, name) && !strings.HasPrefix(name, ".") && !allow.covers("docs/"+name, "docs") {
			problems = append(problems, "docs/"+name+": not allowed at the docs root (process-git-memory.md)")
		}
	}
	for _, rule := range datedNames {
		inside, err := os.ReadDir(filepath.Join(root, "docs", rule.folder))
		if err != nil {
			continue
		}
		for _, entry := range inside {
			if !rule.pattern.MatchString(entry.Name()) {
				problems = append(problems, "docs/"+rule.folder+"/"+entry.Name()+": "+rule.advice)
			}
		}
	}
	problems = append(problems, checkAudit(root)...)
	problems = append(problems, checkAcceptance(root)...)
	decisions, _ := readFile(filepath.Join(root, "docs/DECISIONS.md"))
	for index, row := range strings.Split(decisions, "\n") {
		if strings.HasPrefix(row, "## ") && !decision.MatchString(row) {
			problems = append(problems, fmt.Sprintf("docs/DECISIONS.md:%d headings are '## ADR-NNN: <title> (YYYY-MM-DD)'", index+1))
		}
	}
	return problems
}
