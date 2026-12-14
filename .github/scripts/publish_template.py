"""Publish a portable template from a GitHub issue. Issue input is always data."""
import base64
import json
import os
from pathlib import Path
import re
from graphlib import CycleError, TopologicalSorter
from urllib.request import Request, urlopen

ROLES = {"coordinator", "analyst", "implementer", "reviewer", "tester", "writer", "custom"}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def text(value, limit):
    return isinstance(value, str) and value.strip() and len(value.encode()) <= limit


def profile(doc):
    require(doc.get("role") in ROLES and text(doc.get("name"), 240)
            and text(doc.get("prompt"), 16000), "Check the role, name and prompt.")


def identifier(value):
    return isinstance(value, str) and re.fullmatch("[A-Za-z0-9_-]{1,100}", value)


def number(value, low, high):
    return type(value) is int and low <= value <= high


def workflow(graph, workers):
    require(isinstance(graph, dict) and set(graph) <= {"tasks", "gates"}, "Invalid workflow.")
    tasks, gates = graph.get("tasks"), graph.get("gates") or []
    for nodes, minimum in ((tasks, 1), (gates, 0)):
        require(isinstance(nodes, list) and minimum <= len(nodes) <= 12
                and all(isinstance(n, dict) and identifier(n.get("id")) for n in nodes)
                and len({n["id"] for n in nodes}) == len(nodes), "Invalid or duplicate workflow ID.")
    ids = {t["id"] for t in tasks}
    sources, repairs = {}, set()
    for gate in gates:
        require(set(gate) <= {"id", "kind", "title", "source_task_id", "repair_task_id", "max_attempts"}
                and gate.get("kind") in {"decision", "condition", "loop"} and text(gate.get("title"), 300)
                and gate.get("source_task_id") in ids, "Invalid checkpoint.")
        source, repair = gate["source_task_id"], gate.get("repair_task_id")
        sources[gate["id"]] = source
        if gate["kind"] == "loop":
            require(repair in ids and repair != source and repair not in repairs
                    and number(gate.get("max_attempts"), 1, 5), "Invalid repair loop.")
            repairs.add(repair)
        else:
            require(not repair and gate.get("max_attempts", 0) == 0, "Unexpected repair fields.")
    allowed = {"id", "title", "role", "profile_id", "execution_mode", "criteria", "dependencies",
               "dependency_mode", "gate_dependencies", "required_files", "required_fields",
               "reviewers", "child_team", "sign_mode"}
    order = TopologicalSorter()
    for task in tasks:
        ref = task.get("profile_id") or task.get("role")
        require(set(task) <= allowed and text(task.get("title"), 300) and ref in workers
                and task.get("role") == workers[ref]["profile"]["role"], "Unknown role or task field.")
        require(task.get("execution_mode", "") in {"", "workspace", "response"}
                and not (workers[ref].get("assistant_cli") and task.get("execution_mode") == "workspace"),
                "Invalid task execution mode.")
        deps, branches = task.get("dependencies", []), task.get("gate_dependencies", [])
        require(isinstance(deps, list) and set(deps) <= ids and isinstance(branches, list),
                "Unknown task dependency.")
        edges = set(deps)
        for branch in branches:
            require(isinstance(branch, dict) and set(branch) == {"gate_id", "outcome"}
                    and branch["gate_id"] in sources and branch["outcome"] in {"pass", "fail"},
                    "Unknown checkpoint or outcome.")
            edges.add(sources[branch["gate_id"]])
        order.add(task["id"], *edges)
    try:
        order.prepare()
    except CycleError as error:
        raise ValueError("Cyclic dependencies. Use a bounded repair loop.") from error


