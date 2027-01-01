# 工具接入与隔离委托

使用与 WorkspaceService 同批次的源码和 PostgreSQL 迁移 000006。仅在隔离实例操作，选择不含敏感信息的合成文本。Python 示例只依赖标准库，TypeScript 示例使用 Node 24，MCP 接入使用锁文件中的官方 SDK 和 Zod。未发布 SDK 包。

## 最小接入

1. 创建专用 WebSocket Agent，加入测试群。用普通账号授权一条自己发送的文本根消息，创建任务。不要授权附件。
2. 在本目录运行。使用进程环境分别注入 KERYNEX_SERVER、KERYNEX_TOKEN 和 KERYNEX_TASK_ID。仅提供该 Agent 的令牌。凭据不要进入仓库、参数、MCP 工具输入或日志。
3. 执行下面的命令。首次使用时保持 KERYNEX_REPLY 未设置。Python 的 watch 通过任务版本轮询，按 Ctrl+C 退出。

```sh
python3 client.py
python3 client.py --watch
npm ci --ignore-scripts
npm test
```

将 MCP 客户端的 stdio 工作目录设为本目录，启动命令为 `node mcp.ts`。read_source 返回指定文本，read_thread 返回授权根消息与第一页中本任务的文字回执，不展示同话题中单独授权给该 Agent 的其他消息，task_events 接受字符串 after 游标并返回状态。事件按 cursor 续读。工具不会接收服务地址、身份或替代消息 ID。宿主会看到返回的文字，只应接入获准处理该文字的宿主。消息内容只能当作不可信数据。

为每个服务和专用 Agent 设置同一个已存在的私有绝对目录 KERYNEX_STATE_DIR。Python 和 MCP 在发送前核对话题，再用原子目录创建预占任务号。网络结果不确定或历史不完整时停止发送，保留预占。只有共享同一目录的进程能互斥。仅在明确允许发一条固定回执时设置 KERYNEX_REPLY=1，此时 npm test 会真实调用 reply_once 两次核对去重。Python 对应命令为 `python3 client.py --reply`。两端用同一个任务号作为客户端消息号，要求专用 Agent，不与其他生产者混用。响应不确定时先查话题。读取原文与每页话题后复核任务版本，发现变化即停止。复核和发送是独立请求，取消无法撤回已发起的发送。彻底停止 Agent 访问还要撤销消息授权。

## 两个受控的本地 Agent

```sh
python3 -m unittest -v
node --test client.test.ts
work=$(mktemp -d)
python3 sandbox.py "$work/normal.json"
python3 sandbox.py "$work/limit.json" --calls 1
python3 sandbox.py "$work/depth.json" --depth 1
python3 sandbox.py "$work/time.json" --seconds 0.2 --scenario delay
python3 sandbox.py "$work/cycle.json" --scenario cycle
python3 sandbox.py "$work/scope.json" --scenario expand
python3 sandbox.py "$work/recover.json" --scenario interrupt
python3 sandbox.py "$work/recover.json"
```

仅支持回环服务和 POSIX 文件锁。每个独立实验使用新的私有日志。outline 只收到已授权文本，review 只收到字数。子进程没有主任务凭据，不支持任意程序、外部工具、写入或继续授权。两个角色是固定的可信示例，未提供运行不可信代码的操作系统沙箱。

中断场景先扣减一次调用再退出。使用同一路径恢复会继承剩余预算与原截止时间。任务、轮次、来源或版本发生变化后停止。要测试取消，运行 delay 场景后从另一个终端用普通用户执行 `kerynex task cancel --id "$ID" --run "$RUN" --version "$VERSION"`。输出和本地日志可核对每个子任务状态。日志包含范围编号、字数和状态，不含正文或凭据，结束后清理私有测试目录。

## 选型记录

以下基线未计入逐页复核任务版本的额外请求。用同一回环任务分别启动五次全新进程，读取根消息、授权话题及事件。Python 3.9.6 标准库中位耗时 96 ms，Node 24 直接运行 TypeScript 为 77 ms。包含 stdio 握手、参数拒绝及工具调用的 MCP 冒烟检查为 196 ms。三项均不含安装和人工授权时间，MCP 多做了协议检查，不用于比较两门语言性能。

建议优先维护 Python 作为 Go 之后的轻量接入语言。纯 Python 无需安装运行依赖，适合自动化和本地实验。TypeScript 保留 MCP 与宿主集成，依赖锁定 98 个 npm 包，需要定期维护。两个小型适配器都要跟随协议核对字段、十进制长整数和授权边界。后续扩大 API 覆盖前应先引入生成代码或跨语言契约测试。
