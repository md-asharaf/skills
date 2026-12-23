package rules

import (
	"regexp"
	"strings"
)

type statement struct {
	line, end, indent int
	text              string
}

var (
	pythonDef   = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)\s*(?:\[[^\]]*\])?\s*\(`)
	pythonBlock = regexp.MustCompile(`^(?:async\s+)?(?:if|elif|else|for|while|with|try|except|finally)\b`)
)

func pythonStatements(file sourceFile) []statement {
	lines := strings.Split(file.text, "\n")
	var found []statement
	depth := 0
	for _, item := range codeLines(file.pieces) {
		continued := depth > 0 || (len(found) > 0 && strings.HasSuffix(found[len(found)-1].text, "\\"))
		for at := range len(item.text) {
			switch item.text[at] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth = max(0, depth-1)
			}
		}
		if continued && len(found) > 0 {
			last := &found[len(found)-1]
			last.text += " " + item.text
			last.end = item.line
			continue
		}
		raw := lines[item.line-1]
		indent := len(strings.ReplaceAll(raw[:len(raw)-len(strings.TrimLeft(raw, " \t"))], "\t", "    "))
		found = append(found, statement{item.line, item.line, indent, item.text})
	}
	return found
}

func body(statements []statement, at int) []statement {
	end := at + 1
	for end < len(statements) && statements[end].indent > statements[at].indent {
		end++
	}
	return statements[at+1 : end]
}

func pythonFunctions(file sourceFile) []function {
	statements := pythonStatements(file)
	var found []function
	for at, item := range statements {
		header := pythonDef.FindStringSubmatch(item.text)
		if header == nil {
			continue
		}
		inside := body(statements, at)
		end := item.end
		if len(inside) > 0 {
			end = inside[len(inside)-1].end
		}
		open := len(header[0]) - 1
		found = append(found, function{
			name: header[1], line: item.line, lines: end - item.line + 1,
			nesting: pythonNesting(inside), params: pythonParams(item.text[open+1 : open+closing(item.text[open:])]),
		})
	}
	return found
}

func pythonNesting(inside []statement) int {
	deepest := 0
	var blocks []int
	for _, item := range inside {
		for len(blocks) > 0 && blocks[len(blocks)-1] >= item.indent {
			blocks = blocks[:len(blocks)-1]
		}
		if pythonBlock.MatchString(item.text) {
			blocks = append(blocks, item.indent)
		}
		deepest = max(deepest, len(blocks))
	}
	return deepest
}

func pythonParams(text string) int {
	count := 0
	for index, param := range splitParams(text) {
		name := strings.TrimSpace(param)
		isReceiver := index == 0 && (name == "self" || name == "cls")
		if !isReceiver && !strings.HasPrefix(name, "*") && name != "/" {
			count++
		}
	}
	return count
}
