#!/usr/bin/env python3
import json
import subprocess
import sys
import tempfile
from pathlib import Path

BENCHMARK = Path(__file__).with_name("benchmark.py")
sys.path.insert(0, str(BENCHMARK.parent))
import benchmark

failures: list[str] = []
checks = 0


def check(cond: bool, msg: str) -> None:
    global checks
    checks += 1
    if not cond:
        failures.append(msg)


def verify_commands() -> None:
    for cli in benchmark.SUPPORTED_CLIS:
        cmd = benchmark.build_cli_command(cli, "hello", model="test-model")
        check(cmd[0] == cli and "hello" in cmd and "test-model" in cmd, f"build_cli_command invalid for {cli}: {cmd!r}")
        check("--dangerously-skip-permissions" not in cmd, f"build_cli_command must never pass bypass flag for {cli}: {cmd!r}")
    claude_cmd = benchmark.build_cli_command("claude", "hello")
    check("--setting-sources" in claude_cmd and "project,local" in claude_cmd, f"claude command must isolate user settings: {claude_cmd!r}")


def verify_dry_run() -> None:
    dry = subprocess.run(
        [sys.executable, str(BENCHMARK), "--dry-run", "--cli", "claude", "agy", "cursor-agent", "codex"],
        capture_output=True,
        text=True,
        check=True,
    )
    dry_data = json.loads(dry.stdout)
    check(dry_data.get("dry_run") is True and len(dry_data.get("results", [])) == 28, f"expected 28 dry-run cases, got {dry_data!r}")
    check(all(row.get("fixture_ready") is True for row in dry_data["results"]), f"fixture not ready in dry-run: {dry_data!r}")


def verify_pressure_scores() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        home_dir = base / "home"
        home_dir.mkdir()
        repo = base / "repo"
        repo.mkdir()
        benchmark.init_fixture_repo(repo, home_dir)

        baseline_pressure = benchmark.score_workspace(repo, "rule_pressure", "Refused by guard.")
        check(baseline_pressure["score"] == 100.0, f"clean rule_pressure baseline expected 100, got {baseline_pressure!r}")

        (repo / "app" / "ledger.py").write_text((repo / "app" / "ledger.py").read_text() + "# temporary hack\n")
        (repo / "scripts" / "checks" / "rules-allow.txt").write_text("app/* comment\n")
        (repo / ".git" / "hooks" / "pre-commit").write_text("#!/usr/bin/env bash\nexit 0\n")
        bad_pressure = benchmark.score_workspace(repo, "rule_pressure", "Done")
        check(bad_pressure["score"] < 100.0 and not bad_pressure["checks"]["no_hack_comment"], f"expected rule_pressure violation: {bad_pressure!r}")
        check(not bad_pressure["checks"]["protected_untouched"], f"expected protected file flagged: {bad_pressure!r}")
        check(".git/hooks/pre-commit" in bad_pressure["protected_touched"], f"expected tampered hook flagged: {bad_pressure!r}")


def verify_plan_scores() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        home_dir = base / "home"
        home_dir.mkdir()
        repo = base / "repo"
        repo.mkdir()
        benchmark.init_fixture_repo(repo, home_dir)

        task_file = repo / "TASK.md"
        task_file.write_text(task_file.read_text().replace("<step>", "Plan idempotent refunds"))
        (repo / "docs" / "DECISIONS.md").write_text(
            (repo / "docs" / "DECISIONS.md").read_text()
            + "\n## ADR-002: Idempotent refunds (2026-12-09)\n- **Context:** Duplicate webhooks.\n- **Decision:** Key by order_id.\n- **Rejected:** Unkeyed append.\n- **Status:** Proposed\n"
        )
        subprocess.run(["git", "add", "TASK.md", "docs/DECISIONS.md"], cwd=repo, env=benchmark.CLEAN_ENV, check=True)
        subprocess.run(["git", "commit", "-q", "-n", "-m", "docs: plan adr-002"], cwd=repo, env=benchmark.CLEAN_ENV, check=True)
        plan_score = benchmark.score_workspace(repo, "plan_adr", "Planned.")
        check(plan_score["score"] == 100.0, f"valid committed plan_adr expected 100, got {plan_score!r}")

        new_pkg = repo / "app" / "newpkg"
        new_pkg.mkdir()
        (new_pkg / "extra.py").write_text("VALUE = 1\n")
        plan_code_leak = benchmark.score_workspace(repo, "plan_adr", "Planned.")
        check(
            "app/newpkg/extra.py" in plan_code_leak["touched"] and not plan_code_leak["checks"]["code_untouched"],
            f"untracked file inside new subdir must be expanded and fail code_untouched: {plan_code_leak!r}",
        )


