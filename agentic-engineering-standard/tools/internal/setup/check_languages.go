package setup

import (
	"encoding/json"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/project"
)

var (
	sampleFolders  = []string{"examples", "example", "fixtures", "__fixtures__", "generated"}
	promiseError   = regexp.MustCompile(`(?:noFloatingPromises|no-floating-promises)"\s*:\s*(?:\[\s*|\{\s*"level"\s*:\s*)?"(?:error|deny)"`)
	complexityRule = regexp.MustCompile(`complexity|max-depth|max-lines-per-function`)
	strictOff      = regexp.MustCompile(`"strict"\s*:\s*false`)
	strictOn       = regexp.MustCompile(`"strict"\s*:\s*true`)
	extendsField   = regexp.MustCompile(`"extends"\s*:\s*(\[[^\]]*\]|"[^"]*")`)
	quotedText     = regexp.MustCompile(`"([^"]+)"`)
	pythonTypes    = regexp.MustCompile(`tool\.mypy|tool\.pyright|\[mypy`)
	pythonStrict   = regexp.MustCompile(`strict\s*=\s*[Tt]rue|"typeCheckingMode"\s*:\s*"strict"`)
	driftCheck     = regexp.MustCompile(`drizzle-kit\s+check|prisma\s+migrate\s+diff|alembic\s+check|makemigrations\s+--check|sqlx\s+migrate\s+info|squawk|strong_migrations|django-migration-linter`)
	biomeFiles     = []string{"biome.json", "biome.jsonc"}
	oxlintFiles    = []string{"oxlintrc.json", ".oxlintrc.json"}
	layerFiles     = strings.Fields(".dependency-cruiser.js .dependency-cruiser.cjs .dependency-cruiser.mjs .importlinter .golangci.yml .golangci.yaml deptrac.yaml deptrac.yml")
	migrationNames = []string{"migrations", "drizzle", "alembic"}
	simpleChecks   = []struct {
		language string
		files    []string
		pattern  *regexp.Regexp
		text     string
	}{
		{"go", []string{".golangci.y*ml"}, nil, "go: golangci-lint with errcheck, depguard, forbidigo, noctx"},
		{"rust", []string{"Cargo.toml", "clippy.toml", "config.toml", "*.rs"}, regexp.MustCompile(`unused_must_use|clippy|\[lints`), "rust: clippy with -D warnings and deny(unused_must_use)"},
		{"jvm", []string{"*.gradle*", "pom.xml"}, regexp.MustCompile(`errorprone|detekt|archunit`), "jvm: Error Prone or detekt with warnings as errors, ArchUnit for layers"},
		{"dotnet", []string{"*.csproj", "Directory.Build.props"}, regexp.MustCompile(`TreatWarningsAsErrors`), "dotnet: <TreatWarningsAsErrors>, <Nullable>enable</Nullable>, CS4014 as error, NetArchTest"},
		{"php", []string{"phpstan.neon*", "psalm.xml"}, nil, "php: PHPStan or Psalm at max level, deptrac for layers"},
		{"ruby", []string{".rubocop.yml"}, nil, "ruby: rubocop with no disabled cops, strong_migrations, bullet for N+1"},
		{"dart", []string{"analysis_options.yaml"}, regexp.MustCompile(`strict-casts`), "dart: analysis_options.yaml with strict-casts, strict-inference, unawaited_futures, avoid_print"},
		{"elixir", []string{"mix.exs"}, regexp.MustCompile(`:credo|:dialyxir`), "elixir: credo --strict, dialyzer and mix compile --warnings-as-errors"},
		{"deno", []string{"deno.json*"}, nil, "deno: deno.json, with deno check, deno lint and deno test in the gates"},
		{"swift", []string{".swiftlint.yml"}, nil, "swift: SwiftLint with warnings as errors"},
	}
)

func (s *setup) named(globs ...string) []string {
	return slices.DeleteFunc(slices.Clone(s.files), func(name string) bool {
		return !slices.ContainsFunc(globs, func(glob string) bool {
			matched, err := path.Match(glob, path.Base(name))
			return err == nil && matched
		})
	})
}

