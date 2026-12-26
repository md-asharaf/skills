package edits

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

const (
	auditTable = "# Audit Backlog\n\n| ID | Type | Date |\n| :--- | :--- | :--- |\n| OI-1 | FIX | d |\n| OI-2 | WATCH | d |\n"
	wrongLine  = "\n## Counts\n- FIX: 9 | VERIFY: 0 | DECIDE: 0 | WATCH: 0 | Total: 9\n"
	rightLine  = "\n## Counts\n- FIX: 1 | VERIFY: 0 | DECIDE: 0 | WATCH: 1 | Total: 2\n"
	taskText   = "## 1. Goal\n## 2. Active Task\n## 3. Queued Tasks\n- Open items (9): list\n## 4. Waiting on User / Blockers\n"
	auditName  = "docs/AUDIT_BACKLOG.md"
)

func auditProject(t *testing.T, audit string) string {
	t.Helper()
	root := hooktest.Repo(t, map[string]string{auditName: audit, "TASK.md": taskText})
	hooktest.Must(t, os.Mkdir(filepath.Join(root, ".skills"), 0o755))
	return root
}

func content(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	hooktest.Must(t, err)
	return string(data)
}

func TestCountsAreWrittenForTheAgent(t *testing.T) {
	runs := map[string]func(root string) string{
		"edited list": func(root string) string { return hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName)) },
		"edited task": func(root string) string { return hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, "TASK.md")) },
		"stop": func(root string) string {
			return hooktest.Ask(t, BeforeStop, hook.Claude, map[string]string{"cwd": root})
		},
	}
	for name, run := range runs {
		root := auditProject(t, auditTable+wrongLine)
		if got := run(root); got != "" {
			t.Errorf("%s: the agent was stopped: %q", name, got)
		}
		if got := content(t, root, auditName); got != auditTable+rightLine {
			t.Errorf("%s: the list is now %q", name, got)
		}
		if got := content(t, root, "TASK.md"); got != strings.Replace(taskText, "(9)", "(2)", 1) {
			t.Errorf("%s: TASK.md is now %q", name, got)
		}
	}
}

func TestUnclearListIsLeftAlone(t *testing.T) {
	row, header := "| OI-2 | WATCH | d |\n", "| ID | Type | Date |\n"
	cases := map[string]struct{ audit, says string }{
		"unknown type":       {auditTable + "| OI-3 | BUG | d |\n" + wrongLine, "type 'BUG'"},
		"unreadable id":      {auditTable + "| OI-3a | FIX | d |\n" + wrongLine, "line 7"},
		"bold row":           {auditTable + "| **OI-3** | **FIX** | d |\n" + wrongLine, "line 7"},
		"indented row":       {auditTable + "  | OI-3 | FIX | d |\n" + wrongLine, "line 7"},
		"no leading pipe":    {auditTable + "OI-3 | FIX | d |\n" + wrongLine, "line 7"},
		"bold after a gap":   {auditTable + "\n| **OI-3** | FIX | d |\n" + wrongLine, "line 8"},
		"other column order": {strings.Replace(auditTable, header, "| Type | ID | Date |\n", 1) + wrongLine, "no table"},
		"no table":           {"# Audit Backlog\n- OI-1 FIX\n" + wrongLine, "no table"},
		"code block":         {auditTable + "\n```\n" + row + "```\n" + wrongLine, "line 8"},
		"rows in a comment":  {auditTable + "\n<!--\n" + row + "-->\n" + wrongLine, "line 8"},
		"rows in tildes":     {auditTable + "\n~~~\n" + row + "~~~\n" + wrongLine, "line 8"},
		"hidden table":       {"<!--\n" + auditTable + "-->\n" + wrongLine, "line 1"},
		"no separator":       {strings.Replace(auditTable, "| :--- | :--- | :--- |\n", "| **OI-9** | FIX | d |\n", 1) + wrongLine, "line 4"},
		"repeated id":        {auditTable + row + wrongLine, "line 7"},
		"text after a gap":   {auditTable + "\nOI-3 is open too\n" + wrongLine, "line 8"},
		"two count lines":    {auditTable + wrongLine + wrongLine, "line 12"},
		"no counts line":     {auditTable, "count line"},
		"windows line ends":  {strings.ReplaceAll(auditTable+wrongLine, "\n", "\r\n"), "count line"},
	}
	for name, example := range cases {
		root := auditProject(t, example.audit)
		if got := hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName)); !strings.Contains(got, example.says) {
			t.Errorf("%s: %q", name, got)
		}
		if content(t, root, auditName) != example.audit || content(t, root, "TASK.md") != taskText {
			t.Errorf("%s: a file was changed", name)
		}
	}
}

