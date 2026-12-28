package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type limits struct {
	lines, nesting, params, fileLines int
}

type function struct {
	name    string
	line    int
	lines   int
	nesting int
	params  int
}

var (
	braceLanguages = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs .go .rs .java .kt .kts .scala .cs .dart .swift .php .c .cc .cpp")
	controlOpen    = regexp.MustCompile(`\b(?:if|for|while|switch|try|catch|match|select)\b`)
	controlWords   = strings.Fields("if else for while switch catch with synchronized lock using return new match select typeof sizeof")
	modifiers      = strings.Fields("export default public private protected internal static async override virtual final suspend inline pub function fn func fun")
	crateScope     = regexp.MustCompile(`^pub\([^)]*\)`)
	rustBounds     = regexp.MustCompile(`\bfn\s+\w+\s*<`)
	functionWord   = regexp.MustCompile(`\b(?:function|fn|fun)\b`)
	otherBlock     = regexp.MustCompile(`\b(?:class|interface|enum|struct|trait|impl|namespace)\b`)
	word           = regexp.MustCompile(`[A-Za-z_$]\w*`)
	lastWord       = regexp.MustCompile(`\b[A-Za-z_$]\w*$`)
	decorator      = regexp.MustCompile(`^@[A-Za-z_$\w.]*`)
)

func checkQuality(file sourceFile, allow allowances, most limits) []string {
	var found []string
	report := func(line int, rule, text string) {
		if !allow.covers(file.path, rule) {
			found = append(found, fmt.Sprintf("%s:%d %s: %s", file.path, line, rule, text))
		}
	}
	if count := lineCount(file.text); most.fileLines > 0 && count > most.fileLines {
		report(1, "file-length", fmt.Sprintf("%d lines (limit %d)", count, most.fileLines))
	}
	var functions []function
	if file.suffix == ".py" {
		functions = pythonFunctions(file)
	} else if slices.Contains(braceLanguages, file.suffix) {
		functions = braceFunctions(file)
	}
	for _, item := range functions {
		if most.lines > 0 && item.lines > most.lines {
			report(item.line, "fn-length", fmt.Sprintf("%s is %d lines (limit %d)", item.name, item.lines, most.lines))
		}
		if most.nesting > 0 && item.nesting > most.nesting {
			report(item.line, "nesting", fmt.Sprintf("%s nesting depth %d exceeds %d", item.name, item.nesting, most.nesting))
		}
		if most.params > 0 && item.params > most.params {
			report(item.line, "params", fmt.Sprintf("%s takes %d params (limit %d)", item.name, item.params, most.params))
		}
	}
	return found
}

func splitParams(text string) []string {
	text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), ","))
	if text == "" {
		return nil
	}
	var parts []string
	depths, start := map[byte]int{}, 0
	opened := map[byte]byte{')': '(', '>': '<', ']': '[', '}': '{'}
	for at := range len(text) {
		letter := text[at]
		switch {
		case letter == '>' && at > 0 && (text[at-1] == '=' || text[at-1] == '-'):
		case strings.IndexByte("(<[{", letter) >= 0:
			depths[letter]++
		case opened[letter] != 0:
			depths[opened[letter]] = max(0, depths[opened[letter]]-1)
		case letter == ',' && depths['(']+depths['<']+depths['[']+depths['{'] == 0:
			parts = append(parts, text[start:at])
			start = at + 1
		}
	}
	return append(parts, text[start:])
}

func bodyBrace(text string) int {
	arrow, depth, last := strings.Index(text, "=>"), 0, -1
	for at := range len(text) {
		switch letter := text[at]; {
		case letter == '(':
			depth++
		case letter == ')' && depth > 0:
			depth--
		case depth > 0:
		case letter == '{':
			if arrow >= 0 && at > arrow {
				return at
			}
			last = at
		case letter == '}':
			last = -1
		}
	}
	return last
}

func withoutDecorators(text string) string {
	for {
		text = strings.TrimLeftFunc(text, unicode.IsSpace)
		open, shut := byte('['), byte(']')
		if strings.HasPrefix(text, "#[") {
			text = text[2:]
		} else if name := decorator.FindString(text); name != "" {
			text = strings.TrimLeftFunc(text[len(name):], unicode.IsSpace)
			if !strings.HasPrefix(text, "(") {
				continue
			}
			text, open, shut = text[1:], '(', ')'
		} else {
			return text
		}
		depth, at := 1, 0
		for ; at < len(text) && depth > 0; at++ {
			switch text[at] {
			case open:
				depth++
			case shut:
				depth--
			}
		}
		text = text[at:]
	}
}

