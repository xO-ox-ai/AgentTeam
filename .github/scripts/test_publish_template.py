"""Offline checks for community issue payloads. No GitHub token or network is needed."""
import json
from pathlib import Path
import unittest

from publish_template import validate


COMMUNITY = Path(__file__).resolve().parents[2] / "community"


def submission(path):
    doc = json.loads(path.read_text(encoding="utf-8"))
    doc.pop("github_author", None)  # Populated by the publishing workflow.
    return doc


class CommunityTemplates(unittest.TestCase):
    def setUp(self):
        self.team = submission(COMMUNITY / "teams" / "meeting-handoff.json")

    def test_samples(self):
        for path in COMMUNITY.glob("*/*.json"):
            with self.subTest(path=path):
                self.assertEqual(validate(submission(path)), path.parent.name)

    def test_portable_assistant(self):
        member = next(m for m in self.team["members"] if m["profile"]["role"] != "coordinator")
        member["assistant_cli"] = "gemini"
        member["model_selection"] = {"instanceId": "local"}
        self.assertEqual(validate(self.team), "teams")
        self.assertNotIn("model_selection", member)
        member["execution_mode"] = "workspace"
        with self.assertRaises(ValueError):
            validate(self.team)

    def test_invalid_workflows(self):
        for key, value in (("dependencies", ["missing"]), ("gate_dependencies", [{"gate_id": "missing", "outcome": "pass"}]),
                           ("device_id", "local"), ("thread_id", "local"), ("profile_id", "missing")):
            with self.subTest(field=key), self.assertRaises(ValueError):
                team = submission(COMMUNITY / "teams" / "meeting-handoff.json")
                team["workflow"]["tasks"][0][key] = value
                validate(team)

    def test_cycle(self):
        steps = self.team["workflow"]["tasks"]
        steps[0]["dependencies"] = [steps[1]["id"]]
        steps[1]["dependencies"] = [steps[0]["id"]]
        with self.assertRaises(ValueError):
            validate(self.team)

    def test_duplicate_member(self):
        self.team["members"].append(self.team["members"][0])
        with self.assertRaises(ValueError):
            validate(self.team)


if __name__ == "__main__":
    unittest.main()
