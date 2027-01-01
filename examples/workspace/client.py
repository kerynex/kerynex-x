"""Task-bound Connect JSON client for Python 3.9+. No model or local token store."""
import json
import socket
import os
from pathlib import Path
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import build_opener, HTTPRedirectHandler, Request


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class Assignment:
    def __init__(self, task=None):
        self.base = os.environ["KERYNEX_SERVER"].rstrip("/")
        self.secret = os.environ["KERYNEX_TOKEN"]
        self.id = str(task or os.environ["KERYNEX_TASK_ID"])
        u = urlsplit(self.base)
        if not u.hostname or u.username or u.password or u.query or u.fragment or not (
            u.scheme == "https" or u.scheme == "http" and u.hostname in ("127.0.0.1", "localhost", "::1")
        ):
            raise ValueError("Use HTTPS or a loopback server")
        if not self.secret.startswith("kxa_") or not self.id.isdecimal() or int(self.id) <= 0:
            raise ValueError("Dedicated agent token and task ID required")
        self.http = build_opener(NoRedirect)
        self.deadline = None

    def _rpc(self, method, body):
        req = Request(self.base + "/api.v1." + method, json.dumps(body).encode(), headers={
            "Content-Type": "application/json", "Connect-Protocol-Version": "1",
            "Authorization": "Bearer " + self.secret})
        timeout = 6 if self.deadline is None else min(6, self.deadline - time.monotonic())
        if timeout <= 0:
            raise TimeoutError("Task deadline elapsed")
        try:
            with self.http.open(req, timeout=timeout) as res:
                return json.load(res)
        except HTTPError as e:
            raise PermissionError(f"{method} rejected ({e.code})") from None
        except socket.timeout:
            raise TimeoutError("Request timed out") from None
        except URLError:
            raise ConnectionError("Transport unavailable") from None

    def snapshot(self):
        task = self._rpc("TaskService/GetTask", {"taskId": self.id})["task"]
        if task["taskId"] != self.id:
            raise PermissionError("Wrong assignment")
        return task

    def _recheck(self, expected):
        current = self.snapshot()
        if any(current[k] != expected[k] for k in (
                "state", "version", "agentId", "ownerId", "conversationId", "messageId")):
            raise PermissionError("Assignment changed")

    def _receipt(self, t, row):
        return (row.get("conversationId") == t["conversationId"] and
                row.get("threadRootId") == t["messageId"] and
                row.get("senderId") == t["agentId"] and row.get("clientMessageId") == self.id)

    def source(self):
        t = self.snapshot()
        if t["state"] not in ("TASK_STATE_QUEUED", "TASK_STATE_RUNNING", "TASK_STATE_PENDING"):
            raise PermissionError("Inactive assignment")
        target = {key: t[key] for key in ("conversationId", "messageId")}
        m = self._rpc("MessageService/GetMessage", target)["message"]
        if any(m.get(k) != v for k, v in target.items()) or m["senderId"] != t["ownerId"]:
            raise PermissionError("Wrong source")
        text = m["body"].get("text", {}).get("text")
        if not text:
            raise PermissionError("A shared text message is required")
        self._recheck(t)
        return t, text

    def thread(self):
        t, text = self.source()
        rows = self._rpc("MessageService/GetThreadHistory", {
            "conversationId": t["conversationId"], "threadRootId": t["messageId"], "limit": 20})
        root = rows.get("root", {})
        if any(root.get(k) != t[k] for k in ("conversationId", "messageId")):
            raise PermissionError("Root denied")
        self._recheck(t)
        return text, [(r["messageId"], r["body"]["text"]["text"]) for r in rows.get("replies", [])
                      if self._receipt(t, r) and r.get("body", {}).get("text", {}).get("text")]

    def follow(self, after=0):
        while True:
            result = self._rpc("TaskService/GetTask", {"taskId": self.id, "afterVersion": str(after)})
            for e in result.get("events", []):
                if int(e["version"]) != after + 1:
                    raise RuntimeError("Event gap")
                after += 1
                yield after, e["state"]
            if not result.get("hasMore"):
                if result["task"]["state"] not in ("TASK_STATE_QUEUED", "TASK_STATE_RUNNING",
                                                    "TASK_STATE_PENDING", "TASK_STATE_APPROVED"):
                    return
                time.sleep(2)

    def _prior_reply(self, t):
        query = {"conversationId": t["conversationId"], "threadRootId": t["messageId"], "limit": 100}
        for _ in range(10):
            page = self._rpc("MessageService/GetThreadHistory", query)
            root = page.get("root", {})
            if any(root.get(k) != t[k] for k in ("conversationId", "messageId")):
                raise PermissionError("Expected an authorized thread root")
            self._recheck(t)
            rows = page.get("replies", [])
            for row in rows:
                if self._receipt(t, row):
                    return row["messageId"]
            if not page.get("hasMore"):
                return None
            if not rows:
                raise RuntimeError("Cannot reconcile an incomplete page")
            query["beforeMessageId"] = rows[-1]["messageId"]
        raise RuntimeError("Cannot reconcile the full thread")

    def reply(self):
        if os.environ.get("KERYNEX_REPLY") != "1":
            raise PermissionError("Replies disabled")
        t, text = self.source()
        directory = Path(os.environ["KERYNEX_STATE_DIR"])
        if not directory.is_absolute():
            raise ValueError("Use a private absolute state directory")
        directory = directory / ".kerynex-replies"
        directory.mkdir(mode=0o700, exist_ok=True)
        marker = directory / self.id
        # Both adapters use exclusive creation before sending. An uncertain reply
        # is reconciled from thread history, never retried automatically.
        previous = self._prior_reply(t)
        if previous:
            return previous
        try:
            marker.mkdir(mode=0o700)
        except FileExistsError:
            raise RuntimeError("Uncertain reply. Inspect the thread before retrying.") from None
        return self._rpc("MessageService/SendMessage", {
            "conversationId": t["conversationId"], "replyToMessageId": t["messageId"],
            "clientMessageId": self.id, "body": {"type": "MESSAGE_TYPE_TEXT",
            "text": {"text": f"Reviewed {len(text)} characters."}}})["messageId"]


if __name__ == "__main__":
    import sys
    task = Assignment()
    if "--watch" in sys.argv:
        for version, state in task.follow():
            print(version, state, flush=True)
    else:
        info, content = task.source()
        print("source", info["messageId"], "characters", len(content))
        if "--reply" in sys.argv:
            print("reply", task.reply())
