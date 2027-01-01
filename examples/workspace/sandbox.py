"""Loopback-only delegation lab. Trusted local workers, no external side effects."""
import argparse
import fcntl
import json
import os
from pathlib import Path
import subprocess
import sys
import time
from urllib.parse import urlsplit

from client import Assignment

ACTIVE = {"TASK_STATE_QUEUED", "TASK_STATE_RUNNING", "TASK_STATE_PENDING"}


def save(path, state):
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(state))
    tmp.replace(path)


def run(assignment, path, calls=3, depth=2, seconds=15, scenario="normal"):
    """The only authority stays in the parent. No child receives a token or source IDs."""
    if urlsplit(assignment.base).hostname not in {"127.0.0.1", "localhost", "::1"}:
        raise PermissionError("Requires isolated loopback service")
    if not (1 <= calls <= 8 and 1 <= depth <= 4 and 0 < seconds <= 60):
        raise ValueError("Invalid budget")
    with path.with_suffix(".lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        state = json.loads(path.read_text()) if path.exists() else None
        if state and state["task"] != assignment.id:
            raise PermissionError("Different parent")
        if state and state["status"] != "running":
            return state
        if not state:
            until = time.time() + seconds
            assignment.deadline = time.monotonic() + seconds
            parent = assignment.snapshot()
            state = dict(task=assignment.id, run=parent["run"], version=parent["version"],
                         until=until, calls=calls, depth=depth, status="running",
                         scope=[assignment.base, parent["agentId"], parent["conversationId"], parent["messageId"]],
                         children=[dict(agent=role, status="waiting") for role in ("outline", "review")])
            save(path, state)

        assignment.deadline = time.monotonic() + min(seconds, state["until"] - time.time())

        def stop(reason):
            state["status"] = reason
            for item in state["children"]:
                if item["status"] in ("waiting", "running"):
                    item["status"] = reason
            save(path, state)
            return state

        def check():
            if time.monotonic() >= assignment.deadline:
                return "timeout"
            p = assignment.snapshot()
            if [assignment.base, p["agentId"], p["conversationId"], p["messageId"]] != state["scope"]:
                return "scope"
            if p["state"] not in ACTIVE or p["run"] != state["run"] or p["version"] != state["version"]:
                return "cancelled" if p["state"] == "TASK_STATE_CANCELLED" else "parent_changed"
            if time.time() >= state["until"]:
                return "timeout"
            return None

        try:
            for index, child in enumerate(state["children"]):
                if child["status"] == "done":
                    continue
                reason = check()
                if reason:
                    return stop(reason)
                if index >= state["depth"]:
                    return stop("depth")
                if not state["calls"]:
                    return stop("budget")
                if index == 0:
                    snapshot, text = assignment.source()
                    if snapshot["version"] != state["version"]:
                        return stop("parent_changed")
                    payload = {"text": text}
                else:
                    payload = {"words": state["children"][0]["words"]}
                # Charge before launch. A lost worker cannot reset the budget on restart.
                state["calls"] -= 1
                child["status"] = "running"
                save(path, state)
                if scenario == "interrupt":
                    raise InterruptedError("Reserved a call. Resume without the fault flag.")
                with subprocess.Popen(
                    [sys.executable, "-I", str(Path(__file__).with_name("worker.py")), child["agent"], scenario],
                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, stderr=subprocess.DEVNULL,
                    env={}, cwd=path.parent
                ) as proc:
                    data = json.dumps(payload)
                    try:
                        while True:
                            remaining = assignment.deadline - time.monotonic()
                            if remaining <= 0:
                                return stop("timeout")
                            try:
                                output, _ = proc.communicate(data, timeout=min(remaining, .25))
                                break
                            except subprocess.TimeoutExpired:
                                data = None
                                reason = check()
                                if reason:
                                    return stop(reason)
                    finally:
                        if proc.poll() is None:
                            proc.kill()
                if proc.returncode:
                    return stop("failed")
                reason = check()
                if reason:
                    return stop(reason)
                result = json.loads(output)
                if result.get("next") in [x["agent"] for x in state["children"][:index+1]]:
                    return stop("cycle")
                if index == 0:
                    if result.get("next") != "review" or type(result.get("words")) is not int:
                        return stop("scope")
                    child["words"] = result["words"]
                elif result != {"accepted": True}:
                    return stop("scope")
                child["status"] = "done"
                save(path, state)
        except TimeoutError:
            return stop("timeout")
        except PermissionError:
            return stop("denied")
        return stop("done")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    parser.add_argument("journal", type=Path)
    parser.add_argument("--scenario", choices=["normal", "cycle", "delay", "interrupt", "expand"], default="normal")
    parser.add_argument("--calls", type=int, default=3)
    parser.add_argument("--depth", type=int, default=2)
    parser.add_argument("--seconds", type=float, default=15)
    options = parser.parse_args()
    try:
        result = run(Assignment(), options.journal.resolve(), options.calls, options.depth,
                     options.seconds, options.scenario)
        print(json.dumps({"status": result["status"], "children": result["children"]}))
    except InterruptedError:
        sys.exit("Interrupted. Resume with the same journal.")
