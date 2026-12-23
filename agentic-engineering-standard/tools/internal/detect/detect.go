package detect

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	deepest  = 3
	addedBy  = "scripts/checks/"
	gateFile = "scripts/gates.sh"
)

var (
	skipped        = strings.Fields(".git node_modules vendor dist build target .venv venv .next .turbo coverage .dart_tool Pods .skills")
	workspaceFiles = strings.Fields("pnpm-workspace.yaml turbo.json nx.json lerna.json go.work rush.json")
	uiPackages     = strings.Fields("react react-dom vue svelte @sveltejs/kit @angular/core next nuxt solid-js preact astro @remix-run/react expo react-native @builder.io/qwik lit")
	jsxPackages    = strings.Fields("react next solid-js preact @builder.io/qwik @remix-run/react expo react-native")
	routePackages  = strings.Fields("@remix-run/react @react-router/node @react-router/cloudflare @react-router/serve @react-router/architect @react-router/dev")
	serverPackages = strings.Fields("@nestjs/core express fastify koa hono @hapi/hapi @adonisjs/core elysia @trpc/server @apollo/server")
	serverFiles    = map[string]*regexp.Regexp{
		"next":             regexp.MustCompile(`^(?:src/)?(?:app/(?:.+/)?route|pages/api/.+)\.[jt]sx?$`),
		"nuxt":             regexp.MustCompile(`^server/(?:api|routes|middleware)/.+\.[cm]?[jt]s$`),
		"@sveltejs/kit":    regexp.MustCompile(`(?:^|/)(?:\+(?:server|page\.server|layout\.server)|hooks\.server)\.[jt]s$`),
		"@remix-run/react": regexp.MustCompile(`\.server\.[jt]sx?$`),
		"astro":            regexp.MustCompile(`^src/(?:pages|actions)/.+\.[jt]s$`),
	}
	script        = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	staticFile    = regexp.MustCompile(`\.(?:xml|txt|webmanifest|json|ico)(?:/|\.[jt]s$)`)
	routeCode     = regexp.MustCompile(`(?m)^export (?:async function|function|const) (?:action|loader)\b`)
	serverAction  = regexp.MustCompile(`(?m)^\s*['"]use server['"]`)
	denoFunctions = regexp.MustCompile(`^(?:.+/)?supabase/functions/`)
	goServer      = regexp.MustCompile(`gin-gonic/gin|labstack/echo|gofiber/fiber|go-chi/chi|gorilla/mux|google\.golang\.org/grpc|connectrpc\.com`)
	goListener    = regexp.MustCompile(`\bhttp\.(?:ListenAndServe|Serve|Server\{|NewServeMux|HandleFunc)`)
	languages     = []language{
		{"python", strings.Fields("pyproject.toml requirements*.txt setup.py Pipfile"), nil, regexp.MustCompile(`(?i)\b(?:fastapi|flask|django|starlette|litestar|aiohttp|tornado|sanic|falcon|quart|bottle|grpcio|strawberry-graphql|ariadne)\b`)},
		{"rust", []string{"Cargo.toml"}, regexp.MustCompile(`\b(?:yew|leptos|dioxus|tauri)\b`), regexp.MustCompile(`\b(?:axum|actix-web|rocket|warp|poem|tide|salvo|tonic)\b`)},
		{"jvm", strings.Fields("pom.xml build.gradle*"), regexp.MustCompile(`com\.android\.application`), regexp.MustCompile(`spring-boot-starter-web|io\.ktor|io\.quarkus|io\.micronaut|io\.javalin|jakarta\.servlet`)},
		{"dotnet", strings.Fields("*.csproj *.sln"), nil, regexp.MustCompile(`Microsoft\.NET\.Sdk\.Web|Microsoft\.AspNetCore`)},
		{"php", []string{"composer.json"}, nil, regexp.MustCompile(`laravel/framework|symfony/|slim/slim|laminas/`)},
		{"ruby", []string{"Gemfile"}, nil, regexp.MustCompile(`\b(?:rails|sinatra|hanami|grape|roda)\b`)},
		{"dart", []string{"pubspec.yaml"}, regexp.MustCompile(`flutter:`), regexp.MustCompile(`\b(?:shelf|dart_frog|serverpod|conduit|aqueduct)\b`)},
		{"elixir", []string{"mix.exs"}, nil, regexp.MustCompile(`:(?:phoenix|plug_cowboy|bandit|absinthe)\b`)},
		{"swift", []string{"Package.swift"}, regexp.MustCompile(`\b(?:SwiftUI|UIKit|AppKit)\b`), nil},
	}
)

type language struct {
	name   string
	files  []string
	ui     *regexp.Regexp
	server *regexp.Regexp
}

type Parts struct {
	Languages []string
	Servers   []string
	UIs       []string
	Workspace bool
	JSX       bool
}

type finder struct {
	root    string
	files   []string
	folders map[string][]string
	parts   Parts
}

func Files(root string) []string {
	command := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	command.Dir = root
	listing, err := command.Output()
	names := strings.Split(string(listing), "\x00")
	if err != nil {
		names = walk(root)
	}
	names = slices.DeleteFunc(names, func(name string) bool {
		inSkipped := slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool { return slices.Contains(skipped, part) })
		return name == "" || name == gateFile || strings.HasPrefix(name, addedBy) || inSkipped
	})
	slices.Sort(names)
	return slices.Compact(names)
}

