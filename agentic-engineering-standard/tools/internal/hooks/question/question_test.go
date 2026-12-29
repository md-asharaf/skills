package question

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/testing/hooktest"
)

func answer(t *testing.T, payload string) string {
	t.Helper()
	var out bytes.Buffer
	hooktest.Must(t, Run(hook.Claude, strings.NewReader(payload), &out))
	return out.String()
}

func asked(t *testing.T, tool string, options ...option) string {
	t.Helper()
	data, err := json.Marshal(call{Tool: tool, Input: input{Questions: []item{{Text: "Which one?", Options: options}}}})
	hooktest.Must(t, err)
	return answer(t, string(data))
}

func TestRecommendedOptionNamesItsBasis(t *testing.T) {
	const tool = "AskUserQuestion"
	other := option{Label: "Leave it", Description: "No work."}
	cases := []struct {
		name        string
		tool        string
		label       string
		description string
		denied      bool
	}{
		{"no basis", tool, "Limit (Recommended)", "Closes the gap.", true},
		{"a link", tool, "Limit (Recommended)", "Closes the gap. Basis: https://www.postgresql.org/docs/", false},
		{"a name before the link", tool, "Limit (Recommended)", "Basis: PostgreSQL manual, https://www.postgresql.org/docs/", false},
		{"only judgment", tool, "Limit (Recommended)", "Closes the gap. Basis: my judgment only.", false},
		{"other spelling and case", tool, "Limit (recommended)", "basis: My judgement only", false},
		{"a source without a link", tool, "Limit (Recommended)", "Basis: Shopify does it", true},
		{"an empty basis", tool, "Limit (Recommended)", "Basis:", true},
		{"a link without a basis", tool, "Limit (Recommended)", "See https://example.com/docs", true},
		{"a link before the basis", tool, "Limit (Recommended)", "https://example.com/docs Basis: industry standard", true},
		{"nothing recommended", tool, "Limit", "Closes the gap.", false},
		{"another tool", "Bash", "Limit (Recommended)", "Closes the gap.", false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := asked(t, test.tool, option{Label: test.label, Description: test.description}, other)
			if strings.Contains(got, `"deny"`) != test.denied {
				t.Errorf("wanted denied=%v, got %q", test.denied, got)
			}
		})
	}
}

func TestEveryQuestionIsChecked(t *testing.T) {
	good := item{Text: "First?", Options: []option{{Label: "A (Recommended)", Description: "Basis: my judgment only"}}}
	bad := item{Text: "Second?", Options: []option{{Label: "B"}, {Label: "C (Recommended)"}}}
	data, err := json.Marshal(call{Tool: "AskUserQuestion", Input: input{Questions: []item{good, bad}}})
	hooktest.Must(t, err)
	got := answer(t, string(data))
	if !strings.Contains(got, `"deny"`) || !strings.Contains(got, "C (Recommended)") || strings.Contains(got, "A (Recommended)") {
		t.Errorf("only the second question should be named, got %q", got)
	}
	for _, help := range []string{
		"compare the options again", "recommend another one if the source favours it",
		"`Basis:` with a link", "`Basis: my judgment only`", "never when you did not look",
	} {
		if !strings.Contains(got, help) {
			t.Errorf("the reason should say %q, got %q", help, got)
		}
	}
}

func TestUnreadableCallPasses(t *testing.T) {
	for _, payload := range []string{"", "not json", `{"tool_name":"AskUserQuestion","tool_input":{"questions":"x"}}`} {
		if got := answer(t, payload); got != "" {
			t.Errorf("%q: got %q", payload, got)
		}
	}
}
