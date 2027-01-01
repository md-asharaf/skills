package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	alwaysSkipped = regexp.MustCompile(`\b(?:it|test|describe)(?:\.\w+)*\.(?:only|todo)\b|(?:^|[^.\w])(?:xit|xdescribe|fit|fdescribe)\s*\(|@(?:unittest\.skip|pytest\.mark\.(?:skip|xfail))\b` +
		`|#\[ignore\]|@(?:Disabled|Ignore)\b|\bassert\s+True\b|self\.assertTrue\(\s*True\s*\)|expect\(\s*(?:true|1)\s*\)\.(?:toBe\(\s*(?:true|1)\s*\)|toBeTruthy\(\s*\))` +
		`|\b(?:it|test|describe)(?:\.\w+)*\.skip(?:\.\w+)*\s*(?:\(\s*(?:"|\)|$)|"|$)`)
	skippedInside = regexp.MustCompile(`\bt\.(?:Skip|Skipf|SkipNow)\s*\(|\bpytest\.(?:skip|xfail)\s*\(`)
	condition     = regexp.MustCompile(`^(?:\}\s*else\s+)?(?:if|elif|else|except|unless)\b`)
	insideSource  = regexp.MustCompile(`^(?:.*/)?src/(?:.*/)?(?:__tests__/.*|[^/]+[._](?:test|spec)\.[^/]+)$`)
	mirrorsSource = regexp.MustCompile(`(?:^|/)tests?/.*src/`)
	besideSource  = strings.Fields(".go .rs .java .kt .kts .scala")
	testBlock     = regexp.MustCompile(`(?m)(?:^|[^.\w])(?:it|test|describe|testWidgets)\s*[.(]|^\s*(?:it|describe|context|feature)\s+(?:[:'"A-Z].*\b)?do\b|\bRSpec\.|\b(?:def|function)\s+test`)

	scriptTest   = regexp.MustCompile(`(?m)(?:^|[^.\w])(?:it|test)(?:\.(?:concurrent|sequential|each|fails)(?:\([^()]*\))?)*\s*\(\s*"`)
	goTest       = regexp.MustCompile(`(?m)^func\s+(Test\w*)\s*\(\s*(\w+)\s+\*testing\.T\s*\)`)
	rustTest     = regexp.MustCompile(`#\[(?:\w+::)*test\]`)
	assertion    = regexp.MustCompile(`(?i)\b(?:expectTypeOf|assert\w*|should|rejects|resolves|toThrow|panic|verify\w*|wait(?:For|Until)\w*)\b|\brequire\.\w+|\bt\.(?:Error|Fatal|Fail|FailNow|Errorf|Fatalf)\b`)
	throws       = regexp.MustCompile(`\bthrow\b`)
	expectCall   = regexp.MustCompile(`\bexpect(?:[A-Z]\w*)?\s*[.(<]`)
	pythonAssert = regexp.MustCompile(`^(?:assert|raise)\b|(?i)\b\w*(?:assert|raises|fail|expect)\w*\s*\(`)
	definition   = regexp.MustCompile(`\bfunction\s+(\w+)|\b(?:const|let|var)\s+(\w+)\s*=\s*(?:async\s*)?(?:\(|\w+\s*=>|function)`)
)

func checkTests(file sourceFile, allow allowances) []string {
	if allow.covers(file.path, "test-quality") {
		return nil
	}
	lines := codeLines(file.pieces)
	var found []string
	report := func(line int, text string) {
		found = append(found, fmt.Sprintf("%s:%d test-quality: %s", file.path, line, text))
	}
	for index, line := range lines {
		match := alwaysSkipped.FindString(line.text)
		if match == "" && (index == 0 || !condition.MatchString(lines[index-1].text)) && !condition.MatchString(line.text) {
			match = skippedInside.FindString(line.text)
		}
		if match != "" {
			report(line.line, "disallowed skipped/noop test '"+strings.TrimSpace(match)+"'")
		}
	}
	for _, line := range emptyTests(file, lines) {
		if !slices.ContainsFunc(found, func(problem string) bool { return strings.HasPrefix(problem, fmt.Sprintf("%s:%d ", file.path, line)) }) {
			report(line, "test block has no assertions or expectations")
		}
	}
	return found
}

func emptyTests(file sourceFile, lines []piece) []int {
	switch {
	case file.suffix == ".py":
		return emptyPythonTests(file)
	case slices.Contains(scripts, file.suffix):
		return emptyBlocks(lines, scriptTest, helperNames(lines))
	case file.suffix == ".go":
		return emptyBlocks(lines, goTest, regexp.MustCompile(`\w\(\s*t\s*[,)]`))
	case file.suffix == ".rs" || slices.Contains(besideSource, file.suffix) || file.suffix == ".dart":
		all := joinLines(lines)
		if rustTest.MatchString(all) && !asserts(all) {
			return []int{1}
		}
	}
	return nil
}

