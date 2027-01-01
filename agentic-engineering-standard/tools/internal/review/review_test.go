package review

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

const (
	guardFile = "agentic-engineering-standard/tools/internal/guard/guard.go"
	checkFile = "agentic-engineering-standard/scripts/check-skills.sh"
	ruleFile  = "backend-engineering-standard/rules/a.md"
	introFile = "README.md"
)

func gate(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := Gate(args, &out)
	if err != nil {
		out.WriteString(err.Error())
	}
	return code, strings.TrimSpace(out.String())
}

func gateRepo(t *testing.T) string {
	t.Helper()
	root := hooktest.Repo(t, map[string]string{guardFile: "one\n", checkFile: "one\n", ruleFile: "one\n", introFile: "one\n"})
	hooktest.Commit(t, root)
	t.Chdir(root)
	return root
}

func stage(t *testing.T, root, name, body string) {
	t.Helper()
	hooktest.Put(t, root, name, body)
	hooktest.Git(t, root, "add", "--", name)
}

func passes(t *testing.T) bool {
	t.Helper()
	code, _ := gate(t, "check")
	return code == 0
}

func save(t *testing.T, report string) bool {
	t.Helper()
	place := filepath.Join(t.TempDir(), "report.txt")
	hooktest.Must(t, os.WriteFile(place, []byte(report), 0o644))
	code, _ := gate(t, "record", "--report", place)
	return code == 0
}

func approve(t *testing.T) bool {
	t.Helper()
	_, id := gate(t, "id")
	return save(t, "No defects.\nBlockers: 0\nReviewed: "+id+"\n")
}

func TestGateNeedsAReview(t *testing.T) {
	root := gateRepo(t)
	if code, _ := gate(t, "id"); code == 0 || !passes(t) {
		t.Error("nothing staged passes and has no id")
	}
	stage(t, root, introFile, "two\n")
	if !passes(t) {
		t.Error("a change to the introduction needs no review")
	}
	stage(t, root, guardFile, "two\n")
	code, text := gate(t, "check")
	if code != 1 || !strings.Contains(text, guardFile) {
		t.Errorf("an unreviewed change must be named: %s", text)
	}
	_, id := gate(t, "id")
	for _, report := range []string{
		"Blockers: 1", "Blockers: 1\nBlockers: 0", "Blockers: 10", "Blockers: 0 fixed, 2 open", "Blockers: 0-2", "BLOCKERS: 2\nBlockers: 0", "Total Blockers: 2\nBlockers: 0",
		"**Blockers**: 2\nBlockers: 0", "blocker a.py:1 rule\nBlockers: 0", "- **blocker** a.py:1 rule\nBlockers: 0", "Blockers = 2\nBlockers: 0", "No defects.",
	} {
		if save(t, report+"\nReviewed: "+id+"\n") {
			t.Errorf("%q must be refused", report)
		}
	}
	if save(t, "Blockers: 0\n") || save(t, "Blockers: 0\nReviewed: 0000000000000000\n") || passes(t) {
		t.Error("a report for another change must be refused")
	}
	if !save(t, "Fine.\n**Blockers**: 0\n__Blockers: 0__\n**Reviewed**: `"+strings.ToUpper(id)+"`\n") || !passes(t) {
		t.Error("a clean report must be recorded")
	}
	stage(t, root, guardFile, "three\n")
	if passes(t) {
		t.Error("an edit after the review needs a new one")
	}
	stage(t, root, guardFile, "two\n")
	hooktest.Git(t, root, "update-index", "--chmod=+x", guardFile)
	if passes(t) {
		t.Error("a mode change needs a review")
	}
}

