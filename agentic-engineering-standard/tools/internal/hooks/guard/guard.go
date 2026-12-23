package guard

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"agent-standards/internal/hooks/hook"
)

const (
	Allow = "allow"
	Ask   = "ask"
	Deny  = "deny"

	logLimit   = 1_000_000
	timeBudget = 5 * time.Second
)

type Verdict struct {
	Decision string
	Reason   string
}

type logEntry struct {
	Time     int64  `json:"time"`
	CLI      string `json:"cli"`
	Project  string `json:"project"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func Run(cli string, in io.Reader, out io.Writer) error {
	call := hook.ReadCall(in)
	if switchedOff(filepath.Join(systemFolder(), "guard.off")) {
		return hook.AllowTool(out, cli)
	}
	verdict := judgeInTime(call)
	if verdict.Decision == Allow {
		return hook.AllowTool(out, cli)
	}
	record(cli, call, verdict)
	return hook.AnswerTool(out, cli, verdict.Decision, "Guard: "+verdict.Reason)
}

func systemFolder() string {
	if runtime.GOOS == "darwin" {
		return "/Library/Application Support/ClaudeCode"
	}
	return "/etc/claude-code"
}

func switchedOff(file string) bool {
	info, err := os.Stat(file)
	return os.Getenv("AGENT_GUARD_ALWAYS_ON") != "1" && err == nil && info.Mode().IsRegular()
}

func judgeInTime(call hook.Call) Verdict {
	answer := make(chan Verdict, 1)
	go func() { answer <- judge(call) }()
	select {
	case verdict := <-answer:
		return verdict
	case <-time.After(timeBudget):
		return Verdict{Ask, "The command took too long to check, so it was not checked."}
	}
}

func judge(call hook.Call) (verdict Verdict) {
	defer func() {
		if failure := recover(); failure != nil {
			verdict = Verdict{Ask, fmt.Sprintf("The guard failed (%v), so the call was not checked.", failure)}
		}
	}()
	if len(call.Payload) == 0 {
		return Verdict{Ask, "The tool call could not be read, so it was not checked."}
	}
	protected := protectedPaths(call.Dir)
	if call.RunsShell() {
		if found := Decide(call.Command, call.Dir, protected); found.Decision != Allow {
			return found
		}
	}
	if call.WritesFiles() {
		for _, path := range call.Paths {
			if protected.covers(path, []string{call.Dir}) {
				return Verdict{Ask, "This file is a git hook, a permission file or part of the review. Only the user approves changes to it."}
			}
		}
	}
	return Verdict{Decision: Allow}
}

func record(cli string, call hook.Call, verdict Verdict) {
	folder, err := stateFolder()
	if err != nil {
		return
	}
	entry, err := json.Marshal(logEntry{time.Now().Unix(), cli, filepath.Base(call.Dir), verdict.Decision, verdict.Reason})
	if err == nil {
		appendLine(filepath.Join(folder, "decisions.jsonl"), entry)
	}
}

func appendLine(file string, line []byte) {
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	if info, err := os.Stat(file); err == nil && info.Size() > logLimit && os.Rename(file, file[:len(file)-len(filepath.Ext(file))]+".old") != nil {
		return
	}
	stream, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer stream.Close()
	if _, err := stream.Write(append(line, '\n')); err != nil {
		return
	}
}
