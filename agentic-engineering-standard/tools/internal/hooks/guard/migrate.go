package guard

import (
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

type migrator struct {
	steps []string
	safe  []string
}

var migrators = map[string]migrator{
	"drizzle-kit":   {steps: []string{"migrate", "push", "drop"}},
	"prisma":        {steps: []string{"migrate deploy", "migrate dev", "migrate reset", "migrate resolve", "db push", "db execute"}, safe: []string{"--create-only"}},
	"alembic":       {steps: []string{"upgrade", "downgrade", "stamp"}, safe: []string{"--sql"}},
	"manage.py":     {steps: []string{"migrate", "flush"}, safe: []string{"--plan", "--check"}},
	"django-admin":  {steps: []string{"migrate", "flush"}, safe: []string{"--plan", "--check"}},
	"goose":         {steps: []string{"up", "up-by-one", "up-to", "down", "down-to", "redo", "reset"}},
	"flyway":        {steps: []string{"migrate", "clean", "undo", "repair"}},
	"liquibase":     {steps: []string{"update", "rollback", "drop-all", "dropAll"}},
	"sqlx":          {steps: []string{"migrate run", "migrate revert", "database drop", "database reset"}},
	"diesel":        {steps: []string{"migration run", "migration revert", "migration redo", "database reset"}},
	"knex":          {steps: []string{"migrate:latest", "migrate:up", "migrate:down", "migrate:rollback"}},
	"typeorm":       {steps: []string{"migration:run", "migration:revert", "schema:drop", "schema:sync"}},
	"dotnet":        {steps: []string{"ef database update", "ef database drop"}},
	"mix":           {steps: []string{"ecto.migrate", "ecto.rollback", "ecto.drop", "ecto.reset"}},
	"supabase":      {steps: []string{"db push", "db reset", "migration up"}},
	"atlas":         {steps: []string{"migrate apply", "migrate down", "schema apply"}, safe: []string{"--dry-run"}},
	"dbmate":        {steps: []string{"up", "down", "migrate", "rollback", "drop"}},
	"wrangler":      {steps: []string{"d1 migrations apply"}},
	"hasura":        {steps: []string{"migrate apply"}},
	"migrate":       {steps: []string{"up", "down", "drop", "force", "goto"}},
	"sequelize":     {steps: []string{"db:migrate", "db:migrate:undo", "db:migrate:undo:all", "db:seed", "db:seed:all", "db:drop"}},
	"artisan":       {steps: []string{"migrate", "migrate:fresh", "migrate:refresh", "migrate:reset", "migrate:rollback", "db:wipe"}, safe: []string{"--pretend"}},
	"sequelize-cli": {steps: []string{"db:migrate", "db:migrate:undo", "db:migrate:undo:all", "db:seed", "db:seed:all", "db:drop"}},
}

var (
	packageTools  = []string{"npm", "pnpm", "yarn", "bun"}
	everyPackage  = []string{"workspaces", "recursive", "multi", "m"}
	scriptRunners = []string{"npm", "pnpm", "yarn", "bun", "make", "just", "task", "turbo", "nx", "rake", "rails"}
	separators    = regexp.MustCompile(`[:_.-]`)
	databaseWords = []string{"db", "database", "schema", "prisma", "drizzle", "migration", "migrations", "migrate"}
	changeWords   = []string{"push", "rollback", "reset", "drop", "seed", "migrate"}
	applyWords    = []string{"run", "up", "down", "apply", "deploy", "revert", "latest", "undo"}
	scopeWords    = []string{"dev", "prod", "production", "staging", "local", "test", "force", "all", "fresh", "refresh", "db", "api"}
	readingWords  = []string{"status", "check", "generate", "create", "diff", "make", "new", "list", "validate", "verify", "plan", "show", "lint", "version"}
)

func migrates(c shell.Command) string {
	if !appliesMigration(c) || slices.Contains(c.Args, "--help") {
		return ""
	}
	return "Migrations and schema changes against a database are applied by the user."
}

func appliesMigration(c shell.Command) bool {
	words := operands(c)
	if slices.Contains(scriptRunners, c.Name()) {
		names := scriptNames(c.Name(), c.Args[1:])
		return slices.ContainsFunc(names, isMigrationScript) || slices.ContainsFunc(names, func(name string) bool { return runsMigrator(c.Args, name) })
	}
	tool, known := migrators[c.Name()]
	if !known || slices.ContainsFunc(c.Args, func(arg string) bool { return slices.Contains(tool.safe, arg) }) {
		return false
	}
	line := " " + strings.Join(words, " ") + " "
	return slices.ContainsFunc(tool.steps, func(step string) bool { return strings.Contains(line, " "+step+" ") })
}

func scriptNames(runner string, args []string) []string {
	if runner == "pnpm" {
		args = slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == "-w" })
	}
	words := shell.SkipValues(args)
	if !slices.Contains(packageTools, runner) || len(words) == 0 {
		return words
	}
	if slices.Contains(everyPackage, words[0]) {
		words = words[1:]
		if at := slices.IndexFunc(words, func(word string) bool { return word == "run" || word == "exec" }); at >= 0 {
			words = words[at+1:]
		}
	}
	if len(words) > 2 && words[0] == "workspace" {
		words = words[2:]
	}
	if len(words) > 1 && (words[0] == "run" || words[0] == "run-script") {
		words = words[1:]
	}
	return words[:min(1, len(words))]
}

func runsMigrator(args []string, name string) bool {
	_, known := migrators[name]
	return known && appliesMigration(shell.Command{Args: args[slices.Index(args, name):]})
}

func isMigrationScript(name string) bool {
	words := separators.Split(strings.ToLower(name), -1)
	has := func(group []string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return slices.Contains(group, word) })
	}
	if has(readingWords) {
		return false
	}
	if at := slices.Index(words, "migrate"); at >= 0 {
		return at == len(words)-1 || slices.Contains(applyWords, words[at+1]) || slices.Contains(changeWords, words[at+1]) || slices.Contains(scopeWords, words[at+1])
	}
	if slices.Contains(words, "migration") || slices.Contains(words, "migrations") {
		return has(applyWords)
	}
	return has(databaseWords) && has(changeWords)
}
