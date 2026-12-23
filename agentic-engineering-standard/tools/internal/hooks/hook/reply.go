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

type cursorReply struct {
	Permission   string `json:"permission"`
	UserMessage  string `json:"user_message,omitempty"`
	AgentMessage string `json:"agent_message,omitempty"`
}

func AllowTool(out io.Writer, cli string) error {
	switch cli {
	case Antigravity:
		return Encode(out, antigravityReply{Decision: "allow"})
	case Cursor:
		return Encode(out, cursorReply{Permission: "allow"})
	}
	return nil
}

func AnswerTool(out io.Writer, cli, decision, reason string) error {
	switch cli {
	case Antigravity:
		return Encode(out, antigravityReply{Decision: decision, Reason: reason})
	case Cursor:
		return Encode(out, cursorReply{Permission: decision, UserMessage: reason, AgentMessage: reason})
	}
	return Encode(out, claudeReply{claudeDecision{Event: "PreToolUse", Decision: decision, Reason: reason}})
}

func Encode[T claudeReply | antigravityReply | cursorReply](out io.Writer, reply T) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(reply)
}
