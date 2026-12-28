package machine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

var (
	weakRule         = regexp.MustCompile(`\bpush\b|filter-branch|filter-repo|git rebase|git reset|--no-verify|(npm|pnpm|yarn) (install|add) \*`)
	antigravityRules = []string{
		"command(git push*)", "command(*--no-verify*)", "command(*git commit -n*)", "command(*HUSKY=0*)", "command(*git filter-branch*)",
		"command(*git filter-repo*)", "command(*drizzle-kit migrate*)", "command(*drizzle-kit push*)",
	}
)

type field struct {
	name  string
	value json.RawMessage
}

type object []field

func readObject(data []byte) (object, error) {
	reader := json.NewDecoder(bytes.NewReader(data))
	start, err := reader.Token()
	if err != nil {
		return nil, err
	}
	if start != json.Delim('{') {
		return nil, errors.New("a JSON object is needed")
	}
	var found object
	for reader.More() {
		name, err := reader.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := reader.Decode(&value); err != nil {
			return nil, err
		}
		found = append(found, field{fmt.Sprint(name), value})
	}
	_, err = reader.Token()
	return found, err
}

func (o object) get(name string) json.RawMessage {
	for _, item := range o {
		if item.name == name {
			return item.value
		}
	}
	return nil
}

func (o object) with(name string, value json.RawMessage) object {
	for index, item := range o {
		if item.name == name {
			changed := slices.Clone(o)
			changed[index].value = value
			return changed
		}
	}
	return append(slices.Clone(o), field{name, value})
}

func (o object) text() json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for index, item := range o {
		if index > 0 {
			out.WriteByte(',')
		}
		out.Write(quoted(item.name))
		out.WriteByte(':')
		out.Write(item.value)
	}
	out.WriteByte('}')
	return out.Bytes()
}

func quoted(text string) []byte {
	var out bytes.Buffer
	writer := json.NewEncoder(&out)
	writer.SetEscapeHTML(false)
	if writer.Encode(text) != nil {
		return []byte(`""`)
	}
	return bytes.TrimSpace(out.Bytes())
}

func inner(raw json.RawMessage) (object, error) {
	if raw == nil {
		return nil, nil
	}
	return readObject(raw)
}

func addRules(permissions object, name string, wanted []string) (object, error) {
	var current []string
	if raw := permissions.get(name); raw != nil {
		if err := json.Unmarshal(raw, &current); err != nil {
			return nil, err
		}
	}
	joined := slices.Clone(current)
	for _, rule := range wanted {
		if !slices.Contains(joined, rule) {
			joined = append(joined, rule)
		}
	}
	if len(joined) == len(current) {
		return permissions, nil
	}
	slices.Sort(joined)
	parts := make([][]byte, len(joined))
	for index, rule := range joined {
		parts[index] = quoted(rule)
	}
	return permissions.with(name, slices.Concat([]byte("["), bytes.Join(parts, []byte(",")), []byte("]"))), nil
}

func sameJSON(first, second []byte) (bool, error) {
	var one, two bytes.Buffer
	err := errors.Join(json.Compact(&one, first), json.Compact(&two, second))
	return bytes.Equal(one.Bytes(), two.Bytes()), err
}

func editSettings(place string, change func(object) (object, error)) (bool, error) {
	data, err := os.ReadFile(place)
	if os.IsNotExist(err) {
		data, err = []byte("{}"), nil
	}
	if err != nil {
		return false, err
	}
	before, err := readObject(data)
	if err != nil {
		return false, fmt.Errorf("%s: %w; fix it first", place, err)
	}
	after, err := change(before)
	if err != nil {
		return false, fmt.Errorf("%s: %w", place, err)
	}
	if isSame, err := sameJSON(before.text(), after.text()); err != nil || isSame {
		return false, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, after.text(), "", "  "); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(place), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(place, append(out.Bytes(), '\n'), 0o644)
}

func (i *installer) updateSettings() error {
	if i.uses("claude") {
		if err := i.updateClaude(); err != nil {
			return err
		}
	}
	if !i.uses("antigravity") {
		return nil
	}
	place := filepath.Join(i.home, ".gemini/antigravity-cli/settings.json")
	isChanged, err := editSettings(place, func(data object) (object, error) {
		permissions, err := inner(data.get("permissions"))
		if err != nil {
			return nil, err
		}
		permissions, err = addRules(permissions, "deny", antigravityRules)
		return data.with("permissions", permissions.text()), err
	})
	if isChanged {
		i.done = append(i.done, "updated "+place)
	}
	return err
}

func (i *installer) updateClaude() error {
	var managed struct {
		Permissions struct {
			Deny []string `json:"deny"`
			Ask  []string `json:"ask"`
		} `json:"permissions"`
	}
	data, err := os.ReadFile(filepath.Join(i.standard, "enforcement/managed-settings.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &managed); err != nil {
		return err
	}
	place := filepath.Join(i.home, ".claude/settings.json")
	isChanged, err := editSettings(place, func(data object) (object, error) {
		permissions, err := inner(data.get("permissions"))
		if err != nil {
			return nil, err
		}
		if permissions, err = addRules(permissions, "deny", managed.Permissions.Deny); err != nil {
			return nil, err
		}
		if permissions, err = addRules(permissions, "ask", managed.Permissions.Ask); err != nil {
			return nil, err
		}
		i.reportWeakRules(permissions)
		return data.with("permissions", permissions.text()), nil
	})
	if isChanged {
		i.done = append(i.done, "updated "+place)
	}
	return err
}

func (i *installer) reportWeakRules(permissions object) {
	var allowed []string
	if raw := permissions.get("allow"); raw == nil || json.Unmarshal(raw, &allowed) != nil {
		return
	}
	for _, rule := range allowed {
		if weakRule.MatchString(rule) {
			i.todo = append(i.todo, "REVIEW allow rule that weakens the guard: "+rule)
		}
	}
}
