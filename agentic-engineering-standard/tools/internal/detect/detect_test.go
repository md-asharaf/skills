package detect

import (
	"slices"
	"strings"
	"testing"

	"agent-standards/internal/testing/hooktest"
)

func describe(parts Parts) string {
	return strings.Join(parts.Languages, ",") + " | " + strings.Join(parts.Servers, ",") + " | " + strings.Join(parts.UIs, ",")
}

func TestFind(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"go server in a subfolder", map[string]string{"go.mod": "module a\n", "cmd/api/main.go": "package main\nfunc main() { http.ListenAndServe(\":1\", nil) }\n"}, "go | . | "},
		{"go program that only calls others", map[string]string{"go.mod": "module a\n", "main.go": "package main\nimport \"net/http\"\nfunc main() { http.Get(\"x\") }\n"}, "go |  | "},
		{"go server only in a test", map[string]string{"go.mod": "module a\n", "a_test.go": "package a\nvar s = http.Server{}\n"}, "go |  | "},
		{"go server in a nested module", map[string]string{"go.mod": "module a\n", "apps/api/go.mod": "module b\n", "apps/api/cmd/main.go": "package main\nvar s = http.NewServeMux()\n"}, "go | apps/api | "},
		{"go framework", map[string]string{"go.mod": "module a\nrequire github.com/gin-gonic/gin v1\n"}, "go | . | "},
		{"rust ui", map[string]string{"Cargo.toml": "[dependencies]\nyew = \"1\"\n"}, "rust |  | ."},
		{"android", map[string]string{"build.gradle.kts": "id(\"com.android.application\")"}, "jvm |  | ."},
		{"jvm server", map[string]string{"build.gradle": "'io.ktor:ktor-server-core'"}, "jvm | . | "},
		{"dotnet", map[string]string{"Example.sln": "", "Api.csproj": "<Project Sdk=\"Microsoft.NET.Sdk.Web\" />"}, "dotnet | . | "},
		{"dart server", map[string]string{"pubspec.yaml": "dependencies:\n  shelf: ^1\n"}, "dart | . | "},
		{"flutter", map[string]string{"pubspec.yaml": "dependencies:\n  flutter:\n"}, "dart |  | ."},
		{"python server", map[string]string{"requirements-dev.txt": "FastAPI\n"}, "python | . | "},
		{"python tool", map[string]string{"pyproject.toml": "dependencies = ['click']\n"}, "python |  | "},
		{"php", map[string]string{"composer.json": `{"require":{"laravel/framework":"1"}}`}, "php | . | "},
		{"ruby", map[string]string{"Gemfile": "gem 'rails'\n"}, "ruby | . | "},
		{"xcode", map[string]string{"App.xcodeproj/project.pbxproj": "x"}, "swift |  | ."},
		{"library", map[string]string{"package.json": `{"dependencies":{"zod":"1","typescript":"1"}}`}, "typescript |  | "},
		{"broken package file", map[string]string{"package.json": `{`}, "javascript |  | "},
		{"two apps", map[string]string{"apps/api/package.json": `{"dependencies":{"express":"1"}}`, "apps/web/package.json": `{"dependencies":{"next":"1"}}`}, "javascript | apps/api | apps/web"},
		{"ignored folder", map[string]string{"go.mod": "module a\n", ".gitignore": "old/\n", "old/package.json": `{"dependencies":{"next":"1"}}`}, "go |  | "},
		{"the copied rule check", map[string]string{"run.sh": "x\n", "scripts/checks/rules/go.mod": "module rules\n"}, " |  | "},
	}
	for _, item := range cases {
		if got := describe(Find(hooktest.Repo(t, item.files))); got != item.want {
			t.Errorf("%s: want %q, got %q", item.name, item.want, got)
		}
	}
	for _, name := range slices.Concat(uiPackages, serverPackages) {
		got := Find(hooktest.Repo(t, map[string]string{"package.json": `{"dependencies":{"` + name + `":"1"}}`}))
		if len(got.UIs)+len(got.Servers) != 1 || (len(got.UIs) == 1) != slices.Contains(uiPackages, name) {
			t.Errorf("%s: %q", name, describe(got))
		}
	}
}

func TestFolderWithoutGit(t *testing.T) {
	root := t.TempDir()
	hooktest.Put(t, root, "main.py", "x = 1\n")
	hooktest.Put(t, root, "node_modules/a/package.json", `{"dependencies":{"next":"1"}}`)
	if got := Files(root); !slices.Equal(got, []string{"main.py"}) {
		t.Errorf("%q", got)
	}
}

func TestSides(t *testing.T) {
	repo := Parts{Servers: []string{"."}, UIs: []string{"web/customer"}}
	apps := Parts{Servers: []string{"apps/api", "apps/starter"}, UIs: []string{"apps/starter", "apps/web"}}
	cases := []struct {
		parts Parts
		name  string
		want  string
	}{
		{repo, "internal/infrastructure/postgres/campaign_store.go", "server"},
		{repo, "tests/unit/campaign_test.go", "server"},
		{repo, "web/customer/src/services/api.ts", "ui"},
		{repo, "web/shared/button.tsx", "ui"},
		{repo, "web/customer/api/client.ts", "ui"},
		{repo, "web/customer/migrations/1.ts", "server"},
		{repo, "scripts/gates.sh", ""},
		{repo, "docs/openapi.yaml", ""},
		{apps, "apps/api/src/modules/features/clone.ts", "server"},
		{apps, "apps/web/lib/api/client.ts", "ui"},
		{apps, "apps/starter/lib/orders.ts", "server ui"},
		{apps, "apps/starter/app/page.tsx", "ui"},
		{apps, "packages/knowledge/src/index.ts", ""},
		{apps, "packages/database/migrations/1.sql", "server"},
		{apps, "apps/apis/index.ts", ""},
		{Parts{UIs: []string{"."}}, "supabase/migrations/2.sql", "server"},
		{Parts{UIs: []string{"."}}, "src/services/orders.ts", "ui"},
		{Parts{UIs: []string{"."}}, "api/orders.ts", "server"},
		{apps, "apps/web/server/orders.ts", "server"},
		{apps, "apps/web/db/migrations/2.ts", "server"},
		{Parts{}, "src/services/orders.ts", "server"},
		{Parts{}, "src/components/orders.ts", "ui"},
		{Parts{}, "src/orders.ts", ""},
	}
	for _, item := range cases {
		var got []string
		isServer, isUI := item.parts.Sides(item.name)
		if isServer {
			got = append(got, "server")
		}
		if isUI {
			got = append(got, "ui")
		}
		if strings.Join(got, " ") != item.want {
			t.Errorf("%s: want %q, got %q", item.name, item.want, got)
		}
	}
}
