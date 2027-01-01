package rules

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type example struct {
	Name  string            `json:"name"`
	Files map[string]string `json:"files"`
	Want  []string          `json:"want"`
}

func newRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	for _, name := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE"} {
		t.Setenv(name, "")
		must(t, os.Unsetenv(name))
	}
	root := t.TempDir()
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "t@example.com")
	runGit(t, root, "config", "user.name", "Test")
	addFiles(t, root, files)
	return root
}

func addFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(root, name), []byte(body), 0o644))
	}
	runGit(t, root, "add", "-A", "-f")
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, output)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func problems(t *testing.T, args ...string) []string {
	t.Helper()
	var out bytes.Buffer
	code, err := Run(args, &out)
	must(t, err)
	lines := slices.DeleteFunc(strings.Split(strings.TrimSpace(out.String()), "\n"), func(line string) bool { return strings.HasPrefix(line, "check-rules:") })
	isBlocking := slices.ContainsFunc(lines, func(line string) bool { return !strings.HasPrefix(line, "warning: ") })
	if (code == 1) != isBlocking {
		t.Errorf("exit code %d with %d problems", code, len(lines))
	}
	return lines
}

func TestCases(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	must(t, err)
	var cases []example
	must(t, json.Unmarshal(data, &cases))
	for _, item := range cases {
		t.Run(item.Name, func(t *testing.T) {
			got := problems(t, newRepo(t, item.Files))
			slices.Sort(got)
			slices.Sort(item.Want)
			if !slices.EqualFunc(got, item.Want, strings.HasPrefix) {
				t.Errorf("want %q\ngot  %q", item.Want, got)
			}
		})
	}
}

func TestStagedChanges(t *testing.T) {
	block := strings.Repeat("value = compute(1)\nother = compute(2)\n", 6)
	root := newRepo(t, map[string]string{"src/a.py": block})
	if got := problems(t, "--staged", "--require-tests", root); len(got) != 1 || !strings.Contains(got[0], "diff-tests") {
		t.Errorf("a source change without a test: %q", got)
	}
	runGit(t, root, "commit", "-q", "-m", "x")
	addFiles(t, root, map[string]string{"src/b.py": block, "tests/test_b.py": "def test_b() -> None:\n    assert run() == 1\n"})
	if got := problems(t, "--staged", "--require-tests", root); len(got) != 1 || !strings.HasPrefix(got[0], "src/b.py:1 duplication") {
		t.Errorf("a staged copy: %q", got)
	}
	if got := problems(t, "--file", "src/b.py", root); len(got) != 0 {
		t.Errorf("one named file: %q", got)
	}
	must(t, os.WriteFile(root+"/src/b.py", []byte("x = 1  # later\n"), 0o644))
	if got := problems(t, "--staged", root); len(got) != 1 {
		t.Errorf("the staged text counts, not the file on disk: %q", got)
	}
}

func TestTestsAreRecognised(t *testing.T) {
	for _, name := range []string{"tests/a.py", "test_app.py", "shop/tests.py", "conftest.py", "Tests/AppTests/CartTests.swift", "Shop.Tests/CartTests.cs", "src/Shop.UnitTests/Cart.cs", "src/commonTest/kotlin/Cart.kt", "app/src/androidTest/java/CartTest.java", "app/src/test/java/CartTest.java", "tests/Unit/CartTest.php", "a_test.go", "web/cart.spec.ts"} {
		if !IsTest(name) {
			t.Errorf("%s is a test", name)
		}
	}
	for _, name := range []string{"src/contests/a.py", "latest.py", "src/Contest.java", "testimonials/a.ts", "attest.go", "src/protest.cs", "app/Models/LabTest.php", "src/mockTest/service.ts", "src/speedTest/runner.ts", "src/loadTest.ts", "src/main/java/LabTest.java"} {
		if IsTest(name) {
			t.Errorf("%s is no test", name)
		}
	}
}

func TestRustTestsInsideTheFile(t *testing.T) {
	const code = "pub fn add(a: u8) -> u8 {\n    a + 1\n}\n"
	root := newRepo(t, map[string]string{"src/lib.rs": code + "\n#[cfg(test)]\nmod tests {\n    #[test]\n    fn adds() {\n        assert_eq!(super::add(1), 2);\n    }\n}\n"})
	if got := problems(t, "--staged", "--require-tests", root); strings.Join(got, "") != "" {
		t.Errorf("tests inside the source file are the usual place in Rust: %q", got)
	}
	addFiles(t, root, map[string]string{"src/lib.rs": code})
	if got := problems(t, "--staged", "--require-tests", root); len(got) != 1 || !strings.Contains(got[0], "diff-tests") {
		t.Errorf("a Rust file without tests: %q", got)
	}
}

