package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"agent-standards/internal/hooks/changes"
	"agent-standards/internal/hooks/edits"
	"agent-standards/internal/hooks/guard"
	"agent-standards/internal/hooks/hook"
	"agent-standards/internal/hooks/inspect"
	"agent-standards/internal/hooks/question"
	"agent-standards/internal/hooks/session"
	"agent-standards/internal/machine"
	"agent-standards/internal/review"
	"agent-standards/internal/rules"
	"agent-standards/internal/setup"
	"agent-standards/internal/source"
)

type hookRunner func(cli string, in io.Reader, out io.Writer) error

var hooks = map[string]hookRunner{
	"guard":          guard.Run,
	"inspection-log": inspect.Run,
	"question-basis": question.Run,
	"rule-changes":   changes.Run,
	"session-check":  session.Start,
	"post-edit":      edits.AfterEdit,
	"stop":           edits.BeforeStop,
}

var commands = map[string]func(args []string, out io.Writer) (int, error){
	"check":        rules.Run,
	"guard-report": guard.Report,
	"machine":      machine.Install,
	"projects":     setup.Overview,
	"protection":   setup.Protection,
	"review-diff":  review.Diff,
	"review-gate":  review.Gate,
	"setup":        setup.Run,
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "agent-standards:", err)
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("stopped by a bug: %v", cause)
		}
	}()
	if len(args) == 0 {
		return fmt.Errorf("name a command")
	}
	name := args[0]
	if name == "version" {
		fmt.Println(source.Built)
		return nil
	}
	if name == "fingerprint" && len(args) == 2 {
		found, err := source.Fingerprint(args[1])
		fmt.Println(found)
		return err
	}
	if command := commands[name]; command != nil {
		code, err := command(args[1:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, "agent-standards:", err)
		}
		os.Exit(code)
	}
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	cli := flags.String("cli", hook.Claude, "one of "+strings.Join(hook.CLIs, ", "))
	limit := flags.Int("max-bytes", session.DefaultBudget, "transcript size that triggers the context notice")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if !slices.Contains(hook.CLIs, *cli) {
		return fmt.Errorf("unknown cli %q", *cli)
	}
	if name == "context-budget" {
		return session.Budget(*limit, os.Stdin, os.Stdout)
	}
	runner, known := hooks[name]
	if !known {
		return fmt.Errorf("unknown command %q", name)
	}
	return runner(*cli, os.Stdin, os.Stdout)
}