func joinLines(lines []piece) string {
	texts := make([]string, len(lines))
	for index, line := range lines {
		texts[index] = line.text
	}
	return strings.Join(texts, "\n")
}

func asserts(text string) bool { return assertion.MatchString(text) || expectCall.MatchString(text) }

func helperNames(lines []piece) *regexp.Regexp {
	all := joinLines(lines)
	var names []string
	for _, at := range definition.FindAllStringSubmatchIndex(all, -1) {
		rest := all[at[1]:]
		if next := definition.FindStringIndex(rest); next != nil {
			rest = rest[:next[0]]
		}
		if next := scriptTest.FindStringIndex(rest); next != nil {
			rest = rest[:next[0]]
		}
		if !asserts(rest) && !throws.MatchString(rest) {
			continue
		}
		for group := 2; group < len(at); group += 2 {
			if at[group] >= 0 {
				names = append(names, regexp.QuoteMeta(all[at[group]:at[group+1]]))
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(names, "|") + `)\b`)
}

func emptyBlocks(lines []piece, start, helper *regexp.Regexp) []int {
	all := joinLines(lines)
	var found []int
	for _, at := range start.FindAllStringIndex(all, -1) {
		if strings.Contains(all[at[0]:at[1]], "TestMain") {
			continue
		}
		from := at[1]
		if start == scriptTest {
			from = at[0] + strings.LastIndex(all[at[0]:at[1]], "(")
		}
		block := all[from:blockEnd(all, from, start == goTest)]
		if asserts(block) || (helper != nil && helper.MatchString(block)) {
			continue
		}
		first := strings.TrimLeft(all[at[0]:at[1]], "\n")
		found = append(found, lines[strings.Count(all[:at[1]-len(first)], "\n")].line)
	}
	return found
}

func blockEnd(text string, from int, needsBrace bool) int {
	depth, opened := 0, !needsBrace
	for at := from; at < len(text); at++ {
		switch text[at] {
		case '(', '{':
			depth++
			opened = opened || text[at] == '{'
		case ')', '}':
			depth--
			if depth <= 0 && opened {
				return at + 1
			}
		}
	}
	return len(text)
}

func emptyPythonTests(file sourceFile) []int {
	statements := pythonStatements(file)
	checks := func(inside []statement) bool {
		return slices.ContainsFunc(inside, func(item statement) bool { return pythonAssert.MatchString(item.text) })
	}
	var helpers []string
	for at, item := range statements {
		if name := pythonDef.FindStringSubmatch(item.text); name != nil && checks(body(statements, at)) {
			helpers = append(helpers, name[1]+"(")
		}
	}
	var found []int
	for at, item := range statements {
		name := pythonDef.FindStringSubmatch(item.text)
		if name == nil || !strings.HasPrefix(name[1], "test_") || checks(body(statements, at)) {
			continue
		}
		usesHelper := slices.ContainsFunc(body(statements, at), func(line statement) bool {
			return slices.ContainsFunc(helpers, func(helper string) bool { return strings.Contains(line.text, helper) })
		})
		if !usesHelper {
			found = append(found, item.line)
		}
	}
	return found
}

func isMisplacedTest(file sourceFile) bool {
	return !slices.Contains(besideSource, file.suffix) && insideSource.MatchString(file.path) && !mirrorsSource.MatchString(file.path) && testBlock.MatchString(file.text)
}

func (p project) hasTests(name string) bool {
	if IsTest(name) {
		return true
	}
	text, _ := p.read(name)
	return strings.HasSuffix(name, ".rs") && rustTest.MatchString(text)
}

func (p project) untestedChange(names []string, allow allowances) []string {
	if slices.ContainsFunc(names, p.hasTests) {
		return nil
	}
	for _, name := range names {
		suffix := strings.ToLower(name[max(0, strings.LastIndex(name, ".")):])
		isTool := slices.ContainsFunc([]string{"scripts/", ".github/", ".agents/", ".claude/", ".cursor/"}, func(folder string) bool { return strings.HasPrefix(name, folder) })
		if (slices.Contains(slashLanguages, suffix) || slices.Contains(hashLanguages, suffix)) && !isTool && !allow.covers(name, "diff-tests") {
			return []string{name + ":1 diff-tests: source file(s) changed without test changes (process-tdd-decisions.md)"}
		}
	}
	return nil
}
