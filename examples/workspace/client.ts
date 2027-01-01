// Node 24 runs this TypeScript directly. Never pass model-supplied destinations.
import { mkdir } from "node:fs/promises";
import { isAbsolute, join } from "node:path";

type Task = {
  agentId: number;
  taskId: string;
  conversationId: string;
  messageId: string;
  ownerId: number;
  state: string;
  version: string;
};
type Envelope = {
  clientMessageId?: string;
  conversationId: string;
  messageId: string;
  senderId: number;
  body?: { text?: { text?: string } };
};
const server = new URL(process.env.KERYNEX_SERVER ?? "");
const token = process.env.KERYNEX_TOKEN ?? "";
const id = process.env.KERYNEX_TASK_ID ?? "";
if (
  server.username ||
  server.password ||
  server.search ||
  server.hash ||
  !(
    server.protocol === "https:" ||
    (server.protocol === "http:" &&
      ["localhost", "127.0.0.1", "[::1]"].includes(server.hostname))
  ) ||
  !token.startsWith("kxa_") ||
  !/^[1-9][0-9]*$/.test(id)
)
  throw Error("Invalid assignment configuration");
async function rpc<T>(path: string, body: object): Promise<T> {
  const result = await fetch(
    server.href.replace(/\/$/, "") + "/api.v1." + path,
    {
      method: "POST",
      redirect: "error",
      signal: AbortSignal.timeout(6000),
      body: JSON.stringify(body),
      headers: {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
        Authorization: "Bearer " + token,
      },
    },
  );
  if (!result.ok) throw Error("Request denied (" + result.status + ")");
  return (await result.json()) as T;
}

export async function events(after = "0") {
  const page = await rpc<{ task: Task; events?: Task[]; hasMore?: boolean }>(
    "TaskService/GetTask",
    { taskId: id, afterVersion: after },
  );
  if (page.task.taskId !== id) throw Error("Wrong assignment");
  let cursor = BigInt(after);
  const changes = (page.events ?? []).map((event) => {
    if (BigInt(event.version) !== ++cursor) throw Error("Event gap");
    return { version: event.version, state: event.state };
  });
  return {
    changes,
    cursor: String(cursor),
    hasMore: !!page.hasMore,
    state: page.task.state,
  };
}

export async function source() {
  const { task } = await rpc<{ task: Task }>("TaskService/GetTask", {
    taskId: id,
  });
  if (
    task.taskId !== id ||
    !["TASK_STATE_QUEUED", "TASK_STATE_RUNNING", "TASK_STATE_PENDING"].includes(
      task.state,
    )
  )
    throw Error("Inactive assignment");
  const { conversationId, messageId } = task;
  const { message } = await rpc<{ message: Envelope }>(
    "MessageService/GetMessage",
    { conversationId, messageId },
  );
  const text = message.body?.text?.text;
  if (
    message.conversationId !== conversationId ||
    message.messageId !== messageId ||
    message.senderId !== task.ownerId ||
    !text
  )
    throw Error("Source denied");
  return { conversationId, messageId, text, agentId: task.agentId };
}

export async function reply() {
  if (process.env.KERYNEX_REPLY !== "1") throw Error("Replies disabled");
  const { conversationId, messageId, text, agentId } = await source();
  const directory = process.env.KERYNEX_STATE_DIR ?? "";
  if (!isAbsolute(directory))
    throw Error("Use a private absolute state directory");
  const root = join(directory, ".kerynex-replies");
  await mkdir(root, { recursive: true, mode: 0o700 });
  let beforeMessageId: string | undefined;
  for (let n = 0; n < 10; n++) {
    const page = await rpc<{
      root?: Envelope;
      replies?: Envelope[];
      hasMore?: boolean;
    }>("MessageService/GetThreadHistory", {
      conversationId,
      threadRootId: messageId,
      limit: 100,
      beforeMessageId,
    });
    if (page.root?.messageId !== messageId)
      throw Error("Expected an authorized thread root");
    const match = page.replies?.find(
      (row) => row.senderId === agentId && row.clientMessageId === id,
    );
    if (match) return { messageId: match.messageId };
    if (!page.hasMore) break;
    beforeMessageId = page.replies?.at(-1)?.messageId;
    if (!beforeMessageId || n === 9)
      throw Error("Cannot reconcile the full thread");
  }
  // Share the exclusive reservation with Python. Fail closed on an uncertain send.
  await mkdir(join(root, id), { mode: 0o700 });
  const result = await rpc<{ messageId: string }>(
    "MessageService/SendMessage",
    {
      conversationId,
      replyToMessageId: messageId,
      clientMessageId: id,
      body: {
        type: "MESSAGE_TYPE_TEXT",
        text: { text: "Reviewed " + [...text].length + " characters." },
      },
    },
  );
  return { messageId: result.messageId };
}

// The server filters replies by the same grant. Expose no other root, attachments or previews.
export async function thread() {
  const root = await source();
  const page = await rpc<{ root?: Envelope; replies?: Envelope[] }>(
    "MessageService/GetThreadHistory",
    {
      conversationId: root.conversationId,
      threadRootId: root.messageId,
      limit: 20,
    },
  );
  if (
    page.root?.messageId !== root.messageId ||
    page.root?.conversationId !== root.conversationId
  )
    throw Error("Root denied");
  return {
    root,
    replies: (page.replies ?? [])
      .filter(
        (m) => m.conversationId === root.conversationId && m.body?.text?.text,
      )
      .map((m) => ({ id: m.messageId, text: m.body?.text?.text })),
  };
}
