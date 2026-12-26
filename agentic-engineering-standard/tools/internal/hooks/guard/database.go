package guard

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"agent-standards/internal/shell"
)

type client struct {
	withValue    string
	switches     string
	longValues   []string
	longSwitches []string
	isRedis      bool
}

var (
	databaseTools = []string{"psql", "pg_restore", "dropdb", "mysql", "mongosh", "mongo", "redis-cli", "sqlcmd", "sqlite3"}
	clients       = map[string]client{
		"psql": {
			withValue: "cdfFhLopPRTUv", switches: "aAbeEHlnqsStwWxXz01",
			longValues:   strings.Fields("username port command file set variable"),
			longSwitches: strings.Fields("no-password quiet tuples-only no-align csv no-psqlrc single-transaction"),
		},
		"pg_restore": {
			withValue: "dfFhIjLnNpPStTU", switches: "aceCOsvwWx1",
			longValues:   strings.Fields("username port jobs format"),
			longSwitches: strings.Fields("no-password clean if-exists no-owner no-privileges create data-only schema-only exit-on-error single-transaction verbose"),
		},
		"dropdb": {
			withValue: "hpU", switches: "efiwW",
			longValues:   strings.Fields("username port"),
			longSwitches: strings.Fields("no-password if-exists force"),
		},
		"redis-cli": {
			withValue: "adDhinprsut", switches: "cex", isRedis: true,
			longValues:   strings.Fields("user pass"),
			longSwitches: strings.Fields("no-auth-warning raw no-raw"),
		},
	}
	severalOptions = regexp.MustCompile(`\s-`)
	dockerNames    = strings.Fields("DOCKER_HOST DOCKER_CONTEXT CONTAINER_HOST CONTAINER_CONNECTION")
	serverChoice   = regexp.MustCompile(`\bcontext\s+use\b|\bsystem\s+connection\b|\b(?:DOCKER_HOST|DOCKER_CONTEXT|DOCKER_CONFIG|CONTAINER_HOST|CONTAINER_CONNECTION|PGHOST|PGHOSTADDR|PGSERVICE|PGSERVICEFILE|PGDATABASE)\b`)
	localName      = regexp.MustCompile(`^(?:localhost|127\.0\.0\.1|::1)$`)
)

func opensDatabase(c shell.Command) string {
	if !slices.Contains(databaseTools, c.Name()) {
		return ""
	}
	inMemory := c.Name() == "sqlite3" && slices.Contains(c.Args, ":memory:")
	if inMemory || slices.ContainsFunc(c.Args, func(arg string) bool { return slices.Contains(informational, arg) }) || staysHere(c) {
		return ""
	}
	return "Runs commands against a database that is not clearly in a container on this machine."
}

func staysHere(c shell.Command) bool {
	tool, isKnown := clients[c.Name()]
	if !isKnown || !c.InContainer || c.MayLeave || c.ViaXargs || c.Unsure || usesOtherDocker() {
		return false
	}
	found := addresses{}
	if !found.read(tool, c.Args[1:]) || slices.ContainsFunc(found.databases, namesServer) {
		return false
	}
	return !slices.ContainsFunc(found.hosts, func(host string) bool { return !localName.MatchString(host) })
}

func usesOtherDocker() bool {
	return slices.ContainsFunc(dockerNames, func(name string) bool {
		value := os.Getenv(name)
		return value != "" && !strings.HasPrefix(value, "unix://")
	})
}

type addresses struct{ hosts, databases []string }

func (a *addresses) read(tool client, args []string) bool {
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		isKnown := true
		switch {
		case arg == "--":
		case strings.HasPrefix(arg, "--"):
			args, isKnown = a.readLong(tool, arg[2:], args)
		case len(arg) > 1 && strings.HasPrefix(arg, "-"):
			args, isKnown = a.readShort(tool, arg[1:], args)
		case tool.isRedis:
			return !strings.HasPrefix(arg, "$") && !strings.HasPrefix(arg, "`")
		default:
			a.databases = append(a.databases, arg)
		}
		if !isKnown {
			return false
		}
	}
	return true
}

func (a *addresses) readLong(tool client, option string, rest []string) (after []string, isKnown bool) {
	name, value, isJoined := strings.Cut(option, "=")
	if slices.Contains(tool.longSwitches, name) {
		return rest, true
	}
	if !isJoined {
		if len(rest) == 0 {
			return rest, false
		}
		value, rest = rest[0], rest[1:]
	}
	switch name {
	case "host":
		a.hosts = append(a.hosts, value)
	case "dbname":
		a.databases = append(a.databases, value)
	default:
		return rest, slices.Contains(tool.longValues, name) && !severalOptions.MatchString(value) || name == "command"
	}
	return rest, !tool.isRedis
}

func (a *addresses) readShort(tool client, letters string, rest []string) (after []string, isKnown bool) {
	for index, letter := range letters {
		flag := string(letter)
		if strings.Contains(tool.switches, flag) {
			continue
		}
		value := letters[index+1:]
		if !strings.Contains(tool.withValue, flag) || value == "" && len(rest) == 0 {
			return rest, false
		}
		if value == "" {
			value, rest = rest[0], rest[1:]
		}
		switch {
		case flag == "h":
			a.hosts = append(a.hosts, value)
		case tool.isRedis && flag == "u" || !tool.isRedis && flag == "d":
			a.databases = append(a.databases, value)
		}
		return rest, flag == "c" || !severalOptions.MatchString(value)
	}
	return rest, true
}

func namesServer(database string) bool {
	return severalOptions.MatchString(database) || strings.Contains(database, "=") || strings.Contains(database, "://") || strings.HasPrefix(database, "$") || strings.HasPrefix(database, "`")
}
