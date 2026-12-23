package session

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/project"
)

const (
	DefaultBudget = 250_000
	keptWarnings  = 30
	budgetNotice  = "Context budget notice: this session transcript is large. Finish the active milestone, " +
		"commit with explicit paths, update TASK.md and docs/archive, and start a fresh session (/compact or /clear)."
)

var unsafeName = regexp.MustCompile(`[^\w-]`)

func Budget(limit int, in io.Reader, out io.Writer) error {
	payload := hook.ReadCall(in).Payload
	transcript := payload.Transcript()
	if payload.Number("invocationNum") != 0 || !project.IsFile(transcript) {
		return hook.InvocationNote(out, "")
	}
	size, boundaries := 0, 0
	err := hook.EachEntry(transcript, func(entry hook.Entry, length int) {
		size += length
		if entry.IsBoundary() {
			size = 0
			boundaries++
		}
	})
	if err != nil || size < limit {
		return hook.InvocationNote(out, "")
	}
	name := payload.Session()
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(transcript), filepath.Ext(transcript))
	}
	if !firstWarning(stateFile(payload), unsafeName.ReplaceAllString(name, "_")+"-"+strconv.Itoa(boundaries)) {
		return hook.InvocationNote(out, "")
	}
	return hook.InvocationNote(out, budgetNotice)
}

func stateFile(payload hook.Fields) string {
	if folder, _ := payload.Text("artifactDirectoryPath"); folder != "" {
		return filepath.Join(folder, "scratch", ".hook_state.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "agentic-context-budget", "hook_state.json")
}

func firstWarning(file, key string) bool {
	state := hook.Fields{}
	if data, err := os.ReadFile(file); err == nil && json.Unmarshal(data, &state) != nil {
		state = hook.Fields{}
	}
	var warned []string
	if json.Unmarshal(state["contextBudgetWarned"], &warned) != nil {
		warned = nil
	}
	if slices.Contains(warned, key) {
		return false
	}
	kept, err := json.Marshal(append(warned[max(0, len(warned)-keptWarnings):], key))
	if err != nil {
		return true
	}
	state["contextBudgetWarned"] = kept
	data, err := json.MarshalIndent(state, "", "  ")
	if err == nil && os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		return os.WriteFile(file, append(data, '\n'), 0o644) == nil
	}
	return true
}
