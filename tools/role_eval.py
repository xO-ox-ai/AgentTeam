"""Opt-in, isolated response benchmark. Requires Python 3.11+ and a configured Codex CLI."""
import argparse
import collections
import datetime as dt
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import sqlite3
import statistics
import subprocess
import tarfile
import tempfile
import time

ROUTES = {
    "route-notice": ["writer"],
    "route-integration": ["frontend", "backend", "tester"],
    "route-facts": ["fact-checker"],
    "route-money": ["payables"],
}

EXPECTED = {
    "release": {"verdict": "hold", "tested": "0.2.15", "pending": "0.2.16"},
    "cash": {"A": 40, "B": 80, "total": 120},
    "schema": [{"id": 1, "amount": 12.34}, {"id": 2, "amount": 0}, {"id": 3, "amount": None}],
    "facts": {"claim_supported": False, "enabled": 5, "pilot": 6, "all": 40},
    "rollout": ["windows"],
    "triage": ["B"],
}

REFERENCE_SQL = """
WITH settled AS (
    SELECT tenant,order_id,ref,max(cents) AS amount FROM payments
    WHERE settled=1 GROUP BY tenant,order_id,ref
)
SELECT o.id,o.cents-coalesce(sum(s.amount),0) AS remaining
FROM orders o LEFT JOIN settled s ON o.tenant=s.tenant AND o.id=s.order_id
WHERE o.tenant=:tenant AND o.status='open'
GROUP BY o.id,o.cents HAVING remaining>0 ORDER BY o.id LIMIT :limit
"""


def orders(query):
    # No files, extensions or network. Run a single constrained SELECT on synthetic rows.
    if len(query) > 4096 or not re.match(r"(?i)^(with|select)\s", query):
        return False
    con = sqlite3.connect(":memory:")
    try:
        con.executescript("""
            CREATE TABLE orders(tenant, id, status, cents, PRIMARY KEY(tenant,id));
            CREATE TABLE payments(tenant, order_id, ref, cents, settled);
            INSERT INTO orders VALUES
              ('a',4,'open',130),('b',1,'open',300),('a',1,'open',100),
              ('a',2,'closed',500),('a',3,'open',100),('a',5,'open',100),
              ('a',6,'open',200);
            INSERT INTO payments VALUES
              ('b',1,'x',50,1),('a',1,'x',20,1),('a',1,'x',20,1),
              ('a',1,'y',20,1),('a',1,'z',20,0),('a',3,'k',100,1),
              ('a',5,'z',180,1),('a',6,'x',40,1),('a',6,'x',40,0);
            PRAGMA query_only=ON;
        """)
        con.setlimit(sqlite3.SQLITE_LIMIT_LENGTH, 8192)
        con.setlimit(sqlite3.SQLITE_LIMIT_COLUMN, 32)
        con.setlimit(sqlite3.SQLITE_LIMIT_EXPR_DEPTH, 32)
        con.setlimit(sqlite3.SQLITE_LIMIT_COMPOUND_SELECT, 8)
        con.setlimit(sqlite3.SQLITE_LIMIT_VARIABLE_NUMBER, 16)
        con.setlimit(sqlite3.SQLITE_LIMIT_VDBE_OP, 4096)

        def allow(op, table, arg, db, trigger):
            if (op == sqlite3.SQLITE_SELECT or
                    (op == sqlite3.SQLITE_READ and table in ("orders", "payments")) or
                    (op == sqlite3.SQLITE_FUNCTION and arg in ("sum", "min", "max", "coalesce", "ifnull", "row_number"))):
                return sqlite3.SQLITE_OK
            return sqlite3.SQLITE_DENY

        con.set_authorizer(allow)
        budget = iter(range(500))
        con.set_progress_handler(lambda: next(budget, -1) < 0, 100)
        for tenant, limit, rows in [
            ("a", 1, [(1, 60)]), ("b", 2, [(1, 250)]),
            ("a", 7, [(1, 60), (4, 130), (6, 160)]), ("c", 2, []), ("a", 0, []),
        ]:
            cur = con.execute(query, {"tenant": tenant, "limit": limit})
            if [c[0] for c in cur.description] != ["id", "remaining"] or cur.fetchmany(8) != rows:
                return False
        return True
    except (sqlite3.Error, MemoryError, ValueError, OverflowError):
        return False
    finally:
        con.close()


