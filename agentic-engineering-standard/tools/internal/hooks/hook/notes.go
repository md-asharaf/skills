package hook

import (
	"encoding/json"
	"io"
)

type message struct {
	Text string `json:"systemMessage"`
}

type step struct {
	Message message `json:"systemMessage"`
}

type stepsReply struct {
	Steps    []step  `json:"injectSteps"`
	Behavior *string `json:"terminationBehavior,omitempty"`
}

type cursorNote struct {
	Context string `json:"additional_context,omitempty"`
}

type claudeNote struct {
	Shown  string         `json:"systemMessage,omitempty"`
	Output *claudeContext `json:"hookSpecificOutput,omitempty"`
}

type claudeContext struct {
	Event   string `json:"hookEventName"`
	Context string `json:"additionalContext"`
}

type blockReply struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type overwriteReply struct {
	Result string `json:"overwriteResult,omitempty"`
}

func write[T stepsReply | cursorNote | claudeNote | blockReply | overwriteReply](out io.Writer, reply T) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(reply)
}

func SessionNote(out io.Writer, cli, note string) error {
	switch {
	case cli == Cursor:
		return write(out, cursorNote{Context: note})
	case cli == Antigravity && note == "":
		return write(out, blockReply{})
	case cli == Antigravity:
		return write(out, stepsReply{Steps: []step{{message{note}}}})
	case note == "":
		return nil
	}
	return write(out, claudeNote{Output: &claudeContext{Event: "SessionStart", Context: note}})
}

func InvocationNote(out io.Writer, note string) error {
	none := ""
	reply := stepsReply{Steps: []step{}, Behavior: &none}
	if note != "" {
		reply.Steps = append(reply.Steps, step{message{note}})
	}
	return write(out, reply)
}

func ShowUser(out io.Writer, event, shown, context string) error {
	reply := claudeNote{Shown: shown}
	if context != "" {
		reply.Output = &claudeContext{Event: event, Context: context}
	}
	return write(out, reply)
}

func EditResult(out io.Writer, cli, problem string) error {
	switch {
	case cli == Cursor:
		return write(out, cursorNote{Context: problem})
	case cli == Antigravity:
		return write(out, overwriteReply{Result: problem})
	case problem == "":
		return nil
	}
	return write(out, blockReply{Decision: "block", Reason: problem})
}

func StopResult(out io.Writer, cli, problem string) error {
	switch {
	case cli == Claude && problem == "":
		return nil
	case cli == Claude:
		return write(out, blockReply{Decision: "block", Reason: problem})
	case cli == Antigravity && problem != "":
		return write(out, blockReply{Decision: "continue", Reason: problem})
	}
	return write(out, blockReply{})
}