func TestKnownProblemsAndExceptions(t *testing.T) {
	root := newRepo(t, map[string]string{"src/a.ts": "const a = 1; // one\n"})
	var out bytes.Buffer
	_, err := Run([]string{"--record-known", root}, &out)
	must(t, err)
	if got := problems(t, root); len(got) != 0 {
		t.Errorf("a recorded problem came back: %q", got)
	}
	addFiles(t, root, map[string]string{"src/a.ts": "const a = 1; // one\nconst b = 1; // two\n"})
	if got := problems(t, root); len(got) != 2 {
		t.Errorf("a new problem beside a recorded one must show: %q", got)
	}
	addFiles(t, root, map[string]string{"agent-setup.json": `{"exceptions":{"comment":"approved"}}`})
	if got := problems(t, root); len(got) != 0 {
		t.Errorf("an approved exception: %q", got)
	}
	addFiles(t, root, map[string]string{"agent-setup.json": `{"exceptions":{"comment":""}}`})
	if got := problems(t, root); len(got) != 2 {
		t.Errorf("an exception without a reason must not count: %q", got)
	}
}

func TestPublishedTemplates(t *testing.T) {
	data, err := os.ReadFile("../../../references/memory-schemas.md")
	must(t, err)
	files := map[string]string{}
	for _, name := range []string{"TASK.md", "docs/AUDIT_BACKLOG.md"} {
		_, section, found := strings.Cut(string(data), "## `"+name+"`")
		_, body, opened := strings.Cut(section, "```markdown\n")
		body, _, closed := strings.Cut(body, "```")
		if !found || !opened || !closed {
			t.Fatalf("no template for %s", name)
		}
		files[name] = body
	}
	if got := problems(t, newRepo(t, files)); len(got) != 0 {
		t.Errorf("the published templates must pass: %q", got)
	}
}

func TestCallsInListsAreNotFunctions(t *testing.T) {
	list := "package a\n\nvar checks = []struct{ name string }{\n\t{\"a\", f(1, 2)},\n\t{[]string{\"b\"}, compile(1), \"x\"},\n\t{[]string{\"b\"}, compile(1), \"x\"},\n\t{[]string{\"b\"}, compile(1), \"x\"},\n\t{\"c\", f(1)},\n}\n"
	real := "package a\n\nfunc many(a, b, c, d, e, f int) (int, error) {\n\treturn 0, nil\n}\n"
	script := "const checks = [\n  { a: compile(1, 2, 3, 4, 5, 6), b: 1 },\n  { a: 1 },\n];\nfunction many(a, b, c, d, e, f) {\n  return a;\n}\n"
	root := newRepo(t, map[string]string{"list.go": list, "real.go": real, "list.ts": script})
	got := problems(t, "--include-untracked", root)
	if len(got) != 2 || !strings.HasPrefix(got[0], "list.ts:5 params") || !strings.HasPrefix(got[1], "real.go:3 params") {
		t.Errorf("only real functions have parameters: %q", got)
	}
}

func TestRustBoundsDoNotHideAFunction(t *testing.T) {
	root := newRepo(t, map[string]string{"src/a.rs": "fn apply<F: Fn(u8), G: Clone>(f: F, g: G) {\n" + strings.Repeat("    run();\n", 90) + "}\n"})
	if got := problems(t, "--include-untracked", root); len(got) != 1 || !strings.Contains(got[0], "fn-length") {
		t.Errorf("a long function must be named: %q", got)
	}
}

func TestRustNamesAndParameters(t *testing.T) {
	const many = "(a: u8, b: u8, c: u8, d: u8, e: u8, f: u8) {\n    run();\n}\n"
	root := newRepo(t, map[string]string{
		"src/a.rs": "fn few<T: Fn(u8, u8, u8, u8, u8, u8) -> u8>(x: T) {\n    run();\n}\n",
		"src/b.rs": "fn bound<T: Fn() -> u8>" + many, "src/c.rs": "pub(crate) fn inside" + many,
	})
	got := problems(t, "--include-untracked", root)
	if len(got) != 2 || !strings.HasPrefix(got[0], "src/b.rs:1 params: bound takes 6") || !strings.HasPrefix(got[1], "src/c.rs:1 params: inside takes 6") {
		t.Errorf("%q", got)
	}
}
