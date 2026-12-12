"""Publish a portable template from a GitHub issue. Issue input is always data."""
import base64
import json
import os
from pathlib import Path
import re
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
    for member in members:
        require(isinstance(member, dict) and set(member) <= {"profile", "count", "model_selection", "execution_mode"}, "Invalid team member.")
        p = member.get("profile", {})
        require(set(p) <= {"id", "version", "role", "name", "prompt"} and text(p.get("id"), 80), "Invalid member profile.")
        profile(p)
    graph = doc.get("workflow", {})
    require(isinstance(graph, dict) and set(graph) <= {"tasks", "gates"}, "Invalid workflow.")
    for field in ("tasks", "gates"):
        nodes = graph.get(field, [])
        require(isinstance(nodes, list) and len(nodes) <= 12 and all(isinstance(n, dict) and text(n.get("id"), 80) for n in nodes), "Invalid workflow nodes.")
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
    except (ValueError, TypeError, AttributeError, RecursionError):
        send(f"/issues/{number}/comments", {"body": "Please submit a new template issue with the exported JSON as its body. 模板格式无效，请使用导出的 JSON 重新提交。"}, "POST")
        return
    doc["github_author"] = issue["user"]["login"]
    slug = re.sub("[^a-z0-9]+", "-", doc["name"].lower()).strip("-")[:60] or "template"
    path = f"community/{directory}/{number}-{slug}.json"
    content = (json.dumps(doc, ensure_ascii=False, indent=2) + "\n").encode()
    result = send("/contents/" + path, {"message": f"Publish community template from issue #{number}",
                  "content": base64.b64encode(content).decode()}, "PUT")
    send(f"/issues/{number}/comments", {"body": "Published / 已发布 · " + result["content"]["html_url"]}, "POST")
    send(f"/issues/{number}", {"state": "closed"}, "PATCH")


if __name__ == "__main__":
    publish()
