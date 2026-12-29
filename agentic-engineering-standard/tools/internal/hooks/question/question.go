package question

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"agent-standards/internal/hooks/hook"
)

const reason = "Name the basis first (§12.4): %s. Open official documentation or a real production system for each one, " +
	"then compare the options again and recommend another one if the source favours it. In the description of each recommended option " +
	"write `Basis:` with a link to what you opened, or `Basis: my judgment only` when you looked and found no source, " +
	"never when you did not look, and state its main downside and refactor cost. Then ask again."

var (
	recommended = regexp.MustCompile(`(?i)\(recommended\)`)
	basis       = regexp.MustCompile(`(?is)\bbasis:.*?(https?://\S+|my judge?ment only)`)
)

type call struct {
	Tool  string `json:"tool_name"`
	Input input  `json:"tool_input"`
}

type input struct {
	Questions []item `json:"questions"`
}

type item struct {
	Text    string   `json:"question"`
	Options []option `json:"options"`
}

type option struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

func Run(cli string, in io.Reader, out io.Writer) error {
	var asked call
	if json.NewDecoder(in).Decode(&asked) != nil || asked.Tool != "AskUserQuestion" {
		return hook.AllowTool(out, cli)
	}
	missing := withoutBasis(asked.Input.Questions)
	if len(missing) == 0 {
		return hook.AllowTool(out, cli)
	}
	return hook.AnswerTool(out, cli, "deny", fmt.Sprintf(reason, strings.Join(missing, ", ")))
}

func withoutBasis(questions []item) []string {
	var missing []string
	for _, question := range questions {
		for _, choice := range question.Options {
			if recommended.MatchString(choice.Label) && !basis.MatchString(choice.Description) {
				missing = append(missing, fmt.Sprintf("%q has none", choice.Label))
			}
		}
	}
	return missing
}