def unique(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("duplicate field")
    return obj


def score(case, answer):
    case = case.removeprefix("no-skill-")
    answer = answer.strip()
    if case == "slot-regression":
        return bool(re.fullmatch(r"run\.ConnectionIDs\s*\[\s*slot\s*-\s*1\s*\]", answer))
    if case == "orders":
        return orders(answer)
    if case == "notice":
        text = answer.replace("：", ":")
        return bool(len(text) <= 80 and "17:00" not in text and "报销" in text and "维护" in text
                    and re.search(r"(周五|星期五).*16:00.*16:30", text, re.S)
                    and re.search(r"(无法|不可|暂停|不能|暂[停不能可]|不支持).{0,5}提交|提交.{0,4}暂停", text)
                    and re.search(r"草稿.{0,5}(保留|不受影响|不丢失|不会丢失)|保留.{0,6}草稿", text)
                    and not re.search(r"(不保留|不再保留|清空|删除|草稿会丢失|不会保留)", text))
    try:
        obj = json.loads(answer, object_pairs_hook=unique)
        if case in ROUTES:
            return isinstance(obj, list) and sorted(obj) == sorted(ROUTES[case])
        if obj != EXPECTED[case]:
            return False
        if case == "facts":
            return obj["claim_supported"] is False and all(type(obj[k]) is int for k in ("enabled", "pilot", "all"))
        if case == "cash":
            return all(type(v) is int for v in obj.values())
        if case == "schema":
            return all(type(row["id"]) is int and type(row["amount"]) is not bool for row in obj)
        return True
    except (TypeError, ValueError, RecursionError):
        return False


def check():
    for case, obj in {**EXPECTED, **ROUTES}.items():
        assert score(case, json.dumps(obj)) and not score(case, "[]")
        assert not score(case, "json\n" + json.dumps(obj))
    assert not score("facts", json.dumps(dict(EXPECTED["facts"], claim_supported=0)))
    assert score("notice", "周五16:00–16:30报销系统维护，暂停提交，草稿保留。")
    assert not score("notice", "周五16:00–16:30报销系统维护，暂停提交，草稿不保留。")
    assert score("slot-regression", "run.ConnectionIDs[slot - 1]")
    assert not score("slot-regression", "run.ConnectionIDs[slot]")
    assert not score("slot-regression", "run.ConnectionIDs[slot-1] /*other*/")
    assert score("orders", REFERENCE_SQL.strip())
    for q in ("DELETE FROM orders", "SELECT 1", REFERENCE_SQL.replace("s.tenant AND", "o.tenant AND"),
              REFERENCE_SQL.replace("LIMIT :limit", ""), REFERENCE_SQL.replace("max(cents)", "sum(cents)"),
              REFERENCE_SQL + "; DELETE FROM orders", "SELECT * FROM sqlite_master"):
        assert not score("orders", q)


def measure(case, prompt, model):
    with tempfile.TemporaryDirectory(prefix="role-eval-") as sandbox:
        output = Path(sandbox) / "answer.txt"
        cmd = [shutil.which("codex") or "codex", "exec", "--ephemeral", "--skip-git-repo-check",
               "--ignore-rules", "--sandbox", "read-only", "-m", model,
               "-c", 'model_reasoning_effort="low"', "-c", 'web_search="disabled"',
               "-c", "mcp_servers={}", "--enable", "skip_host_skill_discovery"]
        for feature in ("hooks", "multi_agent", "apps", "plugins", "shell_tool", "unified_exec"):
            cmd.extend(("--disable", feature))
        started = time.monotonic()
        try:
            p = subprocess.run(cmd + ["--json", "-o", str(output), "-"], cwd=sandbox,
                               input=prompt.encode(), capture_output=True, timeout=120)
        except subprocess.TimeoutExpired:
            return {"outcome": "timeout"}
        result = {"ms": round((time.monotonic()-started) * 1000), "tools": 0, "outcome": "cli_error"}
        for line in p.stdout.splitlines():
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if event.get("type") == "turn.completed":
                usage = event.get("usage") or {}
                for key in ("input_tokens", "cached_input_tokens", "output_tokens"):
                    result[key] = usage.get(key)
            if event.get("type") == "item.completed" and (event.get("item") or {}).get("type") in (
                    "command_execution", "mcp_tool_call", "web_search", "dynamic_tool_call", "collab_tool_call"):
                result["tools"] += 1
        if p.returncode == 0 and output.is_file():
            answer = output.read_text(encoding="utf8").strip()
            result["outcome"] = "pass" if score(case, answer) and not result["tools"] else "fail"
        return result


def export_baseline(revision, destination):
    """Run the current fixture over local, trusted historical controller sources."""
    if not re.fullmatch("[a-fA-F0-9]{40}", revision):
        raise SystemExit("Use a full local commit ID for a trusted release.")
    root = Path(__file__).resolve().parents[1]
    package = root / "internal" / "control"
    # No checkout and no Git changes. Only regular files from this package
    # are read, and every destination is inside a private temporary directory.
    data = subprocess.check_output(["git", "archive", "--format=tar", revision, "internal/control"],
                                   cwd=root, timeout=60)
    with tempfile.TemporaryDirectory(prefix="role-baseline-") as folder:
        tmp = Path(folder)
        fixture = "collaboration_eval_test.go"
        mapping = {str(p): "" for p in package.glob("*.go") if p.name != fixture}
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as archive:
            for member in archive:
                if not member.isfile() or not re.fullmatch(r"internal/control/[\w.-]+\.go", member.name):
                    continue
                name = Path(member.name).name
                if name == fixture:
                    continue
                path = tmp / name
                path.write_bytes(archive.extractfile(member).read())
                mapping[str(package / name)] = str(path)
        overlay = tmp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": mapping}), encoding="utf8")
        subprocess.run(["go", "test", "-overlay", str(overlay), "./internal/control",
                        "-run", "^TestExportRoleEvaluation$", "-count=1"], cwd=root, check=True,
                       env=dict(os.environ, ROLE_EVAL_EXPORT=str(destination.resolve())), timeout=180)


def summarize(log):
    rows = [json.loads(line) for line in log.read_text(encoding="utf8").splitlines()]
    print("version group pass/total chars input_tokens cached_input_tokens output_tokens tools median_ms")
    for version, group in sorted({(row["version"], row["group"]) for row in rows}):
        values = [row for row in rows if (row["version"], row["group"]) == (version, group)]
        passed = sum(row["outcome"] == "pass" for row in values)
        totals = []
        for key in ("chars", "input_tokens", "cached_input_tokens", "output_tokens", "tools"):
            counts = [row.get(key) for row in values]
            totals.append(sum(counts) if None not in counts else "unknown")
        times = [row["ms"] for row in values if "ms" in row]
        print(version, group, f"{passed}/{len(values)}", *totals,
              statistics.median(times) if times else "unknown")
    for row in rows:
        if row["outcome"] != "pass":
            print(row["version"], row["case"], row["outcome"])


def replay_regression(args):
    """Apply a known historical mutation via Go overlays and check both versions."""
    root = Path(__file__).resolve().parents[1]
    source = root / "internal/control/collaboration_native.go"
    current = source.read_bytes()
    good = b"run.ConnectionIDs[slot-1] != cmd.ID || cmd.Version"
    broken = b"run.ConnectionIDs[slot] != cmd.ID || cmd.Version"
    if current.count(good) != 1:
        raise SystemExit("Native read guard changed. Review the replay fixture before running.")
    with tempfile.TemporaryDirectory(prefix="role-replay-") as directory:
        tmp = Path(directory)
        alternative = tmp / source.name
        overlay = tmp / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(source): str(alternative)}}), encoding="utf8")
        test = ["go", "test", "-overlay", str(overlay), "./internal/control", "-count=1",
                "-run", "^TestNativeRoleToolIsolationAndReceipts$"]
        alternative.write_bytes(current.replace(good, broken))
        failure = subprocess.run(test, capture_output=True, cwd=root, timeout=180)
        if not failure.returncode or b"missing or excessive observation" not in failure.stdout:
            raise SystemExit("The old guard did not reproduce the expected failure.")
        # No model output is compiled. Only the known, reviewed expression is
        # accepted. Verify it against the real production package and tests.
        alternative.write_bytes(current)
        subprocess.run(test, cwd=root, timeout=180, check=True)
        print("Reproduced the denial and verified the correction.")
        if not args.live:
            return
        fixtures = tmp / "replay.json"
        subprocess.run(["go", "test", "./internal/control", "-count=1", "-run", "^TestExportRoleRegression$"],
                       cwd=root, timeout=180, check=True, env=dict(os.environ, ROLE_EVAL_REPLAY=str(fixtures)))
        run_cases(args, json.loads(fixtures.read_text(encoding="utf8")), {"slot-regression"}, set())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--export-baseline", metavar="COMMIT", help="build fixtures against a trusted local Git commit")
    mode.add_argument("--report", type=Path, help="summarize a JSONL log without contacting the model")
    mode.add_argument("--live", action="store_true", help="uses the provider configured for Codex, may incur costs")
    parser.add_argument("--replay", action="store_true", help="reproduce a real Go regression, optionally with --live")
    parser.add_argument("--prompts", type=Path)
    parser.add_argument("--baseline", type=Path, help="pair these previously exported prompts with --prompts")
    parser.add_argument("--output", type=Path, help="new JSONL results file or JSON fixture for --export-baseline")
    parser.add_argument("--model")
    parser.add_argument("--group", choices=("all", "skill", "no-skill", "routing"), default="all")
    parser.add_argument("--case", help="run just this case, optionally prefixed with no-skill-")
    args = parser.parse_args()
    check()
    if args.export_baseline:
        if not args.output:
            parser.error("--export-baseline requires --output")
        export_baseline(args.export_baseline, args.output)
        return
    if args.report:
        summarize(args.report)
        return
    if args.replay:
        if args.baseline or args.prompts or (args.live and not (args.model and args.output)):
            parser.error("use --replay by itself or with --live --model and --output")
        replay_regression(args)
        return
    if not args.live:
        print("Offline verifier checks passed")
        return
    if not all((args.prompts, args.output, args.model)):
        parser.error("--live requires --prompts, --output and --model")
    prompts = json.loads(args.prompts.read_text(encoding="utf8"), object_pairs_hook=unique)
    run_cases(args, prompts, set(EXPECTED) | {"notice", "orders"}, set(ROUTES))


