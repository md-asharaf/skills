package hook

import (
	"encoding/json"
	"io"
)

type claudeReply struct {
	Output claudeDecision `json:"hookSpecificOutput"`
}

type claudeDecision struct {
	Event    string `json:"hookEventName"`
	Decision string `json:"permissionDecision"`
	Reason   string `json:"permissionDecisionReason"`
}

type antigravityReply struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

func AllowTool(out io.Writer, cli string) error {
	if cli == Antigravity {
		return Encode(out, antigravityReply{Decision: "allow"})
	}
	return nil
}

func AnswerTool(out io.Writer, cli, decision, reason string) error {
	if cli == Antigravity {
		return Encode(out, antigravityReply{Decision: decision, Reason: reason})
	}
	return Encode(out, claudeReply{claudeDecision{Event: "PreToolUse", Decision: decision, Reason: reason}})
}

func Encode[T claudeReply | antigravityReply](out io.Writer, reply T) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(reply)
}