func walk(root string) []string {
	var names []string
	err := filepath.WalkDir(root, func(place string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if slices.Contains(skipped, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		name, err := filepath.Rel(root, place)
		names = append(names, filepath.ToSlash(name))
		return err
	})
	if err != nil {
		return nil
	}
	return names
}

func Read(root, name string) string {
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return ""
	}
	return strings.ToValidUTF8(string(data), "")
}

func Find(root string) Parts {
	f := finder{root: root, files: Files(root), folders: map[string][]string{}}
	for _, name := range f.files {
		folder := path.Dir(name)
		f.folders[folder] = append(f.folders[folder], path.Base(name))
		if before, _, found := strings.Cut(name, ".xcodeproj/"); found {
			f.add("swift", path.Dir(before), true, false)
		}
		if place := denoFunctions.FindString(name); place != "" && strings.HasSuffix(name, ".ts") {
			f.add("deno", path.Clean(place), false, true)
		}
	}
	for _, folder := range slices.Sorted(maps.Keys(f.folders)) {
		if depth := strings.Count(folder, "/") + 1; folder == "." || depth <= deepest && !strings.HasPrefix(folder, ".") {
			f.look(folder)
		}
	}
	f.parts.Workspace = f.isWorkspace()
	slices.Sort(f.parts.Languages)
	return f.parts
}

func (f *finder) add(name, folder string, isUI, isServer bool) {
	keep := func(list *[]string, value string) {
		if !slices.Contains(*list, value) {
			*list = append(*list, value)
		}
	}
	keep(&f.parts.Languages, name)
	if isUI {
		keep(&f.parts.UIs, folder)
	}
	if isServer {
		keep(&f.parts.Servers, folder)
	}
}

func (f *finder) look(folder string) {
	names := f.folders[folder]
	if slices.Contains(names, "package.json") {
		f.lookAtPackage(folder)
	}
	if slices.Contains(names, "go.mod") {
		f.add("go", folder, false, f.isGoServer(folder))
	}
	for _, item := range languages {
		text, found := "", false
		for _, name := range names {
			if slices.ContainsFunc(item.files, func(glob string) bool { matched, err := path.Match(glob, name); return err == nil && matched }) {
				text += Read(f.root, path.Join(folder, name)) + "\n"
				found = true
			}
		}
		if found {
			f.add(item.name, folder, item.ui != nil && item.ui.MatchString(text), item.server != nil && item.server.MatchString(text))
		}
	}
}

type Package struct {
	Name         string                     `json:"name"`
	Private      bool                       `json:"private"`
	Scripts      map[string]string          `json:"scripts"`
	Dependencies map[string]json.RawMessage `json:"dependencies"`
	Development  map[string]json.RawMessage `json:"devDependencies"`
	Peers        map[string]json.RawMessage `json:"peerDependencies"`
}

func (f *finder) lookAtPackage(folder string) {
	var found Package
	if json.Unmarshal([]byte(Read(f.root, path.Join(folder, "package.json"))), &found) != nil {
		found = Package{}
	}
	uses := func(name string) bool {
		return found.Dependencies[name] != nil || found.Development[name] != nil || found.Peers[name] != nil
	}
	name := "javascript"
	if uses("typescript") || slices.Contains(f.folders[folder], "tsconfig.json") {
		name = "typescript"
	}
	f.parts.JSX = f.parts.JSX || slices.ContainsFunc(jsxPackages, uses)
	f.add(name, folder, slices.ContainsFunc(uiPackages, uses), slices.ContainsFunc(serverPackages, uses) || f.hasServerFiles(folder, uses))
}

func (f *finder) hasServerFiles(folder string, uses func(string) bool) bool {
	return slices.ContainsFunc(f.files, func(name string) bool {
		if !script.MatchString(name) || f.nearest(path.Dir(name), "package.json") != folder {
			return false
		}
		inside := strings.TrimPrefix(name, folder+"/")
		for framework, pattern := range serverFiles {
			if uses(framework) && pattern.MatchString(inside) && !staticFile.MatchString(inside) {
				return true
			}
		}
		usesRoutes := slices.ContainsFunc(routePackages, uses)
		return uses("next") && serverAction.MatchString(Read(f.root, name)) || usesRoutes && strings.HasPrefix(inside, "app/") && routeCode.MatchString(Read(f.root, name))
	})
}

func (f *finder) isGoServer(folder string) bool {
	if goServer.MatchString(Read(f.root, path.Join(folder, "go.mod"))) {
		return true
	}
	return slices.ContainsFunc(f.files, func(name string) bool {
		isSource := strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
		return isSource && f.nearest(path.Dir(name), "go.mod") == folder && goListener.MatchString(Read(f.root, name))
	})
}

func (f *finder) nearest(folder, manifest string) string {
	for !slices.Contains(f.folders[folder], manifest) && folder != "." {
		folder = path.Dir(folder)
	}
	return folder
}

func (f *finder) isWorkspace() bool {
	if slices.ContainsFunc(workspaceFiles, func(name string) bool { return slices.Contains(f.folders["."], name) }) {
		return true
	}
	var root map[string]json.RawMessage
	hasField := json.Unmarshal([]byte(Read(f.root, "package.json")), &root) == nil && root["workspaces"] != nil
	return hasField || strings.Contains(Read(f.root, "Cargo.toml"), "[workspace]")
}
