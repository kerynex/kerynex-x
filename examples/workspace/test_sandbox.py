import tempfile
import unittest
from pathlib import Path
from sandbox import run


class Parent:
    id = "41"
    base = "http://localhost"
    status = "TASK_STATE_RUNNING"

    def snapshot(self):
        return dict(run=1, version="3", agentId=9, conversationId="2", messageId="5", state=self.status)

    def source(self):
        return self.snapshot(), "Three sample words"


class DelegationTest(unittest.TestCase):
    def test_limits(self):
        for reason, args in [("done", {}), ("scope", {"scenario": "expand"}),
                             ("budget", {"calls": 1}), ("depth", {"depth": 1}),
                             ("cycle", {"scenario": "cycle"}), ("timeout", {"seconds": .05, "scenario": "delay"})]:
            with self.subTest(reason=reason), tempfile.TemporaryDirectory() as d:
                file = Path(d)/"state.json"
                state = run(Parent(), file, **args)
                self.assertEqual(reason, state["status"])
                self.assertEqual(state, run(Parent(), file))
                self.assertNotIn("sample", file.read_text())
                self.assertTrue(all(c["status"] not in ("running", "waiting") for c in state["children"]))

    def test_resume(self):
        for cancel in (False, True):
            with tempfile.TemporaryDirectory() as d:
                parent, path = Parent(), Path(d)/"state.json"
                with self.assertRaises(InterruptedError):
                    run(parent, path, scenario="interrupt")
                if cancel:
                    parent.status = "TASK_STATE_CANCELLED"
                end = run(parent, path, calls=8)
                self.assertEqual("cancelled" if cancel else "done", end["status"])
                self.assertEqual(2 if cancel else 0, end["calls"])
