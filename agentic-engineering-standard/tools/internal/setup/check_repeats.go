package setup

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/detect"
)

const deepestCall = 6

var (
	checkTools   = regexp.MustCompile(`\b(cspell|gitleaks|semgrep|prettier|eslint|biome|tsc|vitest|jest|knip|ruff|mypy|pytest|golangci-lint|check-rules)\b`)
	lookups      = regexp.MustCompile(`command\s+-v\s+\S+|scripts/checks/semgrep\S*|"[^"]*"|'[^']*'`)
	segments     = regexp.MustCompile(`&&|\|\||;`)
	scriptCall   = regexp.MustCompile(`^(?:pnpm|npm|yarn|bun)\s+(?:run\s+)?([\w:.-]+)`)
	shellOpening = regexp.MustCompile(`(?m)^(\w+)\(\)\s*\{\n((?:.*\n)*?)\}`)
)

type callReader struct {
	scripts   map[string]string
	functions map[string]string
	gates     gates
}

func (r callReader) tools(line string, depth int) map[string]bool {
	found := map[string]bool{}
	if depth > deepestCall {
		return found
	}
	for _, part := range segments.Split(lookups.ReplaceAllString(line, ""), -1) {
		part = strings.TrimSpace(part)
		first, _, _ := strings.Cut(part, " ")
		var inner []string
		if body := r.functions[first]; body != "" {
			inner = commandLines(body)
		} else if call := scriptCall.FindStringSubmatch(part); call != nil && r.scripts[call[1]] != "" {
			inner = []string{r.scripts[call[1]]}
		} else {
			for _, name := range checkTools.FindAllString(part, -1) {
				found[name] = true
			}
		}
		for _, next := range inner {
			maps.Copy(found, r.tools(next, depth+1))
		}
	}
	return found
}

func (s *setup) repeatedChecks() []string {
	var about detect.Package
	if json.Unmarshal([]byte(s.read("package.json")), &about) != nil {
		about = detect.Package{}
	}
	reader := callReader{scripts: about.Scripts, functions: map[string]string{}, gates: gates{text: s.read(gatesFile)}}
	for _, found := range shellOpening.FindAllStringSubmatch(reader.gates.text, -1) {
		reader.functions[found[1]] = found[2]
	}
	callers := map[string][]string{}
	for _, line := range s.commandsOf(s.installedHooks(), "staged") {
		for name := range reader.tools(line, 0) {
			callers[name] = append(callers[name], "`"+line+"`")
		}
	}
	var repeated []string
	for _, name := range slices.Sorted(maps.Keys(callers)) {
		if len(callers[name]) > 1 {
			repeated = append(repeated, "Each commit runs "+name+" "+map[bool]string{true: "twice", false: "several times"}[len(callers[name]) == 2]+": "+strings.Join(callers[name], " and ")+"; keep one")
		}
	}
	return repeated
}
