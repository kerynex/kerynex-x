import assert from "node:assert/strict";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

test("limit thread reads and recheck before sending", async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "receipts-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  Object.assign(process.env, {
    KERYNEX_TASK_ID: "10",
    KERYNEX_SERVER: "http://127.0.0.1",
    KERYNEX_TOKEN: "kxa_" + "fixture",
    KERYNEX_REPLY: "1",
    KERYNEX_STATE_DIR: directory,
  });
  const { thread, reply } = await import("./client.ts");
  const task = {
    agentId: 3,
    ownerId: 4,
    messageId: "5",
    conversationId: "1",
    taskId: "10",
    version: "1",
    state: "TASK_STATE_RUNNING",
  };
  const root = {
    senderId: 4,
    messageId: "5",
    conversationId: "1",
    body: { text: { text: "root" } },
  };
  const receipt = {
    ...root,
    senderId: 3,
    messageId: "7",
    threadRootId: "5",
    clientMessageId: "10",
    body: { text: { text: "receipt" } },
  };
  let cancel = false;
  let sent = 0;
  t.mock.method(globalThis, "fetch", async (url: string) => {
    switch (url.split("/").at(-1)) {
      case "GetTask":
        return Response.json({ task });
      case "GetMessage":
        return Response.json({ message: root });
      case "GetThreadHistory":
        if (cancel) {
          task.state = "TASK_STATE_CANCELLED";
          task.version = "2";
          return Response.json({ root });
        }
        return Response.json({
          root,
          replies: [
            { ...receipt, senderId: 4 },
            { ...receipt, clientMessageId: "11" },
            { ...receipt, threadRootId: "8" },
            receipt,
          ],
        });
      case "SendMessage":
        sent++;
        return Response.json({ messageId: "8" });
      default:
        throw Error("Unexpected request");
    }
  });
  assert.deepEqual((await thread()).replies, [{ id: "7", text: "receipt" }]);
  assert.deepEqual(await reply(), { messageId: "7" });
  cancel = true;
  await assert.rejects(reply(), /Inactive assignment/);
  assert.equal(sent, 0);
});
