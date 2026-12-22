#!/usr/bin/env python3
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

RULES = Path(__file__).resolve().parents[1] / "enforcement" / "templates" / "semgrep.yml"

CASES = [
    ("for loop repository call", "src/a.service.ts", "async function f() {\n  for (const id of ids) {\n    await this.repo.find(id);\n  }\n}\n", [(3, "ts-no-await-db-in-loop")]),
    ("while loop repository call", "src/b.service.ts", "async function f() {\n  while (ids.length) {\n    await this.ordersRepository.find(ids.pop());\n  }\n}\n", [(3, "ts-no-await-db-in-loop")]),
    ("do while query", "src/c.service.ts", "async function f() {\n  do {\n    await db.query(sql);\n  } while (more);\n}\n", [(3, "ts-no-await-db-in-loop")]),
    ("promise all with async map", "src/d.service.ts", "async function f() {\n  await Promise.all(ids.map(async (id) => {\n    await this.repo.find(id);\n  }));\n}\n", [(2, "ts-no-await-db-in-loop")]),
    ("promise all with short map", "src/e.service.ts", "async function f() {\n  await Promise.all(ids.map((id) => this.repo.find(id)));\n  await Promise.all(ids.map(async (id) => this.repo.find(id)));\n}\n", [(2, "ts-no-await-db-in-loop"), (3, "ts-no-await-db-in-loop")]),
    ("orm model call in loop", "src/f.service.ts", "async function f() {\n  for (const id of ids) {\n    await prisma.user.findUnique({ where: { id } });\n  }\n}\n", [(3, "ts-no-await-db-in-loop")]),
    ("non-database await in loop allowed", "src/g.service.ts", "async function f() {\n  for (const id of ids) {\n    await this.clock.sleep(10);\n  }\n  const names = rows.map((row) => row.name.trim());\n}\n", []),
    ("repository with another name in loop", "src/o.service.ts", "async function f() {\n  for (const id of ids) {\n    await this.records.find(id);\n    await transaction.select(id);\n  }\n}\n", [(3, "ts-no-await-db-in-loop"), (4, "ts-no-await-db-in-loop")]),
    ("mapping rows of one query allowed", "src/p.service.ts", "async function f() {\n  const roles = (await this.repository.list(id)).map((role) => ({ key: role.key }));\n  const rows = await this.db.query(sql);\n  return rows.map((row) => textOf(row.id));\n}\nasync function g() {\n  return (await this.repository.list(id)).map((role) => {\n    return textOf(role);\n  });\n}\n", []),
    ("imported and static row mappers allowed", "src/q.service.ts", "import { textOf } from './rows.repository';\nfunction f(rows: Row[]) {\n  return [rows.map((row) => textOf(row.id)), rows.map((row) => OrdersRepository.toRow(row))];\n}\n", []),
    ("worker wait loop allowed", "src/r.service.ts", "async function f() {\n  while (running) {\n    await this.pause();\n    await this.metrics.flush();\n  }\n}\n", []),
    ("one batched call allowed", "src/h.service.ts", "async function f() {\n  return await this.repo.findMany(ids.map((id) => id.trim()));\n}\n", []),
    ("network calls in transaction", "src/i.ts", "async function f() {\n  await this.repo.transaction(async (tx) => {\n    await axios.put(url, body);\n    await this.stripe.charges.create(input);\n    await fetch(url);\n    await axios(options);\n  });\n}\n", [(3, "ts-no-network-in-transaction"), (4, "ts-no-network-in-transaction"), (5, "ts-no-network-in-transaction"), (6, "ts-no-network-in-transaction")]),
    ("network call in prisma transaction", "src/j.ts", "async function f() {\n  await prisma.$transaction(async (tx) => {\n    await stripe.refunds.create(input);\n  });\n}\n", [(3, "ts-no-network-in-transaction")]),
    ("database work in transaction allowed", "src/k.ts", "async function f() {\n  await this.repo.transaction(async (tx) => {\n    await this.orders.markPaid(tx, id);\n    await this.outbox.insert(tx, event);\n  });\n  await axios.put(url, body);\n}\n", []),
    ("generic and framework errors in service", "src/l.service.ts", "function f() {\n  if (a) throw new Error('x');\n  if (b) throw new TypeError('x');\n  if (c) throw new HttpException('x', 400);\n  if (d) throw new NotFoundException('x');\n  throw 'x';\n}\n", [(2, "ts-no-generic-error-throw-in-service"), (3, "ts-no-generic-error-throw-in-service"), (4, "ts-no-generic-error-throw-in-service"), (5, "ts-no-generic-error-throw-in-service"), (6, "ts-no-generic-error-throw-in-service")]),
    ("domain errors in service allowed", "src/m.service.ts", "function f() {\n  if (a) throw new NotFoundDomainException('ORDER_NOT_FOUND');\n  throw new InvariantViolationException('x');\n}\n", []),
    ("every process env read", "src/n.ts", "export const a = process.env.DB_URL;\nexport const b = process.env['DB_URL'];\nexport const { DB_URL } = process.env;\n", [(1, "ts-no-process-env-outside-config"), (2, "ts-no-process-env-outside-config"), (3, "ts-no-process-env-outside-config")]),
    ("process env passed to a config loader allowed", "src/cli.ts", "const config = loadConfig(process.env);\n", []),
    ("process env in config allowed", "src/config/env.ts", "export const a = process.env.DB_URL;\n", []),
    ("raw control outside ui package", "src/view.tsx", "export const V = () => <button type=\"button\">Go</button>;\n", [(1, "ui-prefer-shared-controls")]),
]


def main() -> int:
    if shutil.which("semgrep") is None:
        print("NOT RUN (semgrep is not installed)")
        return 1 if os.environ.get("CI") == "true" else 0
    with tempfile.TemporaryDirectory() as root:
        for _, name, body, _ in CASES:
            path = Path(root) / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(body)
        command = ["semgrep", "scan", "--metrics=off", "--disable-version-check", "--no-git-ignore", "--jobs", "2", "--json", "--quiet", "--config", str(RULES), "."]
        result = subprocess.run(command, cwd=root, capture_output=True, text=True)
    if result.returncode != 0:
        print(f"FAIL semgrep exit={result.returncode} {result.stderr[-2000:]}")
        return 1
    report = json.loads(result.stdout)
    found: dict[str, set[tuple[int, str]]] = {}
    for item in report["results"]:
        found.setdefault(str(Path(item["path"])), set()).add((item["start"]["line"], item["check_id"].rsplit(".", 1)[-1]))
    failures = [f"semgrep reported: {error.get('message', error)}" for error in report["errors"]]
    for label, name, _, expected in CASES:
        if found.get(name, set()) != set(expected):
            failures.append(f"{label}: expected {expected}, got {sorted(found.get(name, set()))}")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{len(CASES) - len(failures)}/{len(CASES)} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