def validate(doc):
    require(isinstance(doc, dict) and text(doc.get("name"), 240), "A template needs a name.")
    if doc.get("format") == "agentteam.role.v1":
        require(set(doc) <= {"format", "role", "name", "prompt"}, "Use the portable role export.")
        profile(doc)
        return "roles"
    require(doc.get("format") == "agentteam.team.v1", "Use the portable team or role format.")
    require(set(doc) <= {"format", "name", "members", "workflow", "allow_additional_roles",
                         "task_timeout_minutes", "failure_retries"}, "Use the portable team export.")
    members = doc.get("members")
    require(isinstance(members, list) and 1 <= len(members) <= 13, "Check team members.")
    require(number(doc.get("task_timeout_minutes", 0), 0, 1440) and number(doc.get("failure_retries", 0), 0, 5)
            and isinstance(doc.get("allow_additional_roles", False), bool), "Invalid team settings.")
    seen, workers = set(), {}
    coordinator = False
    for member in members:
        require(isinstance(member, dict) and set(member) <= {"profile", "count", "model_selection", "execution_mode", "assistant_cli"}, "Invalid team member.")
        # Older clients included private device model choices in otherwise portable JSON.
        member.pop("model_selection", None)
        require(number(member.get("count", 0), 0, 12) and member.get("execution_mode", "") in {"", "workspace", "response"},
                "Invalid member count or execution mode.")
        if "assistant_cli" in member:
            require(member["assistant_cli"] in {"claude", "gemini", "muse", "qwen", "deepseek", "glm"}
                    and member.get("execution_mode") != "workspace", "Invalid text assistant.")
        p = member.get("profile", {})
        require(set(p) <= {"id", "version", "role", "name", "prompt"} and identifier(p.get("id")) and p["id"] not in seen, "Invalid member profile.")
        require(number(p.get("version"), 1, 2**31 - 1), "Missing role version.")
        require(not member.get("assistant_cli") or p.get("role") != "coordinator", "Coordinator requires Codex.")
        profile(p)
        seen.add(p["id"])
        if p["role"] == "coordinator":
            require(not coordinator and member.get("count", 0) <= 1 and not member.get("execution_mode"),
                    "Invalid coordinator.")
            coordinator = True
        else:
            workers[p["id"]] = member
    require(1 <= sum(max(1, m.get("count", 0)) for m in workers.values()) <= 12, "Invalid team size.")
    if "workflow" in doc:
        workflow(doc["workflow"], workers)
    return "teams"


def publish():
    issue = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text())["issue"]
    number = int(issue["number"])
    base = "https://api.github.com/repos/" + os.environ["GITHUB_REPOSITORY"]
    headers = {"Authorization": "Bearer " + os.environ["GITHUB_TOKEN"],
               "Accept": "application/vnd.github+json", "Content-Type": "application/json"}

    def send(path, data, method):
        request = Request(base + path, data=json.dumps(data).encode(), headers=headers, method=method)
        with urlopen(request, timeout=30) as response:
            return json.load(response)

    try:
        body = issue.get("body") or ""
        require(len(body.encode()) <= 512 * 1024, "Template too large.")
        doc = json.loads(body)
        directory = validate(doc)
        doc["github_author"] = issue["user"]["login"]
        content = (json.dumps(doc, ensure_ascii=False, indent=2, allow_nan=False) + "\n").encode()
        require(len(content) <= 512 * 1024, "Published template too large.")
    except (ValueError, TypeError, AttributeError, RecursionError):
        send(f"/issues/{number}/comments", {"body": "Please submit a new template issue with the exported JSON as its body. 模板格式无效，请使用导出的 JSON 重新提交。"}, "POST")
        return
    slug = re.sub("[^a-z0-9]+", "-", doc["name"].lower()).strip("-")[:60] or "template"
    path = f"community/{directory}/{number}-{slug}.json"
    result = send("/contents/" + path, {"message": f"Publish community template from issue #{number}",
                  "content": base64.b64encode(content).decode()}, "PUT")
    send(f"/issues/{number}/comments", {"body": "Published / 已发布 · " + result["content"]["html_url"]}, "POST")
    send(f"/issues/{number}", {"state": "closed"}, "PATCH")


if __name__ == "__main__":
    publish()
