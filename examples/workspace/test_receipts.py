import os
import tempfile
import unittest
from unittest.mock import patch

from client import Assignment


class ReceiptTask(Assignment):
    def __init__(self):
        self.id = "10"
        self.history = []
        self.sent = 0
        self.cancel = False
        self.task = dict(agentId=3, ownerId=4, messageId="5", conversationId="1",
                         version="1", state="TASK_STATE_RUNNING", taskId=self.id)

    def receipt(self, sender=3, client="10", root="5"):
        return dict(senderId=sender, clientMessageId=client, messageId="7",
                    conversationId="1", threadRootId=root, body={"text": {"text": "receipt"}})

    def _rpc(self, method, body):
        if method == "TaskService/GetTask":
            return {"task": self.task.copy()}
        root = dict(senderId=4, conversationId="1", messageId="5", body={"text": {"text": "text"}})
        if method == "MessageService/GetMessage":
            return {"message": root}
        if method == "MessageService/GetThreadHistory":
            if self.cancel:
                self.task.update(state="TASK_STATE_CANCELLED", version="2")
            return {"root": root, "replies": self.history}
        if method != "MessageService/SendMessage":
            raise AssertionError(method)
        self.sent += 1
        self.history.append(self.receipt(client=body["clientMessageId"]))
        return {"messageId": "7"}


class ReceiptTest(unittest.TestCase):
    def test_reconcile_earlier_adapter_reply_without_local_marker(self):
        task = ReceiptTask()
        task.history = [task.receipt(sender=4), task.receipt(client="11"), task.receipt(root="6"), task.receipt()]
        self.assertEqual(("text", [("7", "receipt")]), task.thread())
        with tempfile.TemporaryDirectory() as folder, patch.dict(
                os.environ, KERYNEX_STATE_DIR=folder, KERYNEX_REPLY="1"):
            self.assertEqual("7", task.reply())
            self.assertEqual(0, task.sent)

    def test_cancel_during_history(self):
        with tempfile.TemporaryDirectory() as folder, patch.dict(
                os.environ, KERYNEX_STATE_DIR=folder, KERYNEX_REPLY="1"):
            for method in ("thread", "reply"):
                task = ReceiptTask()
                task.cancel = True
                with self.assertRaises(PermissionError):
                    getattr(task, method)()
                self.assertEqual(0, task.sent)

    def test_uncertain_send_blocks_retry_until_visible(self):
        task = ReceiptTask()
        with tempfile.TemporaryDirectory() as folder, patch.dict(
                os.environ, KERYNEX_STATE_DIR=folder, KERYNEX_REPLY="1"):
            self.assertEqual("7", task.reply())
            restarted = ReceiptTask()
            with self.assertRaisesRegex(RuntimeError, "Uncertain reply"):
                restarted.reply()
            restarted.history = task.history
            self.assertEqual("7", restarted.reply())
            self.assertEqual(0, restarted.sent)