func signature(text string) (function, bool) {
	text = withoutDecorators(text)
	brace := bodyBrace(text)
	if brace <= 0 {
		return function{}, false
	}
	header := withoutBounds(crateScope.ReplaceAllString(strings.TrimSpace(text[:brace]), "pub"))
	if left, _, isArrow := strings.Cut(header, "=>"); isArrow {
		left = strings.TrimSpace(left)
		if at := strings.LastIndex(left, "("); at >= 0 && strings.HasSuffix(left, ")") {
			return function{name: "arrow", params: len(splitParams(left[at+1 : len(left)-1]))}, true
		}
		return function{name: "arrow", params: len(lastWord.FindAllString(left, 1))}, true
	}
	open := strings.Index(header, "(")
	if open <= 0 || strings.Contains(header[:open], "=") || otherBlock.MatchString(header[:open]) {
		return function{}, false
	}
	if receiver := strings.Index(header[open:], ")"); strings.HasPrefix(header, "func (") && receiver >= 0 {
		if next := strings.Index(header[open+receiver:], "("); next > 0 {
			open += receiver + next
		}
	}
	shut := strings.LastIndex(header, ")")
	if shut <= open {
		return function{}, false
	}
	if strings.HasPrefix(header, "func ") {
		shut = open + closing(header[open:])
	} else if after := strings.TrimSpace(header[open+closing(header[open:])+1:]); !functionWord.MatchString(header[:open]) && after != "" && strings.IndexByte(",})]", after[0]) >= 0 {
		return function{}, false
	}
	names := slices.DeleteFunc(word.FindAllString(header[:open], -1), func(name string) bool { return slices.Contains(modifiers, name) })
	if len(names) == 0 || slices.Contains(controlWords, names[len(names)-1]) {
		return function{}, false
	}
	return function{name: names[len(names)-1], params: len(splitParams(header[open+1 : shut]))}, true
}

func withoutBounds(header string) string {
	found := rustBounds.FindStringIndex(header)
	if found == nil {
		return header
	}
	depth := 1
	for at := found[1]; at < len(header); at++ {
		switch {
		case header[at] == '<':
			depth++
		case header[at] == '>' && header[at-1] != '-':
			depth--
		}
		if depth == 0 {
			return header[:found[1]-1] + header[at+1:]
		}
	}
	return header
}

func closing(text string) int {
	depth := 0
	for at := range len(text) {
		switch text[at] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return at
			}
		}
	}
	return len(text) - 1
}

type braceReader struct {
	found    []function
	current  function
	base     int
	controls []bool
	header   []piece
	parens   int
}

func braceFunctions(file sourceFile) []function {
	var reader braceReader
	for _, line := range codeLines(file.pieces) {
		if reader.current.line == 0 {
			reader.readHeader(line)
		}
		reader.readBraces(line)
	}
	return reader.found
}

func codeLines(pieces []piece) []piece {
	var lines []piece
	for _, item := range pieces {
		if item.kind != codeKind {
			continue
		}
		item.text = strings.TrimSpace(item.text)
		if last := len(lines) - 1; last >= 0 && lines[last].line == item.line {
			lines[last].text += " " + item.text
		} else {
			lines = append(lines, item)
		}
	}
	return lines
}

func (r *braceReader) readHeader(line piece) {
	r.header = append(r.header, line)
	r.header = r.header[max(0, len(r.header)-16):]
	for at := range len(line.text) {
		switch line.text[at] {
		case '(':
			r.parens++
		case ')':
			r.parens = max(0, r.parens-1)
		}
	}
	if r.parens > 0 {
		return
	}
	texts := make([]string, len(r.header))
	for index, item := range r.header {
		texts[index] = item.text
	}
	joined := strings.Join(texts, " ")
	if strings.Contains(line.text, "{") {
		if item, isFunction := signature(joined); isFunction {
			item.line = r.header[0].line
			r.current, r.base, r.header = item, len(r.controls), nil
			return
		}
	}
	continues := slices.ContainsFunc(strings.Fields(", ( ) => -> : < & |"), func(end string) bool { return strings.HasSuffix(line.text, end) })
	if strings.ContainsAny(line.text, "{};") || !continues || strings.TrimSpace(withoutDecorators(joined)) == "" {
		r.header = nil
	}
}

func (r *braceReader) readBraces(line piece) {
	isControl := controlOpen.MatchString(line.text)
	for at := range len(line.text) {
		switch line.text[at] {
		case '{':
			r.openBrace(isControl)
			isControl = false
		case '}':
			r.closeBrace(line.line)
		}
	}
}

func (r *braceReader) openBrace(isControl bool) {
	inFunction := r.current.line > 0
	r.controls = append(r.controls, inFunction && isControl && len(r.controls) > r.base)
	if !inFunction {
		return
	}
	depth := 0
	for _, control := range r.controls {
		if control {
			depth++
		}
	}
	r.current.nesting = max(r.current.nesting, depth)
}

func (r *braceReader) closeBrace(line int) {
	if len(r.controls) > 0 {
		r.controls = r.controls[:len(r.controls)-1]
	}
	if r.current.line == 0 || len(r.controls) > r.base {
		return
	}
	r.current.lines = line - r.current.line + 1
	r.found = append(r.found, r.current)
	r.current = function{}
}