func TestRowsAfterAGapAreCounted(t *testing.T) {
	root := auditProject(t, auditTable+"\n\n| OI-3 | FIX | d |\n"+wrongLine)
	if got := hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName)); got != "" {
		t.Errorf("the agent was stopped: %q", got)
	}
	if got := content(t, root, auditName); !strings.Contains(got, "- FIX: 2 | VERIFY: 0 | DECIDE: 0 | WATCH: 1 | Total: 3\n") {
		t.Errorf("the list is now %q", got)
	}
}

func TestSummaryTableIsNoProblem(t *testing.T) {
	audit := "| Area | FIX | VERIFY |\n| :--- | :--- | :--- |\n| API | 1 | 0 |\n\n" + auditTable + rightLine
	root := auditProject(t, audit)
	hooktest.Put(t, root, "TASK.md", strings.Replace(taskText, "(9)", "(2)", 1))
	if got := hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName)); got != "" {
		t.Errorf("a right count beside a summary table was stopped: %q", got)
	}
}

func TestFileModeIsKept(t *testing.T) {
	root := auditProject(t, auditTable+wrongLine)
	place := filepath.Join(root, auditName)
	hooktest.Must(t, os.Chmod(place, 0o640))
	hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName))
	info, err := os.Stat(place)
	hooktest.Must(t, err)
	if info.Mode().Perm() != 0o640 || content(t, root, auditName) != auditTable+rightLine {
		t.Errorf("mode %v, list %q", info.Mode(), content(t, root, auditName))
	}
}

func TestFailedWriteIsReported(t *testing.T) {
	root := auditProject(t, auditTable+wrongLine)
	docs := filepath.Join(root, "docs")
	hooktest.Must(t, os.Chmod(docs, 0o555))
	got := hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName))
	hooktest.Must(t, os.Chmod(docs, 0o755))
	if !strings.Contains(got, "could not be written") || content(t, root, auditName) != auditTable+wrongLine {
		t.Errorf("a failed write gave %q", got)
	}
}

func TestLinkedListIsNotWritten(t *testing.T) {
	outside := t.TempDir()
	hooktest.Put(t, outside, "AUDIT_BACKLOG.md", auditTable+wrongLine)
	root := hooktest.Repo(t, map[string]string{"TASK.md": taskText})
	hooktest.Must(t, os.Mkdir(filepath.Join(root, ".skills"), 0o755))
	hooktest.Must(t, os.Symlink(outside, filepath.Join(root, "docs")))
	hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, "TASK.md"))
	if content(t, outside, "AUDIT_BACKLOG.md") != auditTable+wrongLine {
		t.Error("a file outside the project was changed")
	}
}

func TestSeveralOpenItemNumbersAreLeftAlone(t *testing.T) {
	root := auditProject(t, auditTable+wrongLine)
	task := strings.Replace(taskText, "list", "list, Open items (7): other list", 1)
	hooktest.Put(t, root, "TASK.md", task)
	hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName))
	if content(t, root, "TASK.md") != task || content(t, root, auditName) != auditTable+rightLine {
		t.Error("the list must be written and TASK.md left alone")
	}
}

func TestLightProjectIsNotWritten(t *testing.T) {
	root := auditProject(t, auditTable+wrongLine)
	hooktest.Put(t, root, "agent-setup.json", `{"level":"light"}`)
	hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, auditName))
	if content(t, root, auditName) != auditTable+wrongLine {
		t.Error("a light project was changed")
	}
}

func TestOtherEditsLeaveCountsAlone(t *testing.T) {
	root := auditProject(t, auditTable+wrongLine)
	hooktest.Put(t, root, "src/good.ts", "export const a = 1;\n")
	hooktest.Ask(t, AfterEdit, hook.Claude, edit(root, "src/good.ts"))
	if content(t, root, auditName) != auditTable+wrongLine {
		t.Error("an edit of another file changed the list")
	}
}