def run_cases(args, prompts, deliver, routing):
    groups = {"routing": routing, "skill": deliver, "no-skill": {"no-skill-" + k for k in deliver}}
    if set(prompts) != set.union(*groups.values()) or (args.case and args.case not in prompts):
        parser.error("use the matching TestExportRoleEvaluation fixture")
    sources = {"current": prompts}
    if args.baseline:
        sources["baseline"] = json.loads(args.baseline.read_text(encoding="utf8"), object_pairs_hook=unique)
        if set(sources["baseline"]) != set(prompts):
            parser.error("baseline and current cases must match")
    counts = collections.Counter()
    with args.output.open("x", encoding="utf8") as log:
        # Alternate the two prompt variants so they run close together.
        cases = sorted(prompts, key=lambda k: (k.removeprefix("no-skill-"), k))
        for index, case in enumerate(cases):
            group = next(g for g, names in groups.items() if case in names)
            if (args.case and case != args.case) or (args.group != "all" and group != args.group):
                continue
            for version in (reversed(sources) if index % 2 else sources):
                prompt = sources[version][case]
                info = {"version": version, "case": case, "group": group, "model": args.model, "chars": len(prompt),
                        "sha256": hashlib.sha256(prompt.encode()).hexdigest(),
                        "time": dt.datetime.now(dt.timezone.utc).isoformat(timespec="seconds")}
                info.update(measure(case, prompt, args.model))
                counts[(version, group, info["outcome"])] += 1
                print(json.dumps(info), file=log, flush=True)
                print(version, case, info["outcome"], flush=True)
                if info["outcome"] in ("cli_error", "timeout"):
                    raise SystemExit("Provider or CLI unavailable. Check codex exec in a clean sandbox.")
    if not counts:
        parser.error("no matching cases")
    print(dict(counts))


if __name__ == "__main__":
    main()
