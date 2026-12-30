# agent-standards

One Go program with everything the agents run: hooks, rule check, project setup, review and machine install.
`../scripts/agent-standards <command>` builds and runs it; `../scripts/managed-layer.sh install` installs it for every hook.

## Where to change what

| To change | Look in |
| :--- | :--- |
| What is refused or asked (`guard`) | `internal/hooks/guard`: `git.go`, `migrate.go`, `delete.go`, `packages.go`, `protect.go`; cases in `testdata/commands.json` |
| Rules opened before editing (`inspection-log`) | `internal/hooks/inspect` |
| Basis named for a recommended option (`question-basis`) | `internal/hooks/question` |
| Checks after an edit and before stopping (`post-edit`, `stop`) | `internal/hooks/edits` |
| Session start and context notices (`session-check`, `context-budget`) | `internal/hooks/session` |
| List of changed rule files (`rule-changes`) | `internal/hooks/changes` |
| How each CLI's tool calls are read and answered | `internal/hooks/hook` |
| How shell commands are understood | `internal/shell` |
| Code and memory rules (`check`) | `internal/rules`; cases in `testdata/cases.json` |
| Languages, servers and UIs found in a project, and the side a file belongs to | `internal/detect` |
| What each kind of project gets | `internal/setup/testdata/projects.json`: one sample per kind; add one for a new kind |
| Project setup (`setup`, `projects`, `protection`) | `internal/setup` (see below) |
| Review context and review gate (`review-diff`, `review-gate`) | `internal/review` |
| Links, git hooks and settings of this machine, and taking them away again (`machine`, `machine --remove`) | `internal/machine` |
| Project root, level and settings file | `internal/project` |
| Tests of templates, workflows, reviewers and the installer | `internal/testing/standard` |

`internal/setup` is named by step: `choose_*` (tools and level), `create*` (files it adds), `check_*` (what it inspects), `report*` (what it prints). `guides.tmpl` holds the text of every created guide.

`internal/rules` uses only the standard library and no other package here, because setup copies it into projects.

## Test

`go vet ./... && go test -count=1 ./...` here, or `../scripts/check-skills.sh` for the whole repository. `-count=1` matters: some tests read files outside this folder, which Go's test cache does not notice.
