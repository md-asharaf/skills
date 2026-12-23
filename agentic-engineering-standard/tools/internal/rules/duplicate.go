package rules

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const copiedLines = 10

var (
	spaces      = regexp.MustCompile(`\s+`)
	importStart = regexp.MustCompile(`^(?:import\b|export\s*(?:\*|\{|type\s*\{)|from\s+\S+\s+import\b)`)
	hasWord     = regexp.MustCompile(`[A-Za-z_]`)
)

type place struct {
	path string
	line int
}

func comparableLines(file sourceFile) []piece {
	var found []piece
	depth, inImport := 0, false
	for _, item := range file.pieces {
		if item.kind != codeKind {
			continue
		}
		text := spaces.ReplaceAllString(strings.TrimSpace(item.text), " ")
		if inImport = inImport || importStart.MatchString(text); inImport {
			depth += strings.Count(text, "{") + strings.Count(text, "(") - strings.Count(text, "}") - strings.Count(text, ")")
			if depth <= 0 {
				depth, inImport = 0, false
			}
			continue
		}
		if hasWord.MatchString(text) && !strings.HasPrefix(text, "from ") {
			found = append(found, piece{item.line, codeKind, text})
		}
	}
	return found
}

func checkDuplicates(files []sourceFile, changed []string, staged bool, allow allowances) []string {
	seen, reported := map[[sha256.Size]byte]place{}, map[[2]string]bool{}
	var found []string
	for _, file := range files {
		if file.isTest || allow.covers(file.path, "duplication") || !(slices.Contains(slashLanguages, file.suffix) || slices.Contains(hashLanguages, file.suffix)) {
			continue
		}
		lines := comparableLines(file)
		isChanged := !staged || slices.Contains(changed, file.path)
		for index := 0; index+copiedLines <= len(lines); index++ {
			var texts [copiedLines]string
			for offset := range copiedLines {
				texts[offset] = lines[index+offset].text
			}
			key := sha256.Sum256([]byte(strings.Join(texts[:], "\n")))
			here := place{file.path, lines[index].line}
			first, repeated := seen[key]
			if !repeated {
				seen[key] = here
				continue
			}
			pair := [2]string{min(first.path, here.path), max(first.path, here.path)}
			if first.path == here.path || reported[pair] || (!isChanged && !slices.Contains(changed, first.path)) {
				continue
			}
			reported[pair] = true
			if !isChanged {
				first, here = here, first
			}
			found = append(found, fmt.Sprintf("%s:%d duplication: %d+ code lines duplicate %s:%d", here.path, here.line, copiedLines, first.path, first.line))
		}
	}
	return found
}
