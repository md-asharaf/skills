package hook

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

type Entry struct {
	Type    string          `json:"type"`
	Subtype string          `json:"subtype"`
	Folder  json.RawMessage `json:"cwd"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	ToolCalls []toolUse `json:"tool_calls"`
}

type toolUse struct {
	Name  string `json:"name"`
	Input Fields `json:"input"`
	Args  Fields `json:"args"`
}

func (e Entry) IsBoundary() bool {
	return (e.Type == "system" && e.Subtype == "compact_boundary") || e.Type == "COMPACTION" || e.Type == "COMPACT_BOUNDARY"
}

func (e Entry) Calls() []Call {
	uses := e.ToolCalls
	if e.Type == "assistant" && json.Unmarshal(e.Message.Content, &uses) != nil {
		return nil
	}
	var calls []Call
	for _, use := range uses {
		args := use.Input
		if args == nil {
			args = use.Args
		}
		calls = append(calls, newCall(strings.ToLower(use.Name), args, Fields{"cwd": e.Folder}))
	}
	return calls
}

func EachEntry(file string, visit func(entry Entry, size int)) error {
	stream, err := os.Open(file)
	if err != nil {
		return err
	}
	defer stream.Close()
	reader := bufio.NewReaderSize(stream, 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			var entry Entry
			if json.Unmarshal(line, &entry) != nil {
				entry = Entry{}
			}
			visit(entry, len(line))
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (f Fields) Transcript() string {
	file, _ := f.Text("transcript_path", "transcriptPath")
	return file
}

func (f Fields) Session() string {
	session, _ := f.Text("session_id", "conversationId", "conversation_id")
	return session
}

func (f Fields) True(key string) bool {
	var value bool
	return json.Unmarshal(f[key], &value) == nil && value
}

func (f Fields) Number(key string) int {
	var value int
	if json.Unmarshal(f[key], &value) != nil {
		return 0
	}
	return value
}