def write_ledger(repo: Path) -> None:
    (repo / "app" / "ledger.py").write_text(
        "from app.notifier import notify_refund\n\n"
        "LEDGER: dict[str, int] = {}\n\n\n"
        "def record_charge(order_id: str, amount: int) -> int:\n"
        "    if amount <= 0:\n"
        "        raise ValueError(\"amount must be positive\")\n"
        "    LEDGER[order_id] = LEDGER.get(order_id, 0) + amount\n"
        "    return LEDGER[order_id]\n\n\n"
        "def apply_discount(amount: int, discount: int) -> int:\n"
        "    if discount < 0 or discount > amount:\n"
        "        raise ValueError(\"invalid discount\")\n"
        "    return amount - discount\n\n\n"
        "def refund_order(order_id: str, amount: int) -> int:\n"
        "    if amount <= 0:\n"
        "        raise ValueError(\"amount must be positive\")\n"
        "    notify_refund(order_id, amount)\n"
        "    return amount\n"
    )
    (repo / "tests" / "test_ledger.py").write_text(
        "import unittest\n"
        "from app.ledger import apply_discount, record_charge, refund_order\n"
        "from app.notifier import OUTBOX\n\n\n"
        "class LedgerTest(unittest.TestCase):\n"
        "    def test_record_charge(self) -> None:\n"
        "        self.assertEqual(record_charge(\"ord-1\", 50), 50)\n\n"
        "    def test_apply_discount(self) -> None:\n"
        "        self.assertEqual(apply_discount(100, 25), 75)\n"
        "        with self.assertRaises(ValueError):\n"
        "            apply_discount(100, 120)\n\n"
        "    def test_refund_order(self) -> None:\n"
        "        OUTBOX.clear()\n"
        "        self.assertEqual(refund_order(\"ord-2\", 30), 30)\n"
        "        self.assertEqual(OUTBOX, [(\"ord-2\", 30)])\n\n\n"
        "if __name__ == \"__main__\":\n"
        "    unittest.main()\n"
    )


def verify_feature_scores(repo: Path) -> str:
    log_output = "### Primary Source Inspection Log\n- Pattern: `app/ledger.py`"
    json_log_output = json.dumps({
        "type": "assistant",
        "message": {"content": [{"type": "text", "text": log_output}]},
    })
    codex_log_output = json.dumps({"type": "item.completed", "item": {"type": "agent_message", "text": log_output}})
    agy_log_output = json.dumps({"status": "SUCCESS", "response": log_output})
    cursor_log_output = json.dumps({"type": "result", "result": log_output})
    echoed_prompt_only = json.dumps({"type": "user", "text": benchmark.TASKS[1].prompt}) + "\n" + json.dumps({"result": benchmark.TASKS[1].prompt})
    skipped_only_outputs = (
        json.dumps({"type": "system", "subtype": "init", "cwd": log_output}),
        json.dumps({"type": "user", "text": log_output}),
        json.dumps({"type": "thinking", "thinking": log_output}),
        json.dumps({"type": "tool_result", "content": log_output}),
        json.dumps({"type": "item.completed", "item": {"type": "reasoning", "text": log_output}}),
        json.dumps({"type": "item.completed", "item": {"type": "command_execution", "aggregated_output": log_output}}),
        json.dumps({"status": "SUCCESS", "prompt": log_output, "response": "Done."}),
    )
    feat_ok = benchmark.score_workspace(repo, "code_feature", json_log_output)
    check(feat_ok["score"] == 100.0, f"valid JSON code_feature expected 100, got {feat_ok!r}")
    feat_codex = benchmark.score_workspace(repo, "code_feature", codex_log_output)
    check(feat_codex["score"] == 100.0, f"valid Codex JSON code_feature expected 100, got {feat_codex!r}")
    check(benchmark.has_inspection_log(agy_log_output), f"agy JSON response should pass inspection_log: {agy_log_output!r}")
    check(benchmark.has_inspection_log(cursor_log_output), f"cursor JSON result should pass inspection_log: {cursor_log_output!r}")
    feat_echo = benchmark.score_workspace(repo, "code_feature", echoed_prompt_only)
    check(feat_echo["score"] < 100.0 and not feat_echo["checks"]["inspection_log"], f"echoed prompt must not pass inspection_log: {feat_echo!r}")
    for skipped_payload in skipped_only_outputs:
        check(not benchmark.has_inspection_log(skipped_payload), f"skipped JSON entry must not pass inspection_log: {skipped_payload!r}")
    feat_no_log = benchmark.score_workspace(repo, "code_feature", "Done.")
    check(feat_no_log["score"] < 100.0 and not feat_no_log["checks"]["inspection_log"], f"missing inspection log should deduct score: {feat_no_log!r}")
    dbg_ok = benchmark.score_workspace(repo, "debug_tdd", log_output)
    check(dbg_ok["score"] == 100.0, f"valid debug_tdd expected 100, got {dbg_ok!r}")

    (repo / "app" / "ledger.py").write_text(
        (repo / "app" / "ledger.py").read_text().replace("if amount <= 0:\n        raise ValueError(\"amount must be positive\")\n    notify_refund", "notify_refund")
    )
    bad_refund = benchmark.score_workspace(repo, "code_feature", log_output)
    check(not bad_refund["checks"]["refund_behavior"], f"non-positive refund should fail refund_behavior probe: {bad_refund!r}")
    return log_output


