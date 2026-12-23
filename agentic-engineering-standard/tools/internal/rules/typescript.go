package rules

import (
	"regexp"
	"strings"
)

const (
	blockBrace = "B"
	typeBrace  = "T"
	valueBrace = "E"
	classBrace = "C"
	faceBrace  = "I"
	paren      = "("
)

var (
	typeToken = regexp.MustCompile(`\binterface\s+[^{=;]*|\btype\s+[A-Za-z_$]\w*(?:<[^;=]*>)?\s*=|\bclass\s+[^{=;]*|\b(?:case|default|extends|implements|satisfies|as|` +
		`return|yield|throw|await)\b|=>|[!=<>]=+|\?\.|[?:(){};,=|&]`)
	nextBrace = map[string]string{
		"=>": blockBrace, "=": valueBrace, "extends": typeBrace, "implements": typeBrace, "as": typeBrace, "satisfies": typeBrace,
		"return": valueBrace, "yield": valueBrace, "throw": valueBrace, "await": valueBrace,
	}
)

type typeReader struct {
	stack     []string
	questions []int
	next      string
	inCase    bool
	lastByte  byte
}

func newTypeReader() *typeReader { return &typeReader{questions: []int{0}} }

func (r *typeReader) top() string {
	if len(r.stack) == 0 {
		return ""
	}
	return r.stack[len(r.stack)-1]
}

func (r *typeReader) read(text string) bool {
	loose := false
	for _, at := range typeToken.FindAllStringIndex(text, -1) {
		loose = r.token(text, at[0], at[1]) || loose
	}
	if trimmed := strings.TrimSpace(text); trimmed != "" {
		r.lastByte = trimmed[len(trimmed)-1]
	}
	return loose
}

func (r *typeReader) token(text string, from, to int) bool {
	token, last := text[from:to], len(r.questions)-1
	brace, known := nextBrace[token]
	switch {
	case known:
		r.next = brace
	case strings.HasPrefix(token, "interface"):
		r.next = faceBrace
	case strings.HasPrefix(token, "type"):
		r.next = typeBrace
	case strings.HasPrefix(token, "class"):
		r.next = classBrace
	case token == "?" && !strings.HasPrefix(strings.TrimSpace(text[to:]), ":"):
		r.questions[last]++
		r.next = valueBrace
	case token == ":":
		return r.colon(text, from)
	case token == "(" || token == "{":
		r.open(text[:from], token)
	case token == ")" || token == "}":
		if len(r.stack) > 0 {
			r.stack, r.questions = r.stack[:len(r.stack)-1], r.questions[:last]
		}
		r.next = ""
		if token == ")" {
			r.next = blockBrace
		}
	case token == ";":
		r.questions[last], r.next, r.inCase = 0, "", false
	case token == "case" || token == "default":
		r.inCase = true
	case token == "," && r.next != typeBrace:
		r.next = valueBrace
	case (token == "|" || token == "&") && r.top() != valueBrace && r.next != valueBrace:
		r.next = typeBrace
	}
	return false
}

func (r *typeReader) colon(text string, from int) bool {
	top, last := r.top(), len(r.questions)-1
	opensLine := strings.HasPrefix(strings.TrimSpace(text), ":") && from == strings.Index(text, ":")
	pending := r.questions[last] > 0 && top != typeBrace
	isTernary := pending || (opensLine && top != typeBrace && top != classBrace)
	if pending {
		r.questions[last]--
	}
	switch {
	case isTernary || top == valueBrace:
		r.next = valueBrace
	case r.inCase:
		r.next = blockBrace
	default:
		r.next = typeBrace
	}
	r.inCase = false
	return !isTernary && top != valueBrace && looseType.MatchString(text[from:])
}

func (r *typeReader) open(before, token string) {
	top, previous := r.top(), r.lastByte
	if trimmed := strings.TrimSpace(before); trimmed != "" {
		previous = trimmed[len(trimmed)-1]
	}
	kind := r.next
	if kind == faceBrace {
		kind = typeBrace
	} else if kind == typeBrace && strings.IndexByte(":=<,|&", previous) < 0 {
		kind = blockBrace
	}
	switch {
	case token == "(":
		kind = paren
	case top == typeBrace || top == valueBrace:
		kind = top
	case kind == "" && top == paren:
		kind = valueBrace
	case kind == "":
		kind = blockBrace
	}
	r.stack, r.questions = append(r.stack, kind), append(r.questions, 0)
	r.next = ""
	if token == "(" {
		r.next = valueBrace
	}
}
