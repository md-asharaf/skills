package coverage

import (
	"slices"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

const (
	queries = "backend-engineering-standard/rules/db-queries.md"
	errors  = "backend-engineering-standard/rules/api-errors.md"
	code    = "agentic-engineering-standard/rules/code-invariants.md"
)

func standards(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{queries, errors, code, "agentic-engineering-standard/rules/process-token-hygiene.md", "frontend-engineering-standard/rules/ui-copy.md"} {
		hooktest.Put(t, root, name, "---\ntitle: x\n---\n\nRule of "+name+"\n")
	}
	return root
}

func look(t *testing.T, root, skills string, parts ...string) Result {
	t.Helper()
	found, err := Check(root, skills, parts)
	hooktest.Must(t, err)
	return found
}

func versionOf(t *testing.T, skills, name string) string {
	t.Helper()
	for _, rule := range look(t, t.TempDir(), skills, "agentic", "backend").Open {
		if file, version, _ := strings.Cut(rule, " "); file == name {
			return version
		}
	}
	t.Fatalf("%s is not asked about", name)
	return ""
}

func TestOnlyRulesThatFitAreAsked(t *testing.T) {
	var names []string
	for _, rule := range look(t, t.TempDir(), standards(t), "agentic", "backend").Open {
		name, _, _ := strings.Cut(rule, " ")
		names = append(names, name)
	}
	if !slices.Equal(names, []string{code, errors, queries}) {
		t.Errorf("asked about %v", names)
	}
}

func TestAnswersAreChecked(t *testing.T) {
	skills := standards(t)
	version := versionOf(t, skills, queries)
	cases := []struct{ name, answer, problem string }{
		{"file and name", `"gate":["checks/semgrep.yml: no-loop","tests/query_test.py"]`, ""},
		{"review", `"review":"needs judgment"`, ""},
		{"logged gap", `"gap":"AB-7"`, ""},
		{"skipped", `"skip":"no database"`, ""},
		{"missing file", `"gate":["tests/none.py"]`, "tests/none.py does not exist"},
		{"missing name", `"gate":["checks/semgrep.yml: other"]`, "checks/semgrep.yml does not contain other"},
		{"outside the project", `"gate":["../other.py"]`, "../other.py does not exist"},
		{"a folder", `"gate":["tests"]`, "tests does not exist"},
		{"empty gate", `"gate":[""]`, "does not exist"},
		{"unknown gap", `"gap":"AB-70"`, "AB-70 is not in"},
		{"part of another item", `"gap":"AB"`, "AB is not in"},
		{"gap beside an empty review", `"review":" ","gap":"AB-7"`, ""},
		{"no answer", `"review":" "`, "has no gate, review, gap or skip"},
	}
	for _, item := range cases {
		root := t.TempDir()
		hooktest.Put(t, root, "checks/semgrep.yml", "- id: no-loop\n")
		hooktest.Put(t, root, "tests/query_test.py", "x = 1\n")
		hooktest.Put(t, root, "docs/AUDIT_BACKLOG.md", "| AB-7 | FIX |\n")
		hooktest.Put(t, root, File, `{"`+queries+`":{"version":"`+version+`",`+item.answer+`}}`)
		got := strings.Join(look(t, root, skills, "backend").Wrong, "\n")
		if (item.problem == "") != (got == "") || !strings.Contains(got, item.problem) {
			t.Errorf("%s: %q", item.name, got)
		}
	}
}

func TestOnlyChangedRulesAreAskedAgain(t *testing.T) {
	skills, root := standards(t), t.TempDir()
	hooktest.Put(t, root, File, `{"`+queries+`":{"version":"`+versionOf(t, skills, queries)+`","skip":"x"},"`+errors+`":{"version":"`+versionOf(t, skills, errors)+`","skip":"x"}}`)
	if found := look(t, root, skills, "backend"); len(found.Open)+len(found.Changed)+len(found.Wrong) > 0 {
		t.Errorf("all answered: %+v", found)
	}
	hooktest.Put(t, skills, queries, "---\ntitle: other\n---\n\nRule of "+queries+"\n")
	if found := look(t, root, skills, "backend"); len(found.Changed) > 0 {
		t.Errorf("only the header changed: %+v", found)
	}
	hooktest.Put(t, skills, queries, "---\r\ntitle: other\r\n---\r\n\r\nRule of "+queries+"\r\n")
	if found := look(t, root, skills, "backend"); len(found.Changed) > 0 {
		t.Errorf("only the line endings changed: %+v", found)
	}
	hooktest.Put(t, skills, queries, "---\ntitle: x\n---\n\nAnother rule\n")
	hooktest.Put(t, skills, "backend-engineering-standard/rules/sec-new.md", "New\n")
	for _, parts := range [][]string{{"backend"}, nil} {
		found := look(t, root, skills, parts...)
		if len(found.Changed) != 1 || !strings.HasPrefix(found.Changed[0], queries+" ") || len(found.Open) != 1 {
			t.Errorf("one changed and one new rule with parts %v: %+v", parts, found)
		}
	}
}

func TestUnusableRecords(t *testing.T) {
	skills, root := standards(t), t.TempDir()
	if found := look(t, root, skills); len(found.Open) > 0 {
		t.Errorf("no record and no parts: %+v", found)
	}
	hooktest.Put(t, root, File, `{"backend-engineering-standard/rules/gone.md":{"version":"1","skip":"x"}}`)
	if found := look(t, root, skills); len(found.Wrong) != 1 {
		t.Errorf("a rule file that is gone: %+v", found)
	}
	for _, body := range []string{`{`, `{"` + queries + `":{"version":"1","review":"x","gaps":"AB-7"}}`, `{} {}`} {
		hooktest.Put(t, root, File, body)
		if _, err := Check(root, skills, nil); err == nil {
			t.Errorf("must be reported: %s", body)
		}
	}
}