func (s *setup) checkLanguages() {
	uses := func(name string) bool { return slices.Contains(s.parts.Languages, name) }
	needIf := func(isMissing bool, check, text string) {
		if isMissing {
			s.need(check, text)
		}
	}
	hasComplexity := s.lintsWith(complexityRule) || len(s.matching(biomeFiles...)) > 0
	const complexity = ": complexity or function-size lint rule (complexity, max-depth, max-lines-per-function)"
	if uses("typescript") {
		needIf(!s.catchesPromises(), "types-and-lint", "typescript: @typescript-eslint/no-floating-promises (ignoreVoid false) and no-misused-promises")
		needIf(!hasComplexity, "types-and-lint", "typescript"+complexity)
		needIf(!s.isStrictTypeScript(), "types-and-lint", "typescript: tsconfig strict: true")
	}
	if uses("javascript") {
		hasPromises := s.lintsWith(regexp.MustCompile(`catch-or-return|no-floating-promises`)) || len(s.matching(slices.Concat(biomeFiles, oxlintFiles)...)) > 0
		needIf(!hasPromises, "types-and-lint", "javascript: eslint-plugin-promise catch-or-return and no-console (or move to TypeScript for no-floating-promises)")
		needIf(!hasComplexity, "types-and-lint", "javascript"+complexity)
	}
	if uses("python") {
		s.checkPython()
	}
	for _, check := range simpleChecks {
		if !uses(check.language) {
			continue
		}
		files := s.named(check.files...)
		isPresent := len(files) > 0 && (check.pattern == nil || s.anyMatches(files, check.pattern))
		needIf(!isPresent, "types-and-lint", check.text)
	}
	if len(s.parts.Servers) > 0 {
		needIf(!s.exists(semgrepFile) && len(s.matching(layerFiles...)) == 0, "architecture", "backend: architecture boundary or AST gate (scripts/checks/semgrep.yml, dependency-cruiser, import-linter, or ArchUnit)")
	}
	s.checkMigrations()
	if len(s.parts.UIs) > 0 {
		hasLint := s.lintsWith(regexp.MustCompile(`jsx-a11y|vuejs-accessibility`)) || s.anyMatches(s.named("*.json", "*.js", "*.mjs", "*.ts", "*.mts", "*.dart"), regexp.MustCompile(`stylelint|declaration-strict-value|meetsGuideline`))
		needIf(!hasLint, "ui-checks", "frontend: accessibility or token lint (eslint-plugin-jsx-a11y, vuejs-accessibility, stylelint, or meetsGuideline)")
		hasRunner := s.anyMatches(s.named("package.json", "pubspec.yaml", "*.config.*"), regexp.MustCompile(`playwright|cypress|@testing-library|vitest|jest|storybook|flutter_test|golden`))
		needIf(!hasRunner, "ui-checks", "frontend: UI state, accessibility, or viewport test runner (Playwright, Testing Library, Storybook, or Flutter golden)")
	}
}

func (s *setup) lintsWith(pattern *regexp.Regexp) bool {
	files := s.named("eslint.config.*", ".eslintrc*")
	for _, name := range s.files {
		parts := strings.Split(name, "/")
		if len(parts) > 2 && parts[0] == "packages" && strings.Contains(parts[1], "eslint") && slices.Contains([]string{".js", ".mjs", ".ts", ".mts"}, path.Ext(name)) {
			files = append(files, name)
		}
	}
	return s.anyMatches(files, pattern)
}

func (s *setup) catchesPromises() bool {
	active := ""
	for _, name := range s.matching(slices.Concat(biomeFiles, oxlintFiles)...) {
		for line := range strings.Lines(s.read(name)) {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") {
				active += line
			}
		}
	}
	return promiseError.MatchString(active) || s.lintsWith(regexp.MustCompile(`no-floating-promises`))
}

func (s *setup) checkPython() {
	configs := s.matching("mypy.ini", ".mypy.ini", "pyrightconfig.json")
	shared := s.matching("pyproject.toml", "setup.cfg")
	if len(configs) == 0 && !s.anyMatches(shared, pythonTypes) {
		s.need("types-and-lint", "python: strict type checking (mypy --strict or pyright strict)")
	} else if !s.anyMatches(append(configs, shared...), pythonStrict) {
		s.need("types-and-lint", "python: mypy/pyright config must enable strict mode")
	}
}

