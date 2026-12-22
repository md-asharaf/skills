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
    ("chat context reply in loop allowed", "src/v.service.ts", "async function f() {\n  while (running) {\n    await ctx.reply('x');\n    await this.restore.pause();\n  }\n}\n", []),
    ("camel case and nested database names in loop", "src/w.service.ts", "async function f() {\n  while (running) {\n    await userRepo.find(id);\n    await this.mainDb.find(id);\n    await tx.insert(row);\n  }\n}\n", [(3, "ts-no-await-db-in-loop"), (4, "ts-no-await-db-in-loop"), (5, "ts-no-await-db-in-loop")]),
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
    ("provider calls in service", "src/s.service.ts", "async function f() {\n  await fetch('https://api.example.com');\n  await axios.post(url, body);\n  const client = new Stripe(key);\n}\n", [(2, "ts-no-direct-provider-call"), (3, "ts-no-direct-provider-call"), (4, "ts-no-direct-provider-call")]),
    ("provider call in controller", "src/s.controller.ts", "async function f() {\n  return fetch('https://api.example.com');\n}\n", [(2, "ts-no-direct-provider-call")]),
    ("port call in service allowed", "src/t.service.ts", "async function f() {\n  return this.payments.authorize(input);\n}\n", []),
    ("provider call in adapter allowed", "src/stripe.adapter.ts", "async function f() {\n  const client = new Stripe(key);\n  return fetch('https://api.example.com');\n}\n", []),
    ("outbound http adapter in infrastructure allowed", "src/infrastructure/http/provider-http.service.ts", "async function f() {\n  return fetch(url, init);\n}\n", []),
    ("idempotency key unique without boundary", "db/001.sql", "CREATE TABLE a (idempotency_key text UNIQUE);\nCREATE UNIQUE INDEX i ON a (idempotency_key);\nALTER TABLE a ADD CONSTRAINT u UNIQUE (idempotency_key);\nCREATE TABLE b (\n  idempotency_key text NOT NULL PRIMARY KEY\n);\n", [(1, "idempotency-key-needs-boundary"), (2, "idempotency-key-needs-boundary"), (3, "idempotency-key-needs-boundary"), (5, "idempotency-key-needs-boundary")]),
    ("idempotency key unique with boundary allowed", "db/002.sql", "CREATE TABLE a (idempotency_key text NOT NULL, project_id uuid UNIQUE);\nCREATE UNIQUE INDEX i ON a (project_id, route, idempotency_key);\nCREATE INDEX j ON a (idempotency_key);\n", []),
    ("drizzle idempotency key unique", "src/schema.ts", "export const t = pgTable('t', {\n  key: text('idempotency_key').notNull().unique(),\n  other: text('idempotency_key').notNull(),\n});\n", [(2, "idempotency-key-needs-boundary")]),
    ("drizzle key with options unique", "src/schema2.ts", "const a = { key: varchar('idempotency_key', { length: 255 }).notNull().unique() };\n", [(1, "idempotency-key-needs-boundary")]),
    ("character varying key unique", "db/003.sql", "CREATE TABLE a (idempotency_key character varying(255) NOT NULL UNIQUE);\n", [(1, "idempotency-key-needs-boundary")]),
    ("axios helper allowed and global fetch caught", "src/x.service.ts", "async function f() {\n  if (axios.isAxiosError(e)) return;\n  await globalThis.fetch('https://api.example.com');\n}\n", [(3, "ts-no-direct-provider-call")]),
    ("prisma idempotency key unique", "prisma/schema.prisma", "model A {\n  idempotencyKey String @unique\n  idempotency_key String @db.VarChar(255) @unique\n}\nmodel B {\n  idempotencyKey String @id\n}\nmodel C {\n  idempotencyKey String\n  @@unique([idempotencyKey])\n}\n", [(2, "idempotency-key-needs-boundary"), (3, "idempotency-key-needs-boundary"), (6, "idempotency-key-needs-boundary"), (10, "idempotency-key-needs-boundary")]),
    ("prisma idempotency key with boundary allowed", "prisma/other.prisma", "model A {\n  idempotencyKey String\n  projectId String @unique\n  @@unique([projectId, route, idempotencyKey])\n  @@index([idempotencyKey])\n}\n", []),
    ("drizzle unique index on key alone", "src/schema3.ts", "const a = uniqueIndex('a').on(t.idempotencyKey);\nconst b = unique().on(table.idempotencyKey);\nconst c = uniqueIndex('c').on(t.projectId, t.route, t.idempotencyKey);\nconst d = index('d').on(t.idempotencyKey);\n", [(1, "idempotency-key-needs-boundary"), (2, "idempotency-key-needs-boundary")]),
    ("raw fetch of supplied url object", "src/url.adapter.ts", "async function f() {\n  await fetch(webhook.url, options);\n  await axios.post(this.webhook.url, body);\n  await fetch(input.callback.url);\n}\n", [(2, "ts-no-raw-fetch-of-supplied-url"), (3, "ts-no-raw-fetch-of-supplied-url"), (4, "ts-no-raw-fetch-of-supplied-url")]),
    ("configured url allowed", "src/cfg.adapter.ts", "async function f() {\n  await fetch(config.slack.webhookUrl);\n  await fetch(this.config.webhook.url);\n  await fetch(env.webhookUrl);\n  await fetch(request.url);\n}\n", []),
    ("admin backend provider call caught", "apps/admin/src/pay.service.ts", "async function f() {\n  const client = new Stripe(key);\n  return fetch('https://api.example.com');\n}\n", [(2, "ts-no-direct-provider-call"), (3, "ts-no-direct-provider-call")]),
    ("same origin path constant allowed", "apps/shop/src/services/path.service.ts", "const PATH = '/api/x';\nasync function f() {\n  return fetch(PATH);\n}\n", []),
    ("optional config and same origin constant url allowed", "src/opt.adapter.ts", "const webhookUrl = '/api/hook';\nasync function f() {\n  await fetch(config?.webhookUrl);\n  await fetch(this.config!.webhookUrl);\n  await fetch(webhookUrl);\n}\n", []),
    ("drizzle ordered unique index", "src/schema5.ts", "const a = uniqueIndex('a').on(t.idempotencyKey.asc());\n", [(1, "idempotency-key-needs-boundary")]),
    ("customer stored url caught", "src/stored.adapter.ts", "async function f() {\n  await fetch(settings.webhookUrl);\n  await fetch(integrationConfig.webhookUrl);\n  await fetch(this.projectConfig.webhook.url);\n  await fetch(webhook?.url);\n  await fetch(webhook!.url);\n  await fetch(hook?.webhookUrl);\n}\n", [(n, "ts-no-raw-fetch-of-supplied-url") for n in range(2, 8)]),
    ("drizzle formatted and using unique index", "src/schema4.ts", "const a = uniqueIndex('a').on(\n  t.idempotencyKey,\n);\nconst b = uniqueIndex('b').using('btree', t.idempotencyKey);\nconst c = uniqueIndex('c').using('btree', t.projectId, t.idempotencyKey);\n", [(1, "idempotency-key-needs-boundary"), (4, "idempotency-key-needs-boundary")]),
    ("same origin fetch in service allowed", "apps/shop/src/services/auth.service.ts", "async function f() {\n  await fetch('/api/login', options);\n  await fetch(`/api/users/${id}`);\n  return window.fetch('/x');\n}\n", []),
    ("backend app service fetch caught", "apps/api/src/services/pay.service.ts", "async function f() {\n  await fetch(`${base}/pay`);\n  return globalThis.fetch('https://api.example.com');\n}\n", [(2, "ts-no-direct-provider-call"), (3, "ts-no-direct-provider-call")]),
    ("raw fetch of supplied url", "src/sender.adapter.ts", "async function f() {\n  await fetch(hook.webhookUrl, options);\n  await axios.get(callbackUrl);\n  await axios.post(input.targetUrl, body);\n}\n", [(2, "ts-no-raw-fetch-of-supplied-url"), (3, "ts-no-raw-fetch-of-supplied-url"), (4, "ts-no-raw-fetch-of-supplied-url")]),
    ("checked client and fixed url allowed", "src/u.adapter.ts", "async function f() {\n  await this.safeHttp.post(hook.webhookUrl, body);\n  await fetch(`${config.baseUrl}/status`);\n}\n", []),
    ("browser fetch of image url allowed", "apps/web/src/u.ts", "async function f() {\n  await fetch(image.sourceUrl);\n}\n", []),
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
