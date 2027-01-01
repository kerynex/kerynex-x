import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StdioClientTransport } from "@modelcontextprotocol/sdk/client/stdio.js";
import assert from "node:assert/strict";

const client = new Client({ name: "assignment-check", version: "0.1.0" });
const env = Object.fromEntries(
  [
    "KERYNEX_SERVER",
    "KERYNEX_TOKEN",
    "KERYNEX_TASK_ID",
    "KERYNEX_REPLY",
    "KERYNEX_STATE_DIR",
  ].map((key) => [key, process.env[key] ?? ""]),
);
await client.connect(
  new StdioClientTransport({
    command: process.execPath,
    args: ["mcp.ts"],
    env,
  }),
);
try {
  const call = async (name: string, args: Record<string, string> = {}) =>
    client.callTool({ name, arguments: args });
  assert.ok((await call("read_source", { conversationId: "1" })).isError);
  assert.ok(!(await call("read_source")).isError);
  assert.ok(!(await call("read_thread")).isError);
  assert.ok(!(await call("task_events", { after: "0" })).isError);
  if (env.KERYNEX_REPLY === "1") {
    const one = await call("reply_once");
    assert.ok(!one.isError);
    assert.deepEqual((await call("reply_once")).content, one.content);
  } else
    assert.ok(
      !(await client.listTools()).tools.some((t) => t.name === "reply_once"),
    );
  console.log("Assignment scope and tools verified");
} finally {
  await client.close();
}
