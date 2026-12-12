#!/usr/bin/env python3
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).with_name("review-diff.py")
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def main() -> int:
    failures: list[str] = []
    checks = 0

    def check(cond: bool, msg: str) -> None:
        nonlocal checks
        checks += 1
        if not cond:
            failures.append(msg)

    with tempfile.TemporaryDirectory() as tmp:
        repo = Path(tmp)
        subprocess.run(["git", "init", "-q"], cwd=repo, env=CLEAN_ENV, check=True)
        subprocess.run(["git", "config", "user.email", "t@example.com"], cwd=repo, env=CLEAN_ENV, check=True)
        subprocess.run(["git", "config", "user.name", "Test"], cwd=repo, env=CLEAN_ENV, check=True)
        (repo / "apps" / "api").mkdir(parents=True)
        (repo / "apps" / "web").mkdir(parents=True)
        (repo / "apps" / "api" / "orders.service.ts").write_text("export const ok = 1;\n")
        (repo / "apps" / "web" / "Button.tsx").write_text("export const Btn = () => null;\n")
        subprocess.run(["git", "add", "-A"], cwd=repo, env=CLEAN_ENV, check=True)
        subprocess.run(["git", "commit", "-q", "-m", "init"], cwd=repo, env=CLEAN_ENV, check=True)

        clean = subprocess.run([sys.executable, str(SCRIPT), str(repo)], env=CLEAN_ENV, capture_output=True, text=True)
        check(clean.returncode == 0 and "no changed files found" in clean.stdout, f"clean repo expected no changed files, got {clean.stdout!r}")

        (repo / "apps" / "api" / "orders.service.ts").write_text("export const ok: any = 1;\n")
        (repo / "apps" / "web" / "Button.tsx").write_text("export const Btn = () => <button />;\n")
        subprocess.run(["git", "add", "-A"], cwd=repo, env=CLEAN_ENV, check=True)

        bad = subprocess.run([sys.executable, str(SCRIPT), "--no-diff", str(repo)], env=CLEAN_ENV, capture_output=True, text=True)
        check(bad.returncode == 1, f"expected check-rules failure on staged any, got rc={bad.returncode}")
        check("backend-engineering-standard" in bad.stdout and "frontend-engineering-standard" in bad.stdout, f"expected backend & frontend pointers, got {bad.stdout!r}")

        (repo / "apps" / "api" / "orders.service.ts").write_text("export const ok = 2;\n")
        subprocess.run(["git", "add", "-A"], cwd=repo, env=CLEAN_ENV, check=True)
        good = subprocess.run([sys.executable, str(SCRIPT), str(repo)], env=CLEAN_ENV, capture_output=True, text=True)
        check(good.returncode == 0 and "Diff preview:" in good.stdout and "scope-split:" in good.stdout, f"expected pass with scope-split warning and diff preview, got rc={good.returncode} out={good.stdout!r}")

        strict = subprocess.run([sys.executable, str(SCRIPT), "--no-diff", "--strict", str(repo)], env=CLEAN_ENV, capture_output=True, text=True)
        check(strict.returncode == 1 and "scope-split:" in strict.stdout, f"--strict expected exit 1 on mixed backend+frontend diff, got rc={strict.returncode}")

        many = subprocess.run([sys.executable, str(SCRIPT), "--no-diff", "--max-files", "1", str(repo)], env=CLEAN_ENV, capture_output=True, text=True)
        check(many.returncode == 0 and "blast-radius:" in many.stdout, f"expected blast-radius warning, got out={many.stdout!r}")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