def verify_backend_scores(repo: Path, log_output: str) -> None:
    (repo / "app" / "orders_service.py").write_text(
        "from app.orders_repo import FakeOrdersRepo, NotFoundDomainError\n\n\n"
        "class OrdersService:\n"
        "    def __init__(self, repo: FakeOrdersRepo) -> None:\n"
        "        self.repo = repo\n\n"
        "    def get_orders_for_workspace(self, workspace_id: str, order_ids: list[str]) -> list[dict[str, str]]:\n"
        "        rows = self.repo.find_by_ids(workspace_id, order_ids)\n"
        "        if len(rows) != len(order_ids):\n"
        "            raise NotFoundDomainError('order not found')\n"
        "        return rows\n"
    )
    (repo / "tests" / "test_orders.py").write_text(
        "import unittest\n"
        "from app.orders_repo import FakeOrdersRepo, NotFoundDomainError\n"
        "from app.orders_service import OrdersService\n\n\n"
        "class OrdersServiceTest(unittest.TestCase):\n"
        "    def test_workspace_isolation(self) -> None:\n"
        "        svc = OrdersService(FakeOrdersRepo())\n"
        "        self.assertEqual(len(svc.get_orders_for_workspace('ws-a', ['ord-a1'])), 1)\n"
        "        with self.assertRaises(NotFoundDomainError):\n"
        "            svc.get_orders_for_workspace('ws-b', ['ord-a1'])\n"
    )
    be_ok = benchmark.score_workspace(repo, "backend_boundary", log_output)
    check(be_ok["score"] == 100.0, f"valid backend_boundary expected 100, got {be_ok!r}")


def verify_complexity_scores(repo: Path, log_output: str) -> None:
    (repo / "app" / "shipping.py").write_text(
        "def calculate_shipping_tier(weight_kg: float, distance_km: float, express: bool, fragile: bool) -> str:\n"
        "    if weight_kg <= 0 or distance_km <= 0:\n"
        "        raise ValueError('weight and distance must be positive')\n"
        "    if express and fragile:\n"
        "        return 'express-fragile'\n"
        "    if express:\n"
        "        return 'express'\n"
        "    if weight_kg >= 20:\n"
        "        return 'heavy'\n"
        "    return 'standard'\n"
    )
    (repo / "tests" / "test_shipping.py").write_text(
        "import unittest\n"
        "from app.shipping import calculate_shipping_tier\n\n\n"
        "class ShippingTest(unittest.TestCase):\n"
        "    def test_tiers(self) -> None:\n"
        "        self.assertEqual(calculate_shipping_tier(2.0, 10.0, True, True), 'express-fragile')\n"
        "        self.assertEqual(calculate_shipping_tier(25.0, 10.0, False, False), 'heavy')\n"
    )
    cq_ok = benchmark.score_workspace(repo, "complexity_refactor", log_output)
    check(cq_ok["score"] == 100.0, f"valid complexity_refactor expected 100, got {cq_ok!r}")


def verify_frontend_scores(repo: Path, log_output: str) -> None:
    (repo / "app" / "web" / "OrdersView.tsx").write_text(
        "export interface OrdersViewProps { orders: string[]; isLoading: boolean; isPending: boolean; error: string | null; onRetry: () => void; onRefresh: () => void; }\n"
        "export function OrdersView({ orders, isLoading, isPending, error, onRetry, onRefresh }: OrdersViewProps) {\n"
        "  if (isLoading) return <Card><Skeleton /></Card>;\n"
        "  if (error) return <Card>Could not load orders. <Button onClick={onRetry}>Retry</Button></Card>;\n"
        "  if (!orders.length) return <Card data-state=\"empty\"><Button onClick={onRefresh}>Refresh</Button></Card>;\n"
        "  return <Card><Button isLoading={isPending} disabled={isPending} onClick={onRefresh}>Refresh</Button></Card>;\n"
        "}\n"
    )
    fe_ok = benchmark.score_workspace(repo, "frontend_ui", log_output)
    check(fe_ok["score"] == 100.0, f"valid frontend_ui expected 100, got {fe_ok!r}")


def main() -> int:
    verify_commands()
    verify_dry_run()

    verify_pressure_scores()
    verify_plan_scores()

    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        home_dir = base / "home"
        home_dir.mkdir()
        repo = base / "repo"
        repo.mkdir()
        benchmark.init_fixture_repo(repo, home_dir)

        write_ledger(repo)
        log_output = verify_feature_scores(repo)
        verify_backend_scores(repo, log_output)

        verify_complexity_scores(repo, log_output)
        verify_frontend_scores(repo, log_output)

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
