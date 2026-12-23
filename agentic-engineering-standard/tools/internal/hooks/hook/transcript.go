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
	Source  string          `json:"source"`
	Content json.RawMessage `json:"content"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

func (e Entry) IsBoundary() bool {
	return (e.Type == "system" && e.Subtype == "compact_boundary") || e.Type == "COMPACTION" || e.Type == "COMPACT_BOUNDARY"
}

func (e Entry) AssistantText() string {
	var text string
	if e.Type == "PLANNER_RESPONSE" && e.Source == "MODEL" && json.Unmarshal(e.Content, &text) == nil {
		return text
	}
	if e.Type != "assistant" {
		return ""
	}
	if json.Unmarshal(e.Message.Content, &text) == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(e.Message.Content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		if block.Type == "text" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n")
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
