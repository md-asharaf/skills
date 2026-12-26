package hook

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
)

const (
	Claude      = "claude"
	Antigravity = "antigravity"
	Cursor      = "cursor"

	Shell = "shell"
	Write = "write"
	Read  = "read"
)

var CLIs = []string{Claude, Antigravity, Cursor}

var (
	commandKeys = []string{"command", "CommandLine", "cmd", "command_line"}
	pathKeys    = []string{"file_path", "notebook_path", "Path", "TargetFile", "AbsolutePath", "path", "file", "target_file"}
	patchKeys   = []string{"patch", "input"}
	patchPath   = regexp.MustCompile(`(?m)^(?:\*\*\* (?:(?:Update|Add|Delete) File|Move to): |\+\+\+ (?:[ab]/)?)(.+)$`)
	actions     = namedActions(map[string]string{
		Shell: "bash run_command shell shell_exec shell_command execute_command run_shell run_terminal_cmd terminal local_shell command exec",
		Write: "edit write multiedit multi_edit notebookedit edit_notebook edit_file write_file write_to_file write_blob file_change" +
			" replace_file_content multi_replace_file_content strreplace delete delete_directory move apply_patch apply_diff create_file" +
			" create_or_edit update_file remove_file rm_file search_replace patch",
		Read: "read read_file view_file view_file_outline view_code_item glob grep find_by_name grep_search list_dir ls",
	})
)

type Fields map[string]json.RawMessage

type Call struct {
	Tool       string
	Action     string
	Command    string
	HasCommand bool
	Paths      []string
	Dir        string
	Payload    Fields
	Skill      string
}

func namedActions(groups map[string]string) map[string]string {
	named := map[string]string{}
	for action, tools := range groups {
		for _, tool := range strings.Fields(tools) {
			named[tool] = action
		}
	}
	return named
}

func ReadCall(in io.Reader) Call {
	payload := Fields{}
	if json.NewDecoder(in).Decode(&payload) != nil {
		payload = Fields{}
	}
	name, args := payload.tool()
	return newCall(name, args, payload)
}

func newCall(name string, args, payload Fields) Call {
	call := Call{Tool: name, Action: actions[name], Dir: payload.dir(), Payload: payload}
	if name == "skill" {
		call.Skill, _ = args.Text("skill")
	}
	call.Command, call.HasCommand = args.Text(commandKeys...)
	if path, found := args.Text(pathKeys...); found {
		call.Paths = append(call.Paths, path)
	}
	for _, key := range patchKeys {
		patch, _ := args.Text(key)
		for _, found := range patchPath.FindAllStringSubmatch(patch, -1) {
			if path := strings.TrimSpace(found[1]); path != "" && path != "/dev/null" {
				call.Paths = append(call.Paths, path)
			}
		}
	}
	return call
}

func (c Call) RunsShell() bool {
	return c.HasCommand && (c.Action == Shell || c.Action == "")
}

func (c Call) WritesFiles() bool {
	return c.Action == Write || c.Action == ""
}

func (f Fields) Text(keys ...string) (string, bool) {
	for _, key := range keys {
		var value *string
		if json.Unmarshal(f[key], &value) == nil && value != nil {
			return *value, true
		}
	}
	return "", false
}

func (f Fields) object(keys ...string) Fields {
	for _, key := range keys {
		var found Fields
		if json.Unmarshal(f[key], &found) == nil && len(found) > 0 {
			return found
		}
		text, _ := f.Text(key)
		if json.Unmarshal([]byte(text), &found) == nil && len(found) > 0 {
			return found
		}
	}
	return nil
}

func (f Fields) tool() (string, Fields) {
	var name string
	var args Fields
	if call := f.object("toolCall", "tool_call"); call != nil {
		name, _ = call.Text("name")
		args = call.object("args", "arguments")
	} else {
		name, _ = f.Text("tool_name", "tool", "name")
		args = f.object("tool_input", "input", "args", "arguments")
		if event, _ := f.Text("hook_event_name"); name == "" && event == "beforeShellExecution" {
			name = Shell
		}
		if args == nil {
			args = f
		}
	}
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "cortex_step_type_"), args
}

func (f Fields) dir() string {
	if dir, _ := f.Text("cwd"); dir != "" {
		return dir
	}
	for _, key := range []string{"workspacePaths", "workspace_roots"} {
		var folders []string
		if json.Unmarshal(f[key], &folders) == nil && len(folders) > 0 && folders[0] != "" {
			return folders[0]
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return "/"
	}
	return dir
}
