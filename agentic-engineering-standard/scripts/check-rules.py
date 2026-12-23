#!/usr/bin/env python3
from __future__ import annotations

import argparse, ast, fnmatch, hashlib, os, re, subprocess, sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.dont_write_bytecode = True
from rule_exceptions import allowed, drop_known, read_allowlist, project_exceptions, record_known

SLASH = {".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".go", ".rs", ".java", ".kt", ".kts", ".scala", ".cs", ".dart", ".swift", ".c", ".h", ".cc", ".cpp", ".hpp", ".php"}
HASH = {".py", ".rb", ".sh", ".bash", ".zsh", ".ex", ".exs", ".php"}
DASH = {".sql"}
BLOCK = SLASH | {".css", ".scss", ".less", ".sql"}
MARKUP = {".vue", ".svelte", ".html", ".astro"}
TYPESCRIPT = {".ts", ".tsx", ".vue", ".svelte", ".astro"}
BRACE_LANGS = {".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".go", ".rs", ".java", ".kt", ".kts", ".scala", ".cs", ".dart", ".swift", ".php", ".c", ".cc", ".cpp"}
SOURCE = SLASH | HASH | DASH | BLOCK | MARKUP
SKIP_DIRS = {"node_modules", "dist", "build", ".next", "vendor", "target", ".venv", "venv", "__pycache__", "coverage", ".turbo", ".git", ".skills"}
ALLOWED_COMMENTS = [re.compile(p) for p in (
    r"^#!", r"^///\s*<reference", r"^//go:", r"^//\s*Code generated\b", r"^#\s*-\*-.*coding",
    r"^/\*!?\s*@vite-ignore\s*\*/$", r"^--> statement-breakpoint$", r"^(?://|/\*!?|#)\s*SPDX-License-Identifier:",
    r"^/\*[*!]?\s*[@#](?:__PURE__|__NO_SIDE_EFFECTS__)", r"^/\*[*!]?\s*@(?:jsxImportSource|vitest-environment)\b[^\n]*\*/$", r"^/\*\s*webpackChunkName:", r"^//\s*@vitest-environment\b",
)]
SCRIPT_SUFFIXES = {".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".astro"}
REGEX_BEFORE = set("(,=:[!&|?{};+-*%~^")
REGEX_KEYWORD_TAIL = re.compile(r"(?:^|[^\w$])(?:return|typeof|case|in|of|delete|void|throw|yield|await)$")
SUPPRESSIONS = re.compile(
    r"eslint-disable|@ts-ignore|@ts-expect-error|@ts-nocheck|biome-ignore|\bnoqa\b|type:\s*ignore|pragma:\s*no cover|//\s*nolint|@SuppressWarnings|@(?:file:)?Suppress\(|#!?\[expect\(|#\[allow\(|#!\[allow\(|@phpstan-ignore|@psalm-suppress|#pragma warning disable|\[SuppressMessage|//\s*ignore(_for_file)?:|istanbul ignore|c8 ignore|prettier-ignore|rubocop:disable|deno-lint-ignore"
)
TS_TYPE_BYPASS = re.compile(
    r"\bas\s+unknown\s+as\b|\bas\s+any\b|:\s*any\b|<any(?:\[\])?>|Promise<any>|Record<[^,>]+,\s*any>|\bany\[\]|(?:^|[|,(\s])&\s*any\b|\|\s*any\b|\bas\s+(?:never|Function|Object)\b|\bas\s+\{\}(?=\s*[;,)|&.\n]|$)"
)
TS_COLON_BYPASS = re.compile(r":\s*(?:(Function|Object)\b(?!\s*[.(])|\{\}\s*(?=[=;,)|&\n]|$))")
TS_TOK = re.compile(
    r"\binterface\s+[^{=;]*|\btype\s+[A-Za-z_$]\w*(?:<[^;=]*>)?\s*=|\bclass\s+[^{=;]*|\b(?:case|default|extends|implements|satisfies|as|return|yield|throw|await)\b|=>|[!=<>]=+|\?\.|[?:(){};,=|&]"
)
PY_TYPE_BYPASS = re.compile(r"\b(?:typing\.)?cast\s*\(|(?::\s*|->\s*|\[\s*|,\s*)(?:typing\.)?Any\b")
GO_TYPE_BYPASS = re.compile(r"\binterface\s*\{\s*\}|(?::\s*|map\[[^\]]+\]|\[\]|\bvar\s+\w+\s+)any\b")
GO_TYPE_PARAMS = re.compile(r"\[(?:[^\[\]]|\[[^\[\]]*\])*\]")
GO_ANY_DECLARATION = re.compile(r"(?:\b[a-z_]|[(,]\s*[A-Z])\w*\s+any\s*[,)]|\btype\s+\w+\s+(?:=\s*)?any\b|\)\s*\(?any\b|^\s*\w+\s+any\s*(?:\"|$)")
RUST_TYPE_BYPASS = re.compile(r"\bunsafe\s*\{|\bunsafe\s+fn\b|\b(?:std::mem::|mem::)?transmute\b")
DYNAMIC_TYPE_BYPASS = re.compile(r"(?<![.\w])dynamic(?:\s+[A-Za-z_]\w*|\s*[,>)])")
DOCS_ROOT = {"README.md", "BACKLOG.md", "AUDIT_BACKLOG.md", "DECISIONS.md", "designs", "reports", "archive"}
AUDIT_TYPES = {"FIX", "VERIFY", "DECIDE", "WATCH"}
TASK_SECTIONS = ["## 1. Goal", "## 2. Active Task", "## 3. Queued Tasks", "## 4. Waiting on User / Blockers"]
AGENT_FILE_NAMES = {"AGENTS.md", "CLAUDE.md", "GEMINI.md"}
AT_INCLUDE = re.compile(r"^\s*@(?:(?:\[[^\]]*\]\(([^)]+)\))|(\S+))\s*$")
LARGE_INLINE_TARGET = re.compile(r"(?:^|/)[^/\s]+/SKILL\.md$")
GEMINI_MAX_BYTES, CODEX_MAX_BYTES, CLAUDE_MAX_BYTES, ANTIGRAVITY_MAX_TOKENS = 24000, 32768, 40000, 18000
TOKEN_PIECES = re.compile(r"[A-Z]?[a-z]+|[A-Z]+(?=[A-Z][a-z]|\b)|[0-9]+|[^\w\s]")
RUST_CHAR_LITERAL = re.compile(r"^'(?:[^'\\\n]|\\(?:x[0-9a-fA-F]{2}|u\{[0-9a-fA-F]+\}|.))'")
RUST_RAW_STRING = re.compile(r'^b?r(#*)"')
PHP_HEX_COLOR = re.compile(r"^#[0-9a-fA-F]{3,8}(?=[;\s'\"})])")
SFC_TS_SCRIPT = re.compile(r"<script\b[^>]*\blang\s*=\s*['\"]ts(?:x)?['\"][^>]*>(.*?)</script>", re.DOTALL | re.IGNORECASE)
SFC_ANY_SCRIPT = re.compile(r"<script\b[^>]*>(.*?)</script>", re.DOTALL | re.IGNORECASE)
SHELL = {".sh", ".bash", ".zsh"}
HEREDOC = re.compile(r"<<-?\s*(['\"]?)([A-Za-z_]\w*)\1")
CONTROL_OPEN = re.compile(r"\b(?:if|for|while|switch|try|catch|match|select)\b")
CONTROL_KEYWORDS = {"if", "else", "for", "while", "switch", "catch", "with", "synchronized", "lock", "using", "return", "new", "match", "select", "typeof", "sizeof"}
FN_MODIFIERS = {"export", "default", "public", "private", "protected", "internal", "static", "async", "override", "virtual", "final", "suspend", "inline", "pub", "function", "fn", "func", "fun"}
DECL_NON_FN = re.compile(r"\b(?:class|interface|enum|struct|trait|impl|namespace)\b")
KOTLIN_TYPE_BYPASS = re.compile(r"[\w)\]\"}>]!!(?!=)")
OTHER_BYPASS = {".py": PY_TYPE_BYPASS, ".go": GO_TYPE_BYPASS, ".rs": RUST_TYPE_BYPASS, ".kt": KOTLIN_TYPE_BYPASS, ".kts": KOTLIN_TYPE_BYPASS, ".cs": DYNAMIC_TYPE_BYPASS, ".dart": DYNAMIC_TYPE_BYPASS}
SKIPPED_OR_NOOP_TEST = re.compile(
    r"\b(?:it|test|describe)\.(?:skip|only)\b|\b(?:xit|xdescribe|fit|fdescribe)\s*\(|@(?:unittest\.skip|pytest\.mark\.skip)\b|\bt\.Skip\s*\(|#\[ignore\]|\bassert\s+True\b|self\.assertTrue\(\s*True\s*\)|expect\(\s*(?:true|1)\s*\)\.toBe\(\s*(?:true|1)\s*\)"
)
TS_NEXT_BRACE = {"=>": "B", "=": "E", "extends": "T", "implements": "T", "as": "T", "satisfies": "T", "return": "E", "yield": "E", "throw": "E", "await": "E"}
TEST_IN_SOURCE = re.compile(r"^(?!(?:.*/)?tests?/.*src/)(?:.*/)?src/(?:.*/)?(?:__tests__/.*|[^/]+[._](?:test|spec)\.[^/]+)$")
ADJACENT_TEST_SUFFIXES, TEST_BLOCK = {".go", ".rs", ".java", ".kt", ".kts", ".scala"}, re.compile(r"(?<!\.)\b(?:it|test|describe|testWidgets)\s*[.(]|^\s*(?:it|describe|context|feature)\s+(?:[:'\"A-Z].*\b)?do\b|\bRSpec\.|\b(?:def|function)\s+test", re.MULTILINE)
TEST_PY_ASSERT_RE = re.compile(r"assert|raises|fail|expect", re.IGNORECASE)
HAS_TEST_DEF_RE = re.compile(r"(?<!\.)\b(?:it|test)\s*\(|#\[test\]|\bfunc\s+Test\w*\s*\(")
TEST_CALL_ASSERT_RE = re.compile(r"\b(?:expect|expectTypeOf|assert\w*|should|rejects|resolves|toThrow|panic)\b|\brequire\.\w+|\bt\.(?:Error|Fatal|Fail|FailNow|Errorf|Fatalf)\b", re.IGNORECASE)


def starts_regex(before: str) -> bool:
    stripped = before.rstrip()
    return (stripped[-1:] in REGEX_BEFORE and not stripped.endswith(("++", "--"))) or bool(REGEX_KEYWORD_TAIL.search(stripped))


def scan_quoted(text: str, i: int, suffix: str) -> int:
    char, j, size = text[i], i + 1, len(text)
    while j < size and text[j] != char and not (text[j] == "\n" and char != "`" and suffix not in SHELL):
        if suffix == ".go" and char == "`":
            j += 1
        else:
            j += 2 if text[j] == "\\" and not (suffix in SHELL and char == "'") else 1
    return min(j + 1, size)


def scan_regex(text: str, i: int) -> int:
    size = len(text)
    j, in_class = i + 1, False
    while j < size and text[j] != "\n" and (in_class or text[j] != "/"):
        in_class = (in_class or text[j] == "[") and text[j] != "]"
        j += 2 if text[j] == "\\" else 1
    return min(j + 1, size)


def is_hash_comment(text: str, i: int, suffix: str, php_tagged: bool) -> bool:
    if suffix not in HASH or text[i] != "#" or (suffix == ".php" and PHP_HEX_COLOR.match(text[i:])):
        return False
    if (php_tagged and text.rfind("<?", 0, i) <= text.rfind("?>", 0, i)) or text.startswith("#[", i) or (suffix in SHELL and text[i - 1 : i] == "$"):
        return False
    return i == 0 or text[i - 1] in " \t\n;("


def split_code(text: str, suffix: str) -> list[tuple[int, str, str]]:
    pieces: list[tuple[int, str, str]] = []
    code: list[str] = []
    line, i, size = 1, 0, len(text)
    slash = suffix in SLASH or suffix in MARKUP
    blocks = suffix in BLOCK or suffix in MARKUP
    quotes = "\"'" if suffix in HASH | DASH else "\"'`"
    heredoc: str | None = None
    php_tagged = suffix == ".php" and "<?" in text

    def flush() -> None:
        if "".join(code).strip():
            pieces.append((line, "code", "".join(code)))
        code.clear()

    def skip_to(end: int, kind: str | None) -> None:
        nonlocal i, line
        if kind:
            pieces.append((line, kind, text[i:end]))
        else:
            code.append("\"\"")
        line += text.count("\n", i, end)
        i = end

    while i < size:
        char = text[i]
        if char == "\n":
            flush()
            line += 1
            i += 1
            if heredoc:
                stop = re.compile(rf"^\t*{re.escape(heredoc)}$", re.MULTILINE).search(text, i)
                end = size if stop is None else stop.end()
                line += text.count("\n", i, end)
                i = end
                heredoc = None
            continue
        if suffix == ".rs" and (raw_m := RUST_RAW_STRING.match(text[i:])):
            closing = f'"{raw_m.group(1)}'
            end = text.find(closing, i + raw_m.end())
            skip_to(size if end < 0 else end + len(closing), None)
        elif suffix == ".rs" and char == "'" and (char_m := RUST_CHAR_LITERAL.match(text[i:])):
            skip_to(i + char_m.end(), None)
        elif suffix == ".py" and text.startswith(('"""', "'''"), i):
            end = text.find(text[i : i + 3], i + 3)
            skip_to(size if end < 0 else end + 3, None)
        elif char in quotes and not (suffix in SHELL and text[i - 1 : i] == "\\"):
            skip_to(scan_quoted(text, i, suffix), None)
        elif suffix in SHELL and (i == 0 or text[i - 1] not in "<(") and not re.search(r"\(\([^)]*$", "".join(code)) and (match := HEREDOC.match(text, i)):
            heredoc = match.group(2)
            code.append(match.group(0))
            i = match.end()
        elif suffix in SCRIPT_SUFFIXES and char == "/" and text[i + 1 : i + 2] not in ("/", "*") and starts_regex("".join(code)):
            skip_to(scan_regex(text, i), None)
        elif blocks and text.startswith("/*", i):
            end = text.find("*/", i + 2)
            skip_to(size if end < 0 else end + 2, "comment")
        elif (suffix in MARKUP or php_tagged) and text.startswith("<!--", i):
            end = text.find("-->", i + 4)
            skip_to(size if end < 0 else end + 3, "comment")
        elif (slash and text.startswith("//", i) and text[i - 1 : i] != ":") or is_hash_comment(text, i, suffix, php_tagged) or (suffix in DASH and text.startswith("--", i)):
            end = text.find("\n", i)
            skip_to(size if end < 0 else end, "comment")
        else:
            code.append(char)
            i += 1
    flush()
    return pieces


def tracked_files(root: Path, staged: bool, include_untracked: bool = False) -> list[Path]:
    if staged:
        res = subprocess.run(["git", "diff", "--cached", "--name-only", "--diff-filter=ACMR"], cwd=root, capture_output=True, text=True)
        return [root / n for n in res.stdout.splitlines() if n and not set(Path(n).parts) & SKIP_DIRS] if res.returncode == 0 else []
    res = subprocess.run(["git", "ls-files"], cwd=root, capture_output=True, text=True)
    if res.returncode == 0:
        names = list(res.stdout.splitlines())
        if include_untracked:
            untracked = subprocess.run(["git", "ls-files", "--others", "--exclude-standard"], cwd=root, capture_output=True, text=True)
            if untracked.returncode == 0:
                names.extend(untracked.stdout.splitlines())
        return [root / n for n in dict.fromkeys(names) if n and not set(Path(n).parts) & SKIP_DIRS]
    return [Path(c) / f for c, dirs, files in os.walk(root) if not dirs.__setitem__(slice(None), [d for d in dirs if d not in SKIP_DIRS]) for f in files]


def resolve_explicit_files(root: Path, raw_files: list[str]) -> list[Path]:
    resolved_root = root.resolve()
    files: list[Path] = []
    seen: set[Path] = set()
    for raw in raw_files:
        p = Path(raw)
        target = p.resolve() if p.is_absolute() else (resolved_root / raw).resolve()
        if target in seen or not target.is_file() or not target.is_relative_to(resolved_root):
            continue
        if not (set(target.relative_to(resolved_root).parts) & SKIP_DIRS):
            seen.add(target)
            files.append(target)
    return files


def read_staged_blob(root: Path, relative: str) -> str | None:
    res = subprocess.run(["git", "show", f":{relative}"], cwd=root, capture_output=True)
    return res.stdout.decode("utf-8", errors="replace") if res.returncode == 0 else None


def ts_script_chunks(suffix: str, text: str) -> list[tuple[int, str]]:
    if suffix in (".ts", ".tsx"):
        return [(0, text)]
    chunks = [(text.count("\n", 0, m.start(1)), m.group(1)) for m in SFC_TS_SCRIPT.finditer(text)]
    if not chunks and suffix == ".astro":
        chunks = [(text.count("\n", 0, m.start(1)), m.group(1)) for m in SFC_ANY_SCRIPT.finditer(text)]
    return chunks


def step_ts_tok(piece: str, tok_m: re.Match[str], stack: list[str], q_counts: list[int], state: list[str]) -> bool:
    tok, top = tok_m.group(0), (stack[-1] if stack else "")
    next_brace, in_case, hit = state[0], state[1], False
    if tok in TS_NEXT_BRACE:
        next_brace = TS_NEXT_BRACE[tok]
    elif tok.startswith(("interface", "type")) and re.match(r"(?:interface|type)\s", tok):
        next_brace = "I" if tok.startswith("interface") else "T"
    elif tok.startswith("class"):
        next_brace = "C"
    elif tok == "?" and not piece[tok_m.end() :].lstrip().startswith(":"):
        q_counts[-1], next_brace = q_counts[-1] + 1, "E"
    elif tok == ":":
        is_ternary = (state[2] and tok_m.start() == piece.find(":") and top not in ("T", "C")) or (q_counts[-1] > 0 and top != "T")
        q_counts[-1] -= 1 if (q_counts[-1] > 0 and top != "T") else 0
        hit = not is_ternary and top != "E" and bool(TS_COLON_BYPASS.match(piece, tok_m.start()))
        next_brace, in_case = ("E" if (is_ternary or top == "E") else ("B" if in_case else "T")), ""
    elif tok in ("(", "{"):
        pre = piece[: tok_m.start()].rstrip()
        prev_ch = pre[-1] if pre else state[3]
        nb = "T" if next_brace == "I" else ("B" if next_brace == "T" and prev_ch not in (":", "=", "<", ",", "|", "&") else next_brace)
        stack.append("(" if tok == "(" else (top if top in ("T", "E") else (nb or ("E" if top == "(" else "B"))))
        q_counts.append(0)
        next_brace = "E" if tok == "(" else ""
    elif tok in (")", "}"):
        if stack:
            stack.pop()
            q_counts.pop()
        next_brace = "B" if tok == ")" else ""
    elif tok == ";":
        q_counts[-1], next_brace, in_case = 0, "", ""
    elif tok in ("case", "default"):
        in_case = "1"
    elif tok == "," and next_brace != "T":
        next_brace = "E"
    elif tok in ("|", "&") and top != "E" and next_brace != "E":
        next_brace = "T"
    state[0], state[1] = next_brace, in_case
    return hit


def check_ts_bypasses(relative: str, suffix: str, text: str, is_test: bool) -> list[str]:
    problems: list[str] = []
    for offset, script_body in ts_script_chunks(suffix, text):
        stack, q_counts, state = [], [0], ["", "", "", ""]
        for line, kind, piece in split_code(script_body, ".ts"):
            if kind != "code":
                continue
            hit = bool((m := TS_TYPE_BYPASS.search(piece)) and not (is_test and "never" in m.group(0)))
            state[2] = "1" if piece.lstrip().startswith(":") else ""
            for tok_m in TS_TOK.finditer(piece):
                hit = step_ts_tok(piece, tok_m, stack, q_counts, state) or hit
            if stripped_piece := piece.rstrip():
                state[3] = stripped_piece[-1]
            if hit:
                problems.append(f"{relative}:{offset + line} type-bypass: {piece.strip()[:80]}")
    return problems


def has_type_bypass(suffix: str, piece: str) -> bool:
    return bool((pattern := OTHER_BYPASS.get(suffix)) and pattern.search(piece)) or (suffix == ".go" and bool(GO_ANY_DECLARATION.search(GO_TYPE_PARAMS.sub("", piece))))


def check_file_pieces(relative: str, suffix: str, text: str, is_test: bool, allow: list[str]) -> list[str]:
    problems: list[str] = []
    for line, kind, piece in split_code(text, suffix):
        stripped = piece.strip()
        if kind == "comment":
            if SUPPRESSIONS.search(stripped):
                rule = "suppression"
            elif any(p.search(stripped) for p in ALLOWED_COMMENTS) or (line == 1 and stripped.startswith("#!")):
                continue
            else:
                rule = "comment"
            if not allowed(relative, rule, allow):
                problems.append(f"{relative}:{line} {rule}: {stripped.splitlines()[0][:80]}")
        elif SUPPRESSIONS.search(piece) and not allowed(relative, "suppression", allow):
            problems.append(f"{relative}:{line} suppression: {stripped[:80]}")
        elif suffix not in TYPESCRIPT and not is_test and has_type_bypass(suffix, piece) and not allowed(relative, "type-bypass", allow):
            problems.append(f"{relative}:{line} type-bypass: {stripped[:80]}")
    if suffix in TYPESCRIPT and not allowed(relative, "type-bypass", allow):
        problems.extend(check_ts_bypasses(relative, suffix, text, is_test))
    return problems


def python_nesting_depth(node: ast.AST, depth: int = 0, is_elif: bool = False) -> int:
    inc = 1 if isinstance(node, (ast.If, ast.For, ast.AsyncFor, ast.While, ast.With, ast.AsyncWith, ast.Try)) and not is_elif else 0
    current = depth + inc
    best = current
    for child in ast.iter_child_nodes(node):
        child_elif = isinstance(node, ast.If) and len(node.orelse) == 1 and child is node.orelse[0] and isinstance(child, ast.If) and child.col_offset == node.col_offset
        best = max(best, python_nesting_depth(child, current, child_elif))
    return best


def check_python_quality(relative: str, text: str, allow: list[str], limits: tuple[int, int, int]) -> list[str]:
    max_fn_lines, max_nesting, max_params = limits
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return []
    problems: list[str] = []
    for node in ast.walk(tree):
        if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            continue
        span = (node.end_lineno or node.lineno) - node.lineno + 1
        if max_fn_lines > 0 and span > max_fn_lines and not allowed(relative, "fn-length", allow):
            problems.append(f"{relative}:{node.lineno} fn-length: {node.name} is {span} lines (limit {max_fn_lines})")
        depth = python_nesting_depth(node)
        if max_nesting > 0 and depth > max_nesting and not allowed(relative, "nesting", allow):
            problems.append(f"{relative}:{node.lineno} nesting: {node.name} nesting depth {depth} exceeds {max_nesting}")
        positional = list(node.args.posonlyargs) + list(node.args.args)
        if positional and positional[0].arg in ("self", "cls"):
            positional = positional[1:]
        param_count = len(positional) + len(node.args.kwonlyargs)
        if max_params > 0 and param_count > max_params and not allowed(relative, "params", allow):
            problems.append(f"{relative}:{node.lineno} params: {node.name} takes {param_count} params (limit {max_params})")
    return problems


def count_params(params_text: str) -> int:
    cleaned = params_text.strip().rstrip(",").strip()
    if not cleaned:
        return 0
    count, depths = 1, [0, 0, 0, 0]
    pairs = {"(": (0, 1), ")": (0, -1), "<": (1, 1), ">": (1, -1), "[": (2, 1), "]": (2, -1), "{": (3, 1), "}": (3, -1)}
    for idx, ch in enumerate(cleaned):
        if ch == ">" and idx > 0 and cleaned[idx - 1] == "=":
            continue
        if ch in pairs:
            d_idx, delta = pairs[ch]
            depths[d_idx] = max(0, depths[d_idx] + delta)
        elif ch == "," and not any(depths):
            count += 1
    return count


def find_body_brace(line_code: str) -> int:
    arrow_idx, paren, last_open = line_code.find("=>"), 0, -1
    for idx, ch in enumerate(line_code):
        if ch == "(":
            paren += 1
        elif ch == ")" and paren > 0:
            paren -= 1
        elif paren == 0:
            if ch == "{":
                if arrow_idx >= 0 and idx > arrow_idx:
                    return idx
                last_open = idx
            elif ch == "}" and last_open >= 0:
                last_open = -1
    return last_open


def strip_leading_decorators(text: str) -> str:
    idx, size = 0, len(text)
    while idx < size:
        while idx < size and text[idx].isspace():
            idx += 1
        if text.startswith("#[", idx):
            open_ch, close_ch, idx = "[", "]", idx + 2
        elif match := re.match(r"@[A-Za-z_$\w.]*", text[idx:]):
            idx += match.end()
            while idx < size and text[idx].isspace():
                idx += 1
            if idx >= size or text[idx] != "(":
                continue
            open_ch, close_ch, idx = "(", ")", idx + 1
        else:
            break
        depth = 1
        while idx < size and depth > 0:
            depth += 1 if text[idx] == open_ch else (-1 if text[idx] == close_ch else 0)
            idx += 1
    return text[idx:]


def match_brace_fn(line_code: str) -> tuple[str, int] | None:
    stripped = strip_leading_decorators(line_code)
    brace_idx = find_body_brace(stripped)
    if brace_idx <= 0:
        return None
    header = stripped[:brace_idx].strip()
    if "=>" in header:
        left = header.split("=>", 1)[0].strip()
        if left.endswith(")") and "(" in left:
            return "arrow", count_params(left[left.rfind("(") + 1 : -1])
        return "arrow", 1 if re.search(r"\b[A-Za-z_$]\w*$", left) else 0
    open_idx = header.find("(")
    if open_idx <= 0 or "=" in header[:open_idx] or DECL_NON_FN.search(header[:open_idx]):
        return None
    if header.lstrip().startswith("func ") and ")" in header[open_idx:]:
        next_open = header.find("(", header.find(")", open_idx))
        open_idx = next_open if next_open > 0 else open_idx
    close_idx = header.rfind(")")
    if close_idx <= open_idx:
        return None
    tokens = [t for t in re.findall(r"[A-Za-z_$]\w*", header[:open_idx]) if t not in FN_MODIFIERS]
    if not tokens or tokens[-1] in CONTROL_KEYWORDS:
        return None
    return tokens[-1], count_params(header[open_idx + 1 : close_idx])


def apply_brace_step(ch: str, state: dict[str, int], control_stack: list[bool], is_control_line: bool) -> tuple[bool, bool]:
    if ch == "{":
        state["brace_depth"] += 1
        opened_control = state["fn_start"] > 0 and is_control_line and state["brace_depth"] > state["fn_brace_base"] + 1
        control_stack.append(opened_control)
        if state["fn_start"] > 0:
            state["peak_control"] = max(state["peak_control"], sum(1 for flag in control_stack if flag))
        return False, False
    if ch == "}" and state["brace_depth"] > 0:
        state["brace_depth"] -= 1
        if control_stack:
            control_stack.pop()
        closed_fn = state["fn_start"] > 0 and state["brace_depth"] <= state["fn_brace_base"]
        return is_control_line, closed_fn
    return is_control_line, False


def check_brace_quality(relative: str, suffix: str, text: str, allow: list[str], limits: tuple[int, int, int]) -> list[str]:
    max_fn_lines, max_nesting, max_params = limits
    code_by_line: dict[int, str] = {}
    for line_no, kind, piece in split_code(text, suffix):
        if kind == "code":
            code_by_line[line_no] = f"{code_by_line.get(line_no, '')} {piece}".strip()
    problems, state, fn_name = [], {"fn_start": 0, "fn_brace_base": 0, "peak_control": 0, "brace_depth": 0}, ""
    control_stack, sig_lines, sig_paren = [], [], 0
    for line_no in sorted(code_by_line):
        code_line = code_by_line[line_no]
        if state["fn_start"] == 0:
            sig_lines = (sig_lines + [(line_no, code_line)])[-16:]
            for ch in code_line:
                sig_paren = max(0, sig_paren + (1 if ch == "(" else (-1 if ch == ")" else 0)))
            if "{" in code_line and sig_paren == 0 and (sig := match_brace_fn(" ".join(s for _, s in sig_lines))):
                fn_name, pcount = sig
                state["fn_start"], state["fn_brace_base"], state["peak_control"] = sig_lines[0][0], state["brace_depth"], 0
                if max_params > 0 and pcount > max_params and not allowed(relative, "params", allow):
                    problems.append(f"{relative}:{sig_lines[0][0]} params: {fn_name} takes {pcount} params (limit {max_params})")
                sig_lines.clear()
            elif sig_paren == 0 and ("{" in code_line or "}" in code_line or ";" in code_line or not code_line.rstrip().endswith((",", "(", ")", "=>", "->", ":", "<", "&", "|")) or not strip_leading_decorators(" ".join(s for _, s in sig_lines)).strip()):
                sig_lines.clear()
        is_control_line = bool(CONTROL_OPEN.search(code_line))
        for ch in code_line:
            is_control_line, closed_fn = apply_brace_step(ch, state, control_stack, is_control_line)
            if not closed_fn:
                continue
            span = line_no - state["fn_start"] + 1
            if max_fn_lines > 0 and span > max_fn_lines and not allowed(relative, "fn-length", allow):
                problems.append(f"{relative}:{state['fn_start']} fn-length: {fn_name} is {span} lines (limit {max_fn_lines})")
            if max_nesting > 0 and state["peak_control"] > max_nesting and not allowed(relative, "nesting", allow):
                problems.append(f"{relative}:{state['fn_start']} nesting: {fn_name} nesting depth {state['peak_control']} exceeds {max_nesting}")
            state["fn_start"] = 0
    return problems


def py_callee_name(node: ast.Call) -> str:
    return node.func.id if isinstance(node.func, ast.Name) else (node.func.attr if isinstance(node.func, ast.Attribute) else "")


def check_test_quality(relative: str, suffix: str, text: str, allow: list[str]) -> list[str]:
    if allowed(relative, "test-quality", allow):
        return []
    problems: list[str] = []
    code_pieces: list[str] = []
    for line_no, kind, piece in split_code(text, suffix):
        if kind != "code":
            continue
        code_pieces.append(piece)
        if match := SKIPPED_OR_NOOP_TEST.search(piece):
            problems.append(f"{relative}:{line_no} test-quality: disallowed skipped/noop test '{match.group(0).strip()}'")
    if suffix == ".py":
        try:
            tree = ast.parse(text)
        except SyntaxError:
            return problems
        for node in ast.walk(tree):
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and node.name.startswith("test_"):
                has_check = any(isinstance(n, (ast.Assert, ast.Raise)) or (isinstance(n, ast.Call) and TEST_PY_ASSERT_RE.search(py_callee_name(n))) for n in ast.walk(node))
                if not has_check:
                    problems.append(f"{relative}:{node.lineno} test-quality: {node.name} has no assertions or checks")
    elif code_pieces and HAS_TEST_DEF_RE.search("\n".join(code_pieces)) and not TEST_CALL_ASSERT_RE.search("\n".join(code_pieces)):
        problems.append(f"{relative}:1 test-quality: test block has no assertions or expectations")
    return problems


def normalized_code_lines(text: str, suffix: str) -> list[tuple[int, str]]:
    norm: list[tuple[int, str]] = []
    imp_depth, in_imp = 0, False
    for line_no, kind, piece in split_code(text, suffix):
        if kind != "code":
            continue
        cleaned = re.sub(r"\s+", " ", piece.strip())
        if not in_imp and re.match(r"^(?:import\b|export\s*(?:\*|\{|type\s*\{)|from\s+\S+\s+import\b)", cleaned):
            in_imp = True
        if in_imp:
            imp_depth += cleaned.count("{") + cleaned.count("(") - cleaned.count("}") - cleaned.count(")")
            if imp_depth <= 0:
                imp_depth, in_imp = 0, False
            continue
        if cleaned and cleaned not in ("{", "}", ");") and not cleaned.startswith("from ") and re.search(r"[A-Za-z_]", cleaned):
            norm.append((line_no, cleaned))
    return norm


def check_duplication(root: Path, files: list[Path], allow: list[str], staged: bool = False, min_lines: int = 10) -> list[str]:
    if min_lines <= 0:
        return []
    resolved_root, seen, problems, reported = root.resolve(), {}, [], set()
    target_rels = {p.resolve().relative_to(resolved_root).as_posix() for p in files}
    scan_files = tracked_files(root, staged=False) if staged else files
    for path in sorted(scan_files):
        suffix = path.suffix.lower()
        if suffix not in (SLASH | HASH):
            continue
        rel = path.resolve().relative_to(resolved_root).as_posix()
        if re.search(r"(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.", rel) or allowed(rel, "duplication", allow):
            continue
        text = read_staged_blob(root, rel) if (staged and rel in target_rels) else (path.read_text(encoding="utf-8", errors="replace") if path.is_file() else None)
        if text is None:
            continue
        norm = normalized_code_lines(text, suffix)
        for idx in range(len(norm) - min_lines + 1):
            digest = hashlib.sha1("\n".join(line for _, line in norm[idx : idx + min_lines]).encode("utf-8")).hexdigest()
            first = seen.get(digest)
            if first is None:
                seen[digest] = (rel, norm[idx][0])
            elif first[0] != rel and (not staged or rel in target_rels or first[0] in target_rels) and (pair := tuple(sorted((first[0], rel)))) not in reported:
                reported.add((pair[0], pair[1]))
                dup_rel, dup_line = (rel, norm[idx][0]) if (not staged or rel in target_rels) else first
                other_rel, other_line = (first[0], first[1]) if dup_rel == rel else (rel, norm[idx][0])
                problems.append(f"{dup_rel}:{dup_line} duplication: {min_lines}+ code lines duplicate {other_rel}:{other_line}")
    return problems


def check_code(root: Path, files: list[Path], allow: list[str], staged: bool = False, quality_limits: tuple[int, int, int, int] | None = None) -> list[str]:
    problems: list[str] = []
    resolved_root = root.resolve()
    for path in files:
        suffix = path.suffix.lower()
        if suffix not in SOURCE:
            continue
        relative = path.resolve().relative_to(resolved_root).as_posix()
        text = read_staged_blob(root, relative) if staged else (path.read_text(encoding="utf-8", errors="replace") if path.is_file() else None)
        if text is None:
            continue
        is_test = bool(re.search(r"(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.", relative))
        problems.extend(check_file_pieces(relative, suffix, text, is_test, allow))
        if suffix not in ADJACENT_TEST_SUFFIXES and TEST_IN_SOURCE.search(relative) and TEST_BLOCK.search(text) and not allowed(relative, "test-path", allow):
            problems.append(f"{relative}:1 test-path: tests live under tests/, never inside src/ (process-tdd-decisions.md)")
        if is_test:
            problems.extend(check_test_quality(relative, suffix, text, allow))
        if quality_limits is None or is_test:
            continue
        max_fn_lines, max_nesting, max_params, max_file_lines = quality_limits
        line_count = len(text.splitlines())
        if max_file_lines > 0 and line_count > max_file_lines and not allowed(relative, "file-length", allow):
            problems.append(f"{relative}:1 file-length: {line_count} lines (limit {max_file_lines})")
        limits3 = (max_fn_lines, max_nesting, max_params)
        if suffix == ".py":
            problems.extend(check_python_quality(relative, text, allow, limits3))
        elif suffix in BRACE_LANGS:
            problems.extend(check_brace_quality(relative, suffix, text, allow, limits3))
    return problems


def check_task(root: Path, task_max: int) -> list[str]:
    task = root / "TASK.md"
    if not task.is_file():
        return []
    lines = task.read_text(encoding="utf-8", errors="replace").splitlines()
    problems = [f"TASK.md: {len(lines)} lines, the limit is {task_max} (move done work to docs/archive)"] if len(lines) > task_max else []
    problems += [f"TASK.md: missing section '{section}'" for section in TASK_SECTIONS if section not in lines]
    return problems


def iter_agent_files(root: Path) -> list[Path]:
    found: list[Path] = []
    for current, dirs, files in os.walk(root):
        current_path = Path(current)
        dirs[:] = sorted(d for d in dirs if d not in SKIP_DIRS and not (d == "skills" and current_path.name in {".agents", ".claude", ".codex", ".cursor"}))
        for name in sorted(files):
            path = current_path / name
            rel = path.relative_to(root)
            is_agents_rule = len(rel.parts) >= 3 and rel.parts[-3:-1] == (".agents", "rules") and path.suffix == ".md"
            if name in AGENT_FILE_NAMES or rel.as_posix() == ".github/copilot-instructions.md" or (rel.parts[:2] == (".cursor", "rules") and path.suffix == ".mdc") or is_agents_rule:
                found.append(path)
    return found


def collect_expanded(root: Path, path: Path, seen: set[Path]) -> tuple[list[str], list[tuple[int, str]]]:
    resolved = path.resolve()
    if resolved in seen or not path.is_file():
        return [], []
    seen.add(resolved)
    raw = path.read_text(encoding="utf-8", errors="replace")
    chunks = [raw]
    bad_includes: list[tuple[int, str]] = []
    in_fence = False
    for number, line in enumerate(raw.splitlines(), 1):
        if line.lstrip().startswith("```"):
            in_fence = not in_fence
            continue
        if in_fence or not (match := AT_INCLUDE.match(line)):
            continue
        target_text = (match.group(1) or match.group(2) or "").strip()
        if LARGE_INLINE_TARGET.search(target_text):
            bad_includes.append((number, target_text))
        candidate = (path.parent / target_text).resolve()
        if candidate.is_file() and (candidate.is_relative_to(root) or ".skills" in target_text):
            sub_chunks, sub_bad = collect_expanded(root, candidate, seen)
            chunks.extend(sub_chunks)
            bad_includes.extend(sub_bad)
    return chunks, bad_includes


def estimate_tokens(text: str) -> int:
    byte_estimate = (len(text.encode("utf-8")) * 2 + 6) // 7
    return max(byte_estimate, len(TOKEN_PIECES.findall(text)))


def is_always_on_antigravity_rule(path: Path) -> bool:
    if path.name in ("AGENTS.md", "GEMINI.md"):
        return True
    if path.parent.name != "rules" or path.parent.parent.name != ".agents":
        return False
    lines = path.read_text(encoding="utf-8", errors="replace").splitlines()
    if not lines or lines[0].strip() != "---":
        return True
    for line in lines[1:]:
        if line.strip() == "---":
            break
        match = re.match(r"^\s*trigger\s*:\s*(\S+)", line)
        if match and match.group(1).strip("'\"") in ("model_decision", "manual", "glob"):
            return False
    return True


def check_agent_files(root: Path, agents_max: int, allow: list[str]) -> list[str]:
    problems: list[str] = []
    files, raw_sizes, agy_seen, agy_tokens = iter_agent_files(root), {}, set(), 0
    for path in files:
        relative = path.relative_to(root).as_posix()
        size = path.stat().st_size
        raw_sizes[path] = size
        raw_limit = GEMINI_MAX_BYTES if path.name == "GEMINI.md" else (CLAUDE_MAX_BYTES if path.name == "CLAUDE.md" else agents_max)
        if not allowed(relative, "agent-size", allow) and size > raw_limit:
            problems.append(f"{relative}: {size} bytes, the limit is {raw_limit} (move details to docs/ or pointer links)")
        chunks, bad_includes = collect_expanded(root, path, set())
        expanded = sum(len(chunk.encode("utf-8")) for chunk in chunks)
        for line, target in bad_includes:
            if not allowed(relative, "agent-inline", allow):
                problems.append(f"{relative}:{line} oversized-inline-import: '{target}' must be a path pointer, not an @ inline expansion")
        for fname, limit, label in (("GEMINI.md", GEMINI_MAX_BYTES, "Antigravity"), ("CLAUDE.md", CLAUDE_MAX_BYTES, "Claude Code")):
            if path.name == fname and expanded > limit and not allowed(relative, "agent-size", allow):
                problems.append(f"{relative}: expanded size {expanded} bytes exceeds {label} limit {limit}")
        if is_always_on_antigravity_rule(path) and not allowed(relative, "agent-size", allow):
            agy_chunks, _ = collect_expanded(root, path, agy_seen)
            agy_tokens += sum(estimate_tokens(chunk) for chunk in agy_chunks)
    if agy_tokens > ANTIGRAVITY_MAX_TOKENS:
        problems.append(f"Antigravity aggregate rules total ~{agy_tokens} tokens, exceeding {ANTIGRAVITY_MAX_TOKENS}-token budget")
    problems.extend(check_agents_chain_limits(root, files, raw_sizes, allow))
    return problems


def check_agents_chain_limits(root: Path, files: list[Path], raw_sizes: dict[Path, int], allow: list[str]) -> list[str]:
    problems: list[str] = []
    for path in files:
        if path.name != "AGENTS.md" or allowed(rel := path.relative_to(root).as_posix(), "agent-size", allow):
            continue
        chain_bytes, cursor = 0, path.parent
        while True:
            chain_bytes += raw_sizes.get(cursor / "AGENTS.md", 0)
            if cursor == root:
                break
            cursor = cursor.parent
        if chain_bytes > CODEX_MAX_BYTES:
            problems.append(f"{rel}: cumulative AGENTS.md chain is {chain_bytes} bytes, exceeding Codex limit {CODEX_MAX_BYTES}")
    return problems


def check_audit_backlog(root: Path, audit: Path) -> list[str]:
    problems: list[str] = []
    text = audit.read_text(encoding="utf-8", errors="replace")
    if "## Counts" not in text:
        problems.append("docs/AUDIT_BACKLOG.md: missing '## Counts'")
    counts = {kind: 0 for kind in AUDIT_TYPES}
    for number, row in enumerate(text.splitlines(), 1):
        cells = [cell.strip() for cell in row.strip().strip("|").split("|")]
        if row.startswith("|") and len(cells) > 1 and re.fullmatch(r"[A-Z]+-?\d+", cells[0]):
            if cells[1] not in AUDIT_TYPES:
                problems.append(f"docs/AUDIT_BACKLOG.md:{number} type '{cells[1]}' is not one of FIX, VERIFY, DECIDE, WATCH")
            else:
                counts[cells[1]] += 1
    counts_line = next((line for line in text.splitlines() if line.startswith("- FIX:")), None)
    count_match = re.fullmatch(r"- FIX: (\d+) \| VERIFY: (\d+) \| DECIDE: (\d+) \| WATCH: (\d+) \| Total: (\d+)", counts_line or "")
    if counts_line is None or count_match is None:
        problems.append("docs/AUDIT_BACKLOG.md: invalid or missing count line")
        return problems
    reported = dict(zip(("FIX", "VERIFY", "DECIDE", "WATCH"), map(int, count_match.groups()[:4])))
    total = sum(counts.values())
    if reported != counts or int(count_match.group(5)) != total:
        problems.append("docs/AUDIT_BACKLOG.md: Counts do not match the open items table")
    task = root / "TASK.md"
    task_count = re.search(r"Open items \((\d+)\)", task.read_text(encoding="utf-8", errors="replace")) if task.is_file() else None
    if task_count and int(task_count.group(1)) != total:
        problems.append(f"TASK.md: open-item count {task_count.group(1)} does not match AUDIT_BACKLOG.md count {total}")
    return problems


def check_docs(root: Path, allow: list[str]) -> list[str]:
    docs = root / "docs"
    if not docs.is_dir():
        return []
    problems = [f"docs/{e.name}: not allowed at the docs root (process-git-memory.md)" for e in docs.iterdir() if e.name not in DOCS_ROOT and not e.name.startswith(".") and not allowed(f"docs/{e.name}", "docs", allow)]
    for sub, pat, msg in (("archive", r"COMPLETED_\d{4}_\d{2}\.md|\..*", "archive files are COMPLETED_YYYY_MM.md"), ("reports", r"\d{4}_\d{2}_[a-z0-9_-]+\.md|benchmarks|\..*", "reports are YYYY_MM_<topic>.md")):
        for e in (docs / sub).glob("*") if (docs / sub).is_dir() else []:
            if not re.fullmatch(pat, e.name):
                problems.append(f"docs/{sub}/{e.name}: {msg}")
    if (audit := docs / "AUDIT_BACKLOG.md").is_file():
        problems.extend(check_audit_backlog(root, audit))
    if (decisions := docs / "DECISIONS.md").is_file():
        for num, row in enumerate(decisions.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
            if row.startswith("## ") and not re.match(r"## ADR-\d{3,}: .+? \(\d{4}-\d{2}-\d{2}\)\s*$", row):
                problems.append(f"docs/DECISIONS.md:{num} headings are '## ADR-NNN: <title> (YYYY-MM-DD)'")
    return problems


def should_check_memory(root: Path, explicit_files: list[Path]) -> tuple[bool, bool, bool]:
    rels = [p.resolve().relative_to(root.resolve()) for p in explicit_files]
    run_task = any(rel.as_posix() == "TASK.md" for rel in rels)
    run_agents = any(p.name in AGENT_FILE_NAMES or rel.as_posix() == ".github/copilot-instructions.md" or rel.parts[:2] in ((".agents", "rules"), (".cursor", "rules")) for p, rel in zip(explicit_files, rels))
    return run_task, run_task or any(rel.parts[:1] == ("docs",) for rel in rels), run_agents


def check_diff_tests(root: Path, files: list[Path], allow: list[str]) -> list[str]:
    rels = [p.resolve().relative_to(root.resolve()).as_posix() for p in files]
    is_test_rel = lambda r: bool(re.search(r"(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.", r))
    app_sources = [r for r in rels if Path(r).suffix.lower() in (SLASH | HASH) and not is_test_rel(r) and not r.startswith(("scripts/", ".github/", ".agents/", ".claude/", ".cursor/")) and not allowed(r, "diff-tests", allow)]
    return [] if not app_sources or any(is_test_rel(r) for r in rels) else [f"{app_sources[0]}:1 diff-tests: source file(s) changed without test changes (process-tdd-decisions.md)"]


def main() -> int:
    parser = argparse.ArgumentParser(description="Language-independent checks of code invariants and memory.", allow_abbrev=False)
    for flag, action, extra in (("--staged", "store_true", "check only staged files"), ("--include-untracked", "store_true", "also check untracked non-ignored files"), ("--skip-code", "store_true", "skip code checks"), ("--record-known", "store_true", "record existing code problems, so that only new ones are reported"), ("--skip-quality", "store_true", "skip complexity and size limits"), ("--require-tests", "store_true", "fail when application source files change without tests")):
        parser.add_argument(flag, action=action, help=extra)
    parser.add_argument("--file", dest="files", action="append", default=None, help="check only specific path (repeatable)")
    for flag, val in (("--max-fn-lines", 80), ("--max-nesting", 4), ("--max-params", 5), ("--max-file-lines", 800), ("--task-max", 40), ("--agents-max-bytes", 12000)):
        parser.add_argument(flag, type=int, default=val)
    parser.add_argument("--allow", default="scripts/checks/rules-allow.txt", help="lines of '<glob> [rule]'; a gate file")
    parser.add_argument("root", nargs="?", default=".")
    args = parser.parse_args()
    root = Path(args.root).resolve()
    allow = read_allowlist(root, args.allow, args.staged) + project_exceptions(root, args.staged)
    quality_limits = None if args.skip_quality else (args.max_fn_lines, args.max_nesting, args.max_params, args.max_file_lines)
    files = resolve_explicit_files(root, args.files) if args.files is not None else tracked_files(root, args.staged, args.include_untracked)
    run_task, run_docs, run_agents = should_check_memory(root, files) if args.files is not None else (True, True, True)
    problems = [] if args.skip_code else check_code(root, files, allow, staged=args.staged, quality_limits=quality_limits)
    if not args.skip_code and not args.skip_quality and args.files is None:
        problems += check_duplication(root, files, allow, staged=args.staged)
    if args.record_known:
        print("recorded {} existing problem(s) in {} file(s)".format(*record_known(root, problems)))
        return 0
    problems = drop_known(root, problems, args.staged)
    if args.require_tests:
        problems += check_diff_tests(root, files, allow)
    if run_agents:
        problems += check_agent_files(root, args.agents_max_bytes, allow)
    if run_task:
        problems += check_task(root, args.task_max)
    if run_docs:
        problems += check_docs(root, allow)
    if problems:
        print("\n".join(problems))
    print(f"check-rules: {len(problems)} problem(s)")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
