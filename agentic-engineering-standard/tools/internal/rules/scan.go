package rules

import (
	"regexp"
	"slices"
	"strings"
)

const (
	codeKind    = "code"
	commentKind = "comment"
)

type piece struct {
	line int
	kind string
	text string
}

var (
	slashLanguages = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs .go .rs .java .kt .kts .scala .cs .dart .swift .c .h .cc .cpp .hpp .php")
	hashLanguages  = strings.Fields(".py .rb .sh .bash .zsh .ex .exs .php")
	styleLanguages = strings.Fields(".css .scss .less")
	markup         = strings.Fields(".vue .svelte .html .astro")
	shells         = strings.Fields(".sh .bash .zsh")
	scripts        = strings.Fields(".ts .tsx .mts .cts .js .jsx .mjs .cjs")

	regexKeyword   = regexp.MustCompile(`(?:^|[^\w$])(?:return|typeof|case|in|of|delete|void|throw|yield|await)$`)
	jsxText        = regexp.MustCompile(`(?:^|[\s(>{}])<[A-Za-z][^<>]*>[^{}<>(][^{}<>]*$`)
	rustChar       = regexp.MustCompile(`^'(?:[^'\\\n]|\\(?:x[0-9a-fA-F]{2}|u\{[0-9a-fA-F]+\}|.))'`)
	rustRaw        = regexp.MustCompile(`^b?r(#*)"`)
	phpColor       = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}[;\s'"})]`)
	heredocStart   = regexp.MustCompile(`^<<-?\s*(['"]?)([A-Za-z_]\w*)(['"]?)`)
	openArithmetic = regexp.MustCompile(`\(\([^)]*$`)
	rubyLiteral    = regexp.MustCompile(`^%[wWiIqQ]?[\[({<|]`)
	embedded       = regexp.MustCompile(`(?is)<(script|style)\b([^>]*)>(.*?)</(?:script|style)>`)
	typedScript    = regexp.MustCompile(`(?i)\blang\s*=\s*['"]tsx?['"]`)
	frontmatter    = regexp.MustCompile(`(?s)\A\s*---\n(.*?)\n---`)
	markupComment  = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)|\{\s*/\*.*?\*/`)
	closers        = map[byte]byte{'[': ']', '(': ')', '{': '}', '<': '>', '|': '|'}
)

func isSource(suffix string) bool {
	return suffix == ".sql" || slices.Contains(slashLanguages, suffix) || slices.Contains(hashLanguages, suffix) || slices.Contains(styleLanguages, suffix) || slices.Contains(markup, suffix)
}

type scanner struct {
	text    string
	suffix  string
	at      int
	line    int
	code    strings.Builder
	pieces  []piece
	heredoc string
	tagged  bool
}

func scan(text, suffix string) []piece {
	if slices.Contains(markup, suffix) {
		return scanMarkup(text, suffix)
	}
	s := scanner{text: text, suffix: suffix, line: 1, tagged: suffix == ".php" && strings.Contains(text, "<?")}
	for s.at < len(text) {
		s.step()
	}
	s.flush()
	return s.pieces
}

type section struct {
	line  int
	text  string
	kind  string
	typed bool
}

func sections(text, suffix string) (found []section, rest string) {
	rest = text
	take := func(from, to int, kind string, typed bool) {
		found = append(found, section{strings.Count(text[:from], "\n"), text[from:to], kind, typed})
		blank := strings.Map(func(letter rune) rune {
			if letter == '\n' {
				return letter
			}
			return -1
		}, text[from:to])
		rest = rest[:from] + blank + strings.Repeat(" ", to-from-len(blank)) + rest[to:]
	}
	if at := frontmatter.FindStringSubmatchIndex(text); at != nil && suffix == ".astro" {
		take(at[2], at[3], ".ts", true)
	}
	for _, at := range embedded.FindAllStringSubmatchIndex(text, -1) {
		if strings.EqualFold(text[at[2]:at[3]], "style") {
			take(at[6], at[7], ".scss", false)
		} else {
			take(at[6], at[7], ".ts", suffix == ".astro" || typedScript.MatchString(text[at[4]:at[5]]))
		}
	}
	return found, rest
}

func scanMarkup(text, suffix string) []piece {
	parts, rest := sections(text, suffix)
	var found []piece
	for _, part := range parts {
		for _, item := range scan(part.text, part.kind) {
			item.line += part.line
			found = append(found, item)
		}
	}
	for _, at := range markupComment.FindAllStringIndex(rest, -1) {
		found = append(found, piece{strings.Count(rest[:at[0]], "\n") + 1, commentKind, rest[at[0]:at[1]]})
	}
	return found
}

func (s *scanner) flush() {
	if text := s.code.String(); strings.TrimSpace(text) != "" {
		s.pieces = append(s.pieces, piece{s.line, codeKind, text})
	}
	s.code.Reset()
}

func (s *scanner) skip(end int, kind string) {
	end = min(end, len(s.text))
	if kind == "" {
		s.code.WriteString(`""`)
	} else {
		s.pieces = append(s.pieces, piece{s.line, kind, s.text[s.at:end]})
	}
	s.line += strings.Count(s.text[s.at:end], "\n")
	s.at = end
}

func (s *scanner) find(mark string, from int) int {
	from = min(from, len(s.text))
	if at := strings.Index(s.text[from:], mark); at >= 0 {
		return from + at + len(mark)
	}
	return len(s.text)
}

func (s *scanner) before() byte {
	if s.at == 0 {
		return 0
	}
	return s.text[s.at-1]
}

func (s *scanner) is(group []string) bool { return slices.Contains(group, s.suffix) }

func (s *scanner) step() {
	letter, rest := s.text[s.at], s.text[s.at:]
	switch {
	case letter == '\n':
		s.newline()
	case s.skipLiteral(letter, rest), s.skipComment(letter, rest):
	case s.is(shells) && letter == '<' && s.startsHeredoc(rest):
	default:
		s.code.WriteByte(letter)
		s.at++
	}
}

func (s *scanner) newline() {
	s.flush()
	s.line++
	s.at++
	if s.heredoc == "" {
		return
	}
	stop := regexp.MustCompile(`(?m)^\t*` + regexp.QuoteMeta(s.heredoc) + `$`).FindStringIndex(s.text[s.at:])
	end := len(s.text)
	if stop != nil {
		end = s.at + stop[1]
	}
	s.line += strings.Count(s.text[s.at:end], "\n")
	s.at = end
	s.heredoc = ""
}

func (s *scanner) startsHeredoc(rest string) bool {
	found := heredocStart.FindStringSubmatch(rest)
	if found == nil || s.before() == '<' || s.before() == '(' || openArithmetic.MatchString(s.code.String()) {
		return false
	}
	s.heredoc = found[2]
	s.code.WriteString(found[0])
	s.at += len(found[0])
	return true
}

func (s *scanner) skipLiteral(letter byte, rest string) bool {
	quotes := "\"'`"
	if s.is(hashLanguages) || s.suffix == ".sql" {
		quotes = "\"'"
	}
	switch {
	case s.suffix == ".rs" && rustRaw.MatchString(rest):
		start := rustRaw.FindStringSubmatch(rest)
		s.skip(s.find(`"`+start[1], s.at+len(start[0])), "")
	case s.suffix == ".rs" && letter == '\'':
		if found := rustChar.FindString(rest); found != "" {
			s.skip(s.at+len(found), "")
			return true
		}
		return false
	case s.suffix == ".py" && (strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''")):
		kind := ""
		if s.isDocstring() {
			kind = commentKind
		}
		s.skip(s.find(rest[:3], s.at+3), kind)
	case strings.IndexByte(quotes, letter) >= 0 && (!s.is(shells) || s.before() != '\\'):
		s.skip(s.quotedEnd(s.at), "")
	case s.suffix == ".rb" && rubyLiteral.MatchString(rest) && strings.IndexByte(" \t\n=([,", s.before()) >= 0:
		open := rubyLiteral.FindString(rest)
		s.skip(s.find(string(closers[open[len(open)-1]]), s.at+len(open)), "")
	case s.is(scripts) && letter == '/' && !strings.HasPrefix(rest, "//") && !strings.HasPrefix(rest, "/*") && startsRegex(s.code.String()):
		s.skip(regexEnd(s.text, s.at), "")
	default:
		return false
	}
	return true
}

func (s *scanner) isDocstring() bool {
	if strings.TrimSpace(s.code.String()) != "" {
		return false
	}
	for index := len(s.pieces) - 1; index >= 0; index-- {
		if s.pieces[index].kind == codeKind {
			return strings.HasSuffix(strings.TrimSpace(s.pieces[index].text), ":")
		}
	}
	return true
}

func startsRegex(before string) bool {
	trimmed := strings.TrimRight(before, " \t")
	if trimmed == "" || strings.HasSuffix(trimmed, "++") || strings.HasSuffix(trimmed, "--") {
		return false
	}
	return strings.IndexByte("(,=:[!&|?{};+-*%~^", trimmed[len(trimmed)-1]) >= 0 || regexKeyword.MatchString(trimmed)
}

func regexEnd(text string, at int) int {
	inClass := false
	for at++; at < len(text) && text[at] != '\n' && (inClass || text[at] != '/'); at++ {
		inClass = (inClass || text[at] == '[') && text[at] != ']'
		if text[at] == '\\' {
			at++
		}
	}
	return min(at+1, len(text))
}

func (s *scanner) quotedEnd(start int) int {
	quote, isShell := s.text[start], s.is(shells)
	at := start + 1
	for at < len(s.text) && s.text[at] != quote {
		switch letter := s.text[at]; {
		case letter == '\n' && quote != '`' && !isShell:
			return at + 1
		case letter == '\\' && !(isShell && quote == '\'') && !(s.suffix == ".go" && quote == '`'):
			at += 2
		case quote == '`' && s.is(scripts) && strings.HasPrefix(s.text[at:], "${"):
			at = s.nestedEnd(at+2, '{', '}')
		case quote == '"' && isShell && strings.HasPrefix(s.text[at:], "$("):
			at = s.nestedEnd(at+2, '(', ')')
		default:
			at++
		}
	}
	return min(at+1, len(s.text))
}

func (s *scanner) nestedEnd(at int, open, shut byte) int {
	for depth := 1; at < len(s.text); at++ {
		switch letter := s.text[at]; {
		case letter == '"' || letter == '\'' || (letter == '`' && s.is(scripts)):
			at = s.quotedEnd(at) - 1
		case letter == '\\':
			at++
		case letter == open:
			depth++
		case letter == shut:
			if depth--; depth == 0 {
				return at + 1
			}
		}
	}
	return len(s.text)
}

func (s *scanner) skipComment(letter byte, rest string) bool {
	blocks := s.is(slashLanguages) || s.is(styleLanguages) || s.suffix == ".sql"
	isJSX := s.suffix == ".tsx" || s.suffix == ".jsx"
	switch {
	case blocks && strings.HasPrefix(rest, "/*"):
		s.skip(s.find("*/", s.at+2), commentKind)
	case s.tagged && strings.HasPrefix(rest, "<!--"):
		s.skip(s.find("-->", s.at+4), commentKind)
	case (s.is(slashLanguages) || s.suffix == ".scss" || s.suffix == ".less") && strings.HasPrefix(rest, "//") && s.before() != ':' && !(isJSX && jsxText.MatchString(s.code.String())),
		letter == '#' && s.isHashComment(rest),
		s.suffix == ".sql" && strings.HasPrefix(rest, "--"):
		end := s.find("\n", s.at)
		if end < len(s.text) || strings.HasSuffix(s.text, "\n") {
			end--
		}
		s.skip(end, commentKind)
	default:
		return false
	}
	return true
}

func (s *scanner) isHashComment(rest string) bool {
	if !s.is(hashLanguages) || strings.HasPrefix(rest, "#[") || (s.suffix == ".php" && phpColor.MatchString(rest)) {
		return false
	}
	if s.tagged && strings.LastIndex(s.text[:s.at], "<?") <= strings.LastIndex(s.text[:s.at], "?>") {
		return false
	}
	return s.at == 0 || strings.IndexByte(" \t\n;(", s.before()) >= 0
}
