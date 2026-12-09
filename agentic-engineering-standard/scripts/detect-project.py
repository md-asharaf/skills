#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import re
import subprocess
import sys
from pathlib import Path

SKIP = {".git", "node_modules", "vendor", "dist", "build", "target", ".venv", "venv", ".next", ".turbo", "coverage", ".dart_tool", "Pods", ".skills"}
MAX_DEPTH = 3

FRONTEND_JS = {"react", "react-dom", "vue", "svelte", "@sveltejs/kit", "@angular/core", "next", "nuxt", "solid-js", "preact", "astro", "@remix-run/react", "expo", "react-native", "@builder.io/qwik", "lit"}
BACKEND_JS = {"@nestjs/core", "express", "fastify", "koa", "hono", "@hapi/hapi", "@adonisjs/core", "elysia", "@trpc/server", "@apollo/server"}
FRONTEND_RUST = re.compile(r"\b(yew|leptos|dioxus|tauri)\b")
BACKEND_PY = re.compile(r"\b(fastapi|flask|django|starlette|litestar|aiohttp|tornado|sanic|falcon|quart|bottle|grpcio|strawberry-graphql|ariadne)\b", re.IGNORECASE)
BACKEND_GO = re.compile(r"(gin-gonic/gin|labstack/echo|gofiber/fiber|go-chi/chi|gorilla/mux|google\.golang\.org/grpc|connectrpc\.com|\"net/http\")")
BACKEND_RUST = re.compile(r"\b(axum|actix-web|rocket|warp|poem|tide|salvo|tonic)\b")
BACKEND_JVM = re.compile(r"(spring-boot-starter-web|spring-boot-starter-webflux|io\.ktor|io\.quarkus|io\.micronaut|io\.javalin|jakarta\.servlet)")
BACKEND_DOTNET = re.compile(r"(Microsoft\.NET\.Sdk\.Web|Microsoft\.AspNetCore)")
BACKEND_PHP = re.compile(r"(laravel/framework|symfony/|slim/slim|laminas/)")
BACKEND_RUBY = re.compile(r"\b(rails|sinatra|hanami|grape|roda)\b")
BACKEND_DART = re.compile(r"\b(shelf|dart_frog|serverpod|conduit|aqueduct)\b")
FRONTEND_SWIFT = re.compile(r"\b(SwiftUI|UIKit|AppKit)\b")


def read_safe(path: Path) -> str:
    return path.read_text(encoding="utf-8", errors="ignore")