func TestGateSeesEveryKindOfChange(t *testing.T) {
	root := gateRepo(t)
	stage(t, root, guardFile, "five\n")
	stage(t, root, checkFile, "five\n")
	if !approve(t) {
		t.Fatal("two files must be recorded")
	}
	hooktest.Git(t, root, "reset", "-q", "--", checkFile)
	if !passes(t) {
		t.Error("a reviewed change may be split by path")
	}
	hooktest.Git(t, root, "reset", "-q", "--hard")
	for _, args := range [][]string{{"rm", "-q", "--cached", checkFile}, {"mv", guardFile, "moved.go"}} {
		hooktest.Git(t, root, args...)
		if passes(t) {
			t.Errorf("%v needs a review", args)
		}
		hooktest.Git(t, root, "reset", "-q", "--hard")
	}
	odd := "agentic-engineering-standard/scripts/a\xff\tb\u2028c.py"
	for _, name := range []string{ruleFile, "any-skill/SKILL.md", "any-skill/references/a.md", ".github/workflows/verify.yml", "agentic-engineering-standard/agents/a.json", "agentic-engineering-standard/HARD-RULES.md", "agentic-engineering-standard/enforcement/é.py", "agentic-engineering-standard/tools/a.go", odd} {
		stage(t, root, name, "new\n")
		if passes(t) {
			t.Errorf("%q needs a review", name)
		}
		if name == odd && (!approve(t) || !passes(t)) {
			t.Error("an unusual name can be reviewed")
		}
		hooktest.Git(t, root, "reset", "-q", "--hard")
	}
	hooktest.Put(t, root, ".git/gate-reviews/broken.json", "{")
	hooktest.Git(t, root, "reset", "-q", "--hard")
	if !passes(t) {
		t.Error("a broken record must not stop other commits")
	}
	stage(t, root, guardFile, "seven\n")
	if code, text := gate(t, "check"); code == 0 || !strings.Contains(text, "broken.json") {
		t.Errorf("a broken record must be named: %s", text)
	}
	hooktest.Must(t, os.Remove(filepath.Join(root, ".git/gate-reviews/broken.json")))
	hooktest.Git(t, root, "config", "diff.relative", "true")
	t.Chdir(filepath.Join(root, "backend-engineering-standard"))
	if passes(t) {
		t.Error("a subfolder must see the change")
	}
	t.Chdir(t.TempDir())
	if passes(t) {
		t.Error("a failing git command must not pass")
	}
	if code, _ := gate(t, "other"); code == 0 {
		t.Error("unknown words are refused")
	}
}

func TestOldRecordsStillCount(t *testing.T) {
	root := gateRepo(t)
	stage(t, root, checkFile, "two\n")
	line, err := exec.Command("git", "diff", "--cached", "--raw", "--no-abbrev").Output()
	hooktest.Must(t, err)
	hooktest.Put(t, root, ".git/gate-reviews/old.json", `{"changes": ["`+strings.ReplaceAll(strings.TrimSpace(string(line)), "\t", `\t`)+`"], "report": "x"}`)
	if !passes(t) {
		t.Error("records of the Python gate must still count")
	}
}

func diff(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := Diff(append(args, root), &out)
	hooktest.Must(t, err)
	return code, out.String()
}

func TestDiffContext(t *testing.T) {
	const service, button = "apps/api/orders.service.ts", "apps/web/Button.tsx"
	root := hooktest.Repo(t, map[string]string{
		"AGENTS.md":          "## 2. Rules\n- Keep handlers thin (`Enforced by: review`).\n\n## 3. Patterns to copy\n| The change needs | Copy |\n| :--- | :--- |\n| Service slice | `apps/api/orders.service.ts` |\n",
		"apps/api/CLAUDE.md": "# API\n", service: "export const ok = 1;\n", button: "export const Button = () => null;\n",
	})
	hooktest.Commit(t, root)
	cases := []struct {
		name  string
		files map[string]string
		args  []string
		code  int
		wants []string
	}{
		{"nothing changed", nil, nil, 0, []string{"no changed files found"}},
		{"both sides, with a bypass", map[string]string{service: "export const ok: any = 1;\n", button: "export const Button = () => 1;\n"}, []string{"--no-diff"}, 1,
			[]string{"backend-engineering-standard/SKILL.md", "frontend-engineering-standard/SKILL.md", "monorepo-engineering-standard", "arch-file-roles.md", "ui-five-view-states.md", "Enforced by: review", "| Service slice |", "apps/api/CLAUDE.md"}},
		{"both sides", map[string]string{service: "export const ok = 2;\n"}, nil, 0, []string{"Diff preview:", "+export const ok = 2;", "scope-split:"}},
		{"strict", nil, []string{"--strict"}, 1, []string{"scope-split:"}},
		{"many files", nil, []string{"--max-files", "1"}, 0, []string{"blast-radius:"}},
		{"environment and schema", map[string]string{service: "export const key = process.env.BILLING_API_KEY;\n", "apps/api/migrations/1.sql": "SELECT 1;\n"}, nil, 0, []string{"BILLING_API_KEY", "migration-sync:"}},
	}
	for _, item := range cases {
		for name, body := range item.files {
			stage(t, root, name, body)
		}
		code, text := diff(t, root, item.args...)
		if code != item.code {
			t.Errorf("%s: code %d: %s", item.name, code, text)
		}
		for _, want := range item.wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q: %s", item.name, want, text)
			}
		}
	}
	hooktest.Git(t, root, "reset", "-q", "--hard")
	hooktest.Put(t, root, "apps/api/fresh.ts", "export const x: any = 1;\n")
	if code, text := diff(t, root); code != 1 || !strings.Contains(text, "Untracked new files") {
		t.Errorf("an untracked bypass must fail: %s", text)
	}
}