func (s *setup) checkMigrations() {
	folders := append(slices.Clone(migrationNames), "prisma/migrations", "apps/api/drizzle", "apps/api/migrations")
	for _, folder := range s.parts.Servers {
		for _, name := range migrationNames {
			folders = append(folders, path.Join(folder, name))
		}
	}
	files := append(s.matching(".github/workflows/*", ".gitlab-ci.y*ml"), slices.DeleteFunc(slices.Clone(s.files), func(name string) bool { return !strings.HasPrefix(name, "scripts/") })...)
	if slices.ContainsFunc(folders, s.exists) && !s.anyMatches(append(files, gatesFile), driftCheck) {
		s.need("migrations", "migrations: drift or destructive-DDL check (drizzle-kit check, prisma migrate diff, alembic check, squawk)")
	}
}

type workspacePackage struct {
	folder  string
	exports map[string]string
}

func (s *setup) workspacePackages() map[string]workspacePackage {
	found := map[string]workspacePackage{}
	for _, name := range s.named("package.json") {
		var about struct {
			Name    string                     `json:"name"`
			Exports map[string]json.RawMessage `json:"exports"`
		}
		if err := json.Unmarshal([]byte(s.read(name)), &about); err != nil && about.Name == "" {
			continue
		}
		item := workspacePackage{path.Dir(name), map[string]string{}}
		for key, raw := range about.Exports {
			var target string
			if json.Unmarshal(raw, &target) == nil {
				item.exports[key] = target
			}
		}
		found[about.Name] = item
	}
	return found
}

func (s *setup) isStrictTypeScript() bool {
	configs := slices.DeleteFunc(s.named("tsconfig*.json"), func(name string) bool {
		isSample := slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool { return slices.Contains(sampleFolders, part) })
		return isSample || isSolution(s.read(name))
	})
	packages := s.workspacePackages()
	return len(configs) > 0 && !slices.ContainsFunc(configs, func(name string) bool { return !s.isStrict(name, packages) })
}

func isSolution(text string) bool {
	has := func(pattern string) bool { return regexp.MustCompile(pattern).MatchString(text) }
	hasFiles := has(`"files"\s*:`) && !has(`"files"\s*:\s*\[\s*\]`)
	return has(`"references"\s*:`) && !has(`"include"\s*:|"extends"\s*:|"strict"\s*:`) && !hasFiles
}

func (s *setup) isStrict(name string, packages map[string]workspacePackage) bool {
	var seen []string
	for queue := []string{name}; len(queue) > 0; queue = queue[1:] {
		name := queue[0]
		if name == "" || slices.Contains(seen, name) {
			continue
		}
		seen = append(seen, name)
		text := s.read(name)
		if strictOff.MatchString(text) {
			return false
		}
		if strictOn.MatchString(text) {
			return true
		}
		if extends := extendsField.FindStringSubmatch(text); extends != nil {
			for _, target := range quotedText.FindAllStringSubmatch(extends[1], -1) {
				queue = append(queue, s.extended(name, target[1], packages))
			}
		}
	}
	return false
}

func (s *setup) extended(name, target string, packages map[string]workspacePackage) string {
	place := path.Join(path.Dir(name), target)
	if !strings.HasPrefix(target, ".") {
		count := 1
		if strings.HasPrefix(target, "@") {
			count = 2
		}
		parts := strings.Split(target, "/")
		count = min(count, len(parts))
		found, known := packages[strings.Join(parts[:count], "/")]
		if !known {
			return ""
		}
		inner := strings.Join(parts[count:], "/")
		exported := found.exports[strings.TrimSuffix("./"+inner, "/")]
		switch {
		case exported != "":
			inner = exported
		case inner == "":
			inner = "tsconfig.json"
		}
		place = path.Join(found.folder, inner)
	}
	for _, name := range []string{place, place + ".json"} {
		if project.IsFile(filepath.Join(s.root, name)) {
			return name
		}
	}
	return ""
}
