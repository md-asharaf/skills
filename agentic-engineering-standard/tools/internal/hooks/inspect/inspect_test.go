package inspect

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

const (
	logText  = "Primary Source Inspection Log: backend-engineering-standard/rules/db.md, pattern `src/api/a.ts`"
	boundary = `{"type":"system","subtype":"compact_boundary"}`
)

func said(t *testing.T, text string) string {
	t.Helper()
	data, err := json.Marshal(text)
	hooktest.Must(t, err)
	return `{"type":"assistant","message":{"content":[{"type":"text","text":` + string(data) + `}]}}`
}

func TestReminder(t *testing.T) {
	cases := []struct {
		name       string
		transcript []string
		call       map[string]string
		denied     []bool
	}{
		{"edit without a log, reminded once", []string{said(t, "Starting.")}, map[string]string{"tool_name": "Edit", "file_path": "src/a.ts"}, []bool{true, false}},
		{"edit with a log", []string{said(t, logText)}, map[string]string{"tool_name": "Edit", "file_path": "src/api/a.ts"}, []bool{false}},
		{"log before a compaction", []string{said(t, logText), boundary}, map[string]string{"tool_name": "Edit", "file_path": "src/api/a.ts"}, []bool{true, false}},
		{"a document", nil, map[string]string{"tool_name": "Edit", "file_path": "README.md"}, []bool{false}},
		{"reading", nil, map[string]string{"tool_name": "Read", "file_path": "src/a.ts"}, []bool{false}},
		{"a search", nil, map[string]string{"tool_name": "Bash", "command": "awk '$1 > 3' src/a.ts | grep x"}, []bool{false}},
		{"a copy out of the project", nil, map[string]string{"tool_name": "Bash", "command": "cp src/a.ts /tmp/a.ts"}, []bool{false}},
		{"a write from the shell", nil, map[string]string{"tool_name": "Bash", "command": "echo x > src/a.ts"}, []bool{true, false}},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			root := hooktest.Repo(t, map[string]string{"src/a.ts": "x\n", "talk.jsonl": strings.Join(append(item.transcript, ""), "\n")})
			item.call["cwd"], item.call["session_id"] = root, "one"
			item.call["transcript_path"] = filepath.Join(root, "talk.jsonl")
			for turn, denied := range item.denied {
				if got := hooktest.Ask(t, Run, hook.Claude, item.call); strings.Contains(got, `"deny"`) != denied {
					t.Errorf("try %d: %q", turn+1, got)
				}
			}
		})
	}
}

func TestOneReminderForEachArea(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := hooktest.Repo(t, nil)
	count := 0
	for _, name := range []string{"src/api/a.ts", "src/api/b.ts", "src/x.ts", "src/components/a.tsx", "src/components/b.tsx"} {
		if hooktest.Ask(t, Run, hook.Claude, map[string]string{"tool_name": "Write", "file_path": name, "cwd": root, "session_id": "one"}) != "" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("%d reminders for two areas", count)
	}
}