func TestDiffKnowsTheServerOfTheProject(t *testing.T) {
	const store = "internal/infrastructure/postgres/orders_store.go"
	root := hooktest.Repo(t, map[string]string{"go.mod": "module a\nrequire github.com/gin-gonic/gin v1\n", store: "package postgres\n", "docs/guide.md": "x\n"})
	hooktest.Commit(t, root)
	stage(t, root, "docs/guide.md", "y\n")
	if _, got := diff(t, root, "--no-diff"); strings.Contains(got, "backend-engineering-standard") {
		t.Errorf("a document is no server code: %s", got)
	}
	stage(t, root, store, "package postgres\n\nvar a = 1\n")
	_, got := diff(t, root, "--no-diff")
	for _, want := range []string{"backend-engineering-standard/SKILL.md", "db-set-based-queries.md", "arch-file-roles.md", "acceptance: server or UI code changed"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "frontend-engineering-standard") {
		t.Errorf("no UI changed: %s", got)
	}
}

func TestDiffOnlyListsRuleProblemsOutsideFullProjects(t *testing.T) {
	for level, want := range map[string]int{"full": 1, "light": 0, "client": 0} {
		root := hooktest.Repo(t, map[string]string{"agent-setup.json": `{"level":"` + level + `"}`, "app.py": "x = 1\n"})
		hooktest.Commit(t, root)
		stage(t, root, "app.py", "# adds one\nx = 2\n")
		code, got := diff(t, root, "--no-diff")
		if code != want || !strings.Contains(got, "app.py:1 comment") || strings.Contains(got, "its own style decides") != (want == 0) {
			t.Errorf("%s: exit %d: %s", level, code, got)
		}
	}
}

func TestDiffAsksWhoApprovedNewSettings(t *testing.T) {
	root := hooktest.Repo(t, map[string]string{"apps/api/.env.example": "PORT=1\nOLD_NAME=1\n", "docs/setup.md": "x\n"})
	hooktest.Commit(t, root)
	for _, item := range []struct{ name, body, want string }{
		{"apps/api/.env.example", "PORT=2\n", ""},
		{"docs/setup.md", "SHARE_PERCENT=1\n", ""},
		{"apps/api/.env.example", "PORT=2\nOLD_NAME=1\nSHARE_PERCENT=25\n# export EXTRA_KEY=\n", "(SHARE_PERCENT, EXTRA_KEY)"},
	} {
		stage(t, root, item.name, item.body)
		_, got := diff(t, root, "--no-diff")
		if strings.Contains(got, "env-approval:") != (item.want != "") || !strings.Contains(got, item.want) {
			t.Errorf("%q: wanted %q in %s", item.body, item.want, got)
		}
	}
}

