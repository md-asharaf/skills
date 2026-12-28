package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	suppression = regexp.MustCompile(`eslint-disable|@ts-ignore|@ts-expect-error|@ts-nocheck|biome-ignore|\bnoqa\b|type:\s*ignore|pragma:\s*no cover|//\s*nolint` +
		`|@SuppressWarnings|@(?:file:)?Suppress\(|#!?\[expect\(|#\[allow\(|#!\[allow\(|@phpstan-ignore|@psalm-suppress|#pragma warning disable|\[SuppressMessage` +
		`|//\s*ignore(_for_file)?:|istanbul ignore|c8 ignore|prettier-ignore|rubocop:disable|deno-lint-ignore`)
	allowedComment = regexp.MustCompile(`^#!|^///\s*<reference|^//go:|^//\s*Code generated\b|^#\s*-\*-.*coding|^/\*!?\s*@vite-ignore\s*\*/$` +
		`|^--> statement-breakpoint$|^(?://|/\*!?|#)\s*SPDX-License-Identifier:|^/\*[*!]?\s*[@#](?:__PURE__|__NO_SIDE_EFFECTS__)` +
		`|^/\*[*!]?\s*@(?:jsxImportSource|vitest-environment)\b[^\n]*\*/$|^/\*\s*webpackChunkName:|^//\s*@vitest-environment\b`)

	neverCast  = regexp.MustCompile(`\bas\s+never\b`)
	scriptType = regexp.MustCompile(`\bas\s+unknown\s+as\b|\bas\s+any\b|<\s*any(?:\[\])?\s*[,>]|[<,]\s*any(?:\[\])?\s*>|=\s*any\s*(?:[;>,]|$)|\bany\[\]` +
		`|(?:^|[|,(\s])&\s*any\b|\|\s*any\b|\bas\s+(?:Function|Object)\b|\bas\s+\{\}\s*(?:[;,)|&.\n]|$)`)
	anyValue      = regexp.MustCompile(`:\s*any\b`)
	proseAfter    = regexp.MustCompile(`^(?:\s*<|\s+[A-Za-z])`)
	typeAfter     = regexp.MustCompile(`^\s+(?:extends|is|in|of|as)\b`)
	looseType     = regexp.MustCompile(`^:\s*(?:Function|Object)\b\s*(?:$|[^.(\s])|^:\s*\{\}\s*(?:[=;,)|&\n]|$)`)
	pythonCast    = regexp.MustCompile(`\bcast\s*\(`)
	castImport    = regexp.MustCompile(`(?s)from\s+typing(?:_extensions)?\s+import\s+(?:\([^)]*\bcast\b|[^\n(]*\bcast\b)`)
	pythonAny     = regexp.MustCompile(`(?::\s*|->\s*|\[\s*|,\s*|\|\s*)(?:typing\.)?Any\b|\bAny\s*\|`)
	pythonImport  = regexp.MustCompile(`^\s*(?:from|import)\s`)
	goInterface   = regexp.MustCompile(`\binterface\s*\{\s*\}|(?::\s*|map\[[^\]]+\]|\[\]|\bvar\s+\w+\s+)any\b`)
	goTypeParams  = regexp.MustCompile(`\[(?:[^\[\]]|\[[^\[\]]*\])*\]`)
	goDeclaration = regexp.MustCompile(`(?:\b[a-z_]|[(,]\s*[A-Z])\w*\s+any\s*[,)]|\btype\s+\w+\s+(?:=\s*)?any\b|\)\s*\(?any\b|^\s*\w+\s+any\s*(?:"|$)`)
	dynamicType   = regexp.MustCompile(`(?:^|[^.\w])dynamic(?:\s+[A-Za-z_]\w*|\s*[,>)])`)
	notNull       = regexp.MustCompile(`[\w)\]"}>]!!(?:[^=]|$)`)
	otherTypes    = map[string]*regexp.Regexp{
		".go": goInterface, ".kt": notNull, ".kts": notNull, ".cs": dynamicType, ".dart": dynamicType,
		".rs": regexp.MustCompile(`\bunsafe\s*\{|\bunsafe\s+fn\b|\b(?:std::mem::|mem::)?transmute\b`),
	}
	suppressionWords = []string{"disable", "@ts-", "ignore", "noqa", "nolint", "Suppress", "suppress", "expect(", "allow(", "no cover"}
	typescript       = strings.Fields(".ts .tsx .mts .cts .vue .svelte .astro")
)

func short(text string) string {
	letters := []rune(strings.TrimSpace(text))
	line, _, _ := strings.Cut(string(letters[:min(len(letters), 80)]), "\n")
	return line
}

func checkPieces(file sourceFile, allow allowances) []string {
	var found []string
	report := func(line int, rule, text string) {
		if !allow.covers(file.path, rule) {
			found = append(found, fmt.Sprintf("%s:%d %s: %s", file.path, line, rule, short(text)))
		}
	}
	castsTypes := castImport.MatchString(file.text)
	silences := containsAny(file.text, suppressionWords)
	for _, item := range file.pieces {
		text := strings.TrimSpace(item.text)
		switch {
		case silences && suppression.MatchString(text):
			report(item.line, "suppression", text)
		case item.kind == commentKind:
			if !allowedComment.MatchString(text) {
				report(item.line, "comment", text)
			}
		case !file.isTest && bypassesTypes(file.suffix, item.text, castsTypes):
			report(item.line, "type-bypass", text)
		}
	}
	if slices.Contains(typescript, file.suffix) {
		for _, item := range scriptBypasses(file) {
			report(item.line, "type-bypass", item.text)
		}
	}
	return found
}

func bypassesTypes(suffix, text string, castsTypes bool) bool {
	if suffix == ".py" {
		usesCast := pythonCast.MatchString(text) && (castsTypes || strings.Contains(text, "typing.cast"))
		return usesCast || (pythonAny.MatchString(text) && !pythonImport.MatchString(text))
	}
	pattern := otherTypes[suffix]
	return (pattern != nil && pattern.MatchString(text)) || (suffix == ".go" && goDeclaration.MatchString(goTypeParams.ReplaceAllString(text, "")))
}

func containsAny(text string, words []string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(text, word) })
}

func usesAnyType(text string) bool {
	return slices.ContainsFunc(anyValue.FindAllStringIndex(text, -1), func(at []int) bool {
		after := text[at[1]:]
		return !proseAfter.MatchString(after) || typeAfter.MatchString(after)
	})
}

func scriptBypasses(file sourceFile) []piece {
	parts := []section{{0, file.text, file.suffix, true}}
	if slices.Contains(markup, file.suffix) {
		parts, _ = sections(file.text, file.suffix)
	}
	var found []piece
	for _, part := range parts {
		if !part.typed {
			continue
		}
		reader := newTypeReader()
		pieces := file.pieces
		if part.kind != file.suffix {
			pieces = scan(part.text, part.kind)
		}
		for _, item := range pieces {
			if item.kind != codeKind {
				continue
			}
			hasAny := strings.Contains(item.text, "any")
			isCast := hasAny || strings.Contains(item.text, "as ")
			loose := reader.read(item.text)
			if loose || (isCast && scriptType.MatchString(item.text)) || (hasAny && usesAnyType(item.text)) || (isCast && !file.isTest && neverCast.MatchString(item.text)) {
				item.line += part.line
				found = append(found, item)
			}
		}
	}
	return found
}