def classify(directory: Path) -> tuple[set[str], set[str]]:
    roles: set[str] = set()
    ecosystems: set[str] = set()
    package = directory / "package.json"
    if package.is_file():
        try:
            data = json.loads(read_safe(package))
        except json.JSONDecodeError:
            data = {}
        deps = {**data.get("dependencies", {}), **data.get("devDependencies", {}), **data.get("peerDependencies", {})}
        uses_ts = "typescript" in deps or (directory / "tsconfig.json").is_file()
        ecosystems.add("typescript" if uses_ts else "javascript")
        if FRONTEND_JS & deps.keys():
            roles.add("frontend")
        if BACKEND_JS & deps.keys():
            roles.add("backend")
    python_files = [directory / name for name in ("pyproject.toml", "requirements.txt", "setup.py", "Pipfile")]
    python_files.extend(directory.glob("requirements*.txt"))
    existing_py = [path for path in python_files if path.is_file()]
    if existing_py:
        ecosystems.add("python")
        if any(BACKEND_PY.search(read_safe(path)) for path in existing_py):
            roles.add("backend")
    go_mod = directory / "go.mod"
    if go_mod.is_file():
        ecosystems.add("go")
        go_text = read_safe(go_mod) + "\n" + "\n".join(read_safe(p) for p in list(directory.glob("*.go"))[:10])
        if BACKEND_GO.search(go_text):
            roles.add("backend")
    cargo = directory / "Cargo.toml"
    if cargo.is_file():
        cargo_text = read_safe(cargo)
        ecosystems.add("rust")
        if FRONTEND_RUST.search(cargo_text):
            roles.add("frontend")
        if BACKEND_RUST.search(cargo_text):
            roles.add("backend")
    pom = directory / "pom.xml"
    gradles = list(directory.glob("build.gradle*"))
    if pom.is_file() or gradles:
        jvm_text = (read_safe(pom) if pom.is_file() else "") + "\n" + "\n".join(read_safe(p) for p in gradles)
        ecosystems.add("jvm")
        if "com.android.application" in jvm_text:
            roles.add("frontend")
        if BACKEND_JVM.search(jvm_text):
            roles.add("backend")
    csprojs = list(directory.glob("*.csproj"))
    if csprojs or any(directory.glob("*.sln")):
        ecosystems.add("dotnet")
        if any(BACKEND_DOTNET.search(read_safe(p)) for p in csprojs):
            roles.add("backend")
    composer = directory / "composer.json"
    if composer.is_file():
        ecosystems.add("php")
        if BACKEND_PHP.search(read_safe(composer)):
            roles.add("backend")
    gemfile = directory / "Gemfile"
    if gemfile.is_file():
        ecosystems.add("ruby")
        if BACKEND_RUBY.search(read_safe(gemfile)):
            roles.add("backend")
    pubspec = directory / "pubspec.yaml"
    if pubspec.is_file():
        pubspec_text = read_safe(pubspec)
        ecosystems.add("dart")
        if "flutter:" in pubspec_text:
            roles.add("frontend")
        if BACKEND_DART.search(pubspec_text):
            roles.add("backend")
    swift_pkg = directory / "Package.swift"
    if any(directory.glob("*.xcodeproj")) or swift_pkg.is_file():
        ecosystems.add("swift")
        if any(directory.glob("*.xcodeproj")) or (swift_pkg.is_file() and FRONTEND_SWIFT.search(read_safe(swift_pkg))):
            roles.add("frontend")
    return roles, ecosystems


def is_workspace(root: Path) -> bool:
    if any((root / name).is_file() for name in ("pnpm-workspace.yaml", "turbo.json", "nx.json", "lerna.json", "go.work", "rush.json")):
        return True
    package = root / "package.json"
    if package.is_file():
        try:
            if "workspaces" in json.loads(read_safe(package)):
                return True
        except json.JSONDecodeError:
            pass
    cargo = root / "Cargo.toml"
    return cargo.is_file() and "[workspace]" in read_safe(cargo)


def ignored_names(root: Path, current: Path, dirs: list[str]) -> set[str]:
    if not dirs or not (root / ".git").exists():
        return set()
    rel = Path(current).relative_to(root)
    candidates = [str(rel / name) if str(rel) != "." else name for name in dirs]
    result = subprocess.run(
        ["git", "-C", str(root), "check-ignore", "--stdin"],
        input="\n".join(candidates) + "\n",
        capture_output=True,
        text=True,
    )
    if result.returncode not in (0, 1):
        return set()
    ignored = set()
    for line in result.stdout.splitlines():
        name = Path(line.strip()).name
        if name:
            ignored.add(name)
    return ignored


def main() -> int:
    root = Path(sys.argv[1] if len(sys.argv) > 1 else ".").resolve()
    parts = []
    ecosystems: set[str] = set()
    for current, dirs, _files in os.walk(root):
        depth = len(Path(current).relative_to(root).parts)
        if depth < MAX_DEPTH:
            candidates = [d for d in dirs if d not in SKIP and not d.startswith(".")]
            ignored = ignored_names(root, Path(current), candidates)
            dirs[:] = [d for d in candidates if d not in ignored]
        else:
            dirs[:] = []
        roles, found = classify(Path(current))
        ecosystems |= found
        if roles:
            parts.append({"dir": str(Path(current).relative_to(root)) or ".", "roles": sorted(roles)})
    print(json.dumps({"workspace": is_workspace(root), "ecosystems": sorted(ecosystems), "parts": parts}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