func TestDiffReadsEachSettingsFile(t *testing.T) {
	root := hooktest.Repo(t, map[string]string{"apps/api/.env.example": "PORT=1\nMOVED=1\n", "apps/web/.env.example": "PORT=1\n"})
	hooktest.Commit(t, root)
	stage(t, root, "apps/api/.env.example", "PORT=1\n")
	stage(t, root, "apps/web/.env.example", "PORT=1\nMOVED=1\n")
	if _, got := diff(t, root, "--no-diff"); !strings.Contains(got, "env-approval: new setting(s) (MOVED)") {
		t.Errorf("a name removed in one part is new in another: %s", got)
	}
	hooktest.Git(t, root, "reset", "-q", "--hard")
	hooktest.Put(t, root, "apps/jobs/.env.example", "FRESH=1\n")
	if _, got := diff(t, root, "--no-diff"); !strings.Contains(got, "env-approval: new setting(s) (FRESH)") {
		t.Errorf("a new file counts: %s", got)
	}
}

func TestDiffShowsTheAcceptanceList(t *testing.T) {
	const service, design = "apps/api/orders.service.ts", "docs/designs/orders.md"
	root := hooktest.Repo(t, map[string]string{service: "export const ok = 1;\n", "tests/api/orders.test.ts": "x\n", "docs/designs/old.md": "- [x] Must: old | fails when: x | proof: y\n"})
	hooktest.Commit(t, root)
	look := func() string {
		var out bytes.Buffer
		_, err := Diff([]string{"--no-diff", root}, &out)
		hooktest.Must(t, err)
		return out.String()
	}
	stage(t, root, "tests/api/orders.test.ts", "y\n")
	if got := look(); strings.Contains(got, "acceptance:") {
		t.Errorf("a test change needs no list: %s", got)
	}
	stage(t, root, service, "export const ok = 2;\n")
	if got := look(); !strings.Contains(got, "acceptance: server or UI code changed") || strings.Contains(got, "Must: old") {
		t.Errorf("no list for this change: %s", got)
	}
	hooktest.Put(t, root, "TASK.md", "- [x] Must: earlier work | fails when: x | proof: y\n")
	hooktest.Git(t, root, "add", "--intent-to-add", "TASK.md")
	if got := look(); !strings.Contains(got, "acceptance:") {
		t.Errorf("finished lines of earlier work do not count: %s", got)
	}
	hooktest.Put(t, root, "TASK.md", "- [ ] Must: this work | fails when: x\n")
	if got := look(); strings.Contains(got, "acceptance:") || !strings.Contains(got, "TASK.md: - [ ] Must: this work") {
		t.Errorf("open lines count: %s", got)
	}
	hooktest.Git(t, root, "rm", "-q", "--cached", "TASK.md")
	hooktest.Must(t, os.Remove(filepath.Join(root, "TASK.md")))
	stage(t, root, design, "- [x] Must: saves | fails when: error | proof: orders.test.ts\n- [ ] Must: refuses | fails when: saved\n")
	if got := look(); strings.Contains(got, "acceptance:") || !strings.Contains(got, design+": - [ ] Must: refuses") {
		t.Errorf("the reviewer sees the list: %s", got)
	}
	hooktest.Put(t, root, "agent-setup.json", `{"level":"light"}`)
	hooktest.Git(t, root, "rm", "-q", "--cached", design)
	if got := look(); strings.Contains(got, "acceptance:") {
		t.Errorf("only full projects keep lists in files: %s", got)
	}
}

func TestDiffAsksForARun(t *testing.T) {
	const design = "docs/designs/orders.md"
	root := hooktest.Repo(t, map[string]string{"README.md": "x\n"})
	hooktest.Commit(t, root)
	stage(t, root, "apps/api/orders.service.ts", "export const ok = 1;\n")
	const byTest = "- [x] Must: saves | fails when: error | proof: orders.test.ts\n"
	cases := []struct {
		name, list string
		isAsked    bool
	}{
		{"only tests", byTest, true},
		{"still open", byTest + "- [ ] Must: refuses | fails when: saved\n", false},
		{"one run", byTest + "- [x] Must: refuses | fails when: saved | proof: run: posted an empty order, got 422\n", false},
		{"a run that says nothing", byTest + "- [x] Must: refuses | fails when: saved | proof: run:\n", true},
	}
	for _, item := range cases {
		stage(t, root, design, item.list)
		var out bytes.Buffer
		_, err := Diff([]string{"--no-diff", root}, &out)
		hooktest.Must(t, err)
		if strings.Contains(out.String(), "run: every line is ticked") != item.isAsked {
			t.Errorf("%s: %s", item.name, out.String())
		}
	}
}
