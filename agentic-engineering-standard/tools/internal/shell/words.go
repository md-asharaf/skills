package shell

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

func (w *walker) text(word *syntax.Word) string {
	if word == nil {
		return ""
	}
	var built strings.Builder
	for _, part := range word.Parts {
		built.WriteString(w.partText(part, false))
	}
	return built.String()
}

func (w *walker) partText(part syntax.WordPart, quoted bool) string {
	switch found := part.(type) {
	case *syntax.Lit:
		return unescape(found.Value, quoted)
	case *syntax.SglQuoted:
		return found.Value
	case *syntax.DblQuoted:
		var built strings.Builder
		for _, inner := range found.Parts {
			built.WriteString(w.partText(inner, true))
		}
		return built.String()
	case *syntax.ParamExp:
		return w.parameter(found)
	}
	return w.raw(part)
}

func (w *walker) parameter(expansion *syntax.ParamExp) string {
	if expansion.Param == nil || expansion.Exp != nil || expansion.Repl != nil || expansion.Slice != nil || expansion.Length {
		return w.raw(expansion)
	}
	name := expansion.Param.Value
	if found, known := w.variables[name]; known {
		w.sawUnsure = w.sawUnsure || found.isUnsure || w.changing[name]
		return found.value
	}
	if name == "PWD" {
		return w.start
	}
	if name == "HOME" {
		return "~"
	}
	return "$" + name
}

func (w *walker) raw(node syntax.Node) string {
	from, to := int(node.Pos().Offset()), int(node.End().Offset())
	if from < 0 || to > len(w.source) || from > to {
		return "$"
	}
	return w.source[from:to]
}

func unescape(value string, quoted bool) string {
	if !strings.Contains(value, "\\") {
		return value
	}
	var built strings.Builder
	for index := 0; index < len(value); index++ {
		if value[index] == '\\' && index+1 < len(value) {
			next := value[index+1]
			if next == '\n' {
				index++
				continue
			}
			if !quoted || strings.IndexByte("$`\"\\", next) >= 0 {
				index++
			}
		}
		built.WriteByte(value[index])
	}
	return built.String()
}

func isQuoted(word *syntax.Word) bool {
	for _, part := range word.Parts {
		switch part.(type) {
		case *syntax.SglQuoted, *syntax.DblQuoted:
			return true
		}
	}
	return false
}

func pipedText(stmt *syntax.Stmt) string {
	plain := walker{variables: variables{}}
	for _, redirect := range stmt.Redirs {
		if redirect.Hdoc != nil {
			return plain.text(redirect.Hdoc)
		}
	}
	call, isCall := stmt.Cmd.(*syntax.CallExpr)
	if !isCall || len(call.Args) == 0 {
		return ""
	}
	if name := plain.text(call.Args[0]); name != "echo" && name != "printf" {
		return ""
	}
	var words []string
	for _, word := range call.Args[1:] {
		if text := plain.text(word); !strings.HasPrefix(text, "-") {
			words = append(words, text)
		}
	}
	return strings.Join(words, " ")
}
