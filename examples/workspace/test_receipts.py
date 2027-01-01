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

    def source(self):
        return {"agentId": 3, "messageId": "5", "conversationId": "1"}, "text"

    def _rpc(self, method, body):
        if method == "MessageService/GetThreadHistory":
            return {"root": {"messageId": "5"}, "replies": self.history}
        if method != "MessageService/SendMessage":
            raise AssertionError(method)
        self.sent += 1
        self.history.append({"senderId": 3, "clientMessageId": body["clientMessageId"], "messageId": "7"})
        return {"messageId": "7"}


class ReceiptTest(unittest.TestCase):
    def test_reconcile_earlier_adapter_reply_without_local_marker(self):
        task = ReceiptTask()
        task.history = [{"senderId": 4, "clientMessageId": "10", "messageId": "6"},
                        {"senderId": 3, "clientMessageId": "10", "messageId": "7"}]
        with tempfile.TemporaryDirectory() as folder, patch.dict(
                os.environ, KERYNEX_STATE_DIR=folder, KERYNEX_REPLY="1"):
            self.assertEqual("7", task.reply())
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
