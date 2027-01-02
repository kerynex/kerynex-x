<p align="center">
  <img src=".github/kerynex.svg" width="88" height="88" alt="Kerynex">
</p>

<h1 align="center">Kerynex Go Libraries</h1>

<p align="center">用 Go 接入 Kerynex、处理智能体事件或生成交互卡片。可先在本地构建一张卡片，无需账号或模型服务。</p>

<p align="center">简体中文 · <a href="README.en.md">English</a></p>

[快速开始](#快速开始) · [卡片示例](#构建第一张卡片) · [源码导览](#源码导览) · [贡献指南](CONTRIBUTING.md)

## 快速开始

**开发环境** · Go 1.26.2+

依赖版本由 `go.mod` 指定。跨仓库开发时，将依赖仓库放在同级目录，在当前仓库创建本地工作区。已有工作区只需执行对应的 `go work edit` 命令。工作区文件不提交。

```sh
go work init .
go work edit -replace=github.com/kerynex/kerynex-proto=../kerynex-proto
```

在当前仓库执行以下命令。

```sh
go build ./...
go test ./...
```

要查看公开接口，可运行 `go doc ./client` 或 `go doc ./adaptivecard`。

## 构建第一张卡片

以下代码可放入使用本模块的 Go 程序。它只生成 JSON，不向服务端发送消息。

```go
package main

import (
	"encoding/json"
	"fmt"
	"log"

	ac "github.com/kerynex/kerynex-x/adaptivecard"
)

func main() {
	card := ac.NewCard().AddBody(ac.NewTextBlock("Hello, Kerynex!").SetWrap(true))
	data, err := json.Marshal(card)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
}
```

输出的 `type` 应为 `AdaptiveCard`，`version` 为 `1.5`，首个正文元素包含 `Hello, Kerynex!`。也可以直接运行仓库内的卡片测试。

```sh
go test ./adaptivecard -run TestCardJSON -v
```

## 在话题中回复

在已授权的消息回调中，`update.ThreadRootID()` 定位讨论，`update.ReplyToMessageID()` 定位直接父消息。回复当前消息时传 `agentic.WithReplyTo(update.MessageID)`。流式输出使用 `c.StartReplyStream(ctx, update.ConversationID, update.MessageID)`，由服务端确定根消息。

`c.GetThreadHistory` 只查询指定会话的话题，读取本身不触发已读。只有在用户请求且有权限时才拉取相关页。被拒绝时向调用方返回错误，不要改为读取整个会话。参见[双向翻页示例](client/thread_example_test.go)。

## 只读取授权消息的 Agent

[示例代码](examples/scoped-agent/main.go) 使用 WebSocket，按事件中的会话和消息编号重新读取原文。授权失效时停止处理并记录诊断，不查询相邻消息或引用预览。私聊响应已分享的文本和 Markdown，群聊还要求消息明确 @ 当前 Agent。仅 @ 全体或写出昵称不会触发回复。

默认不下载附件。可将 `KERYNEX_FILE_ORIGIN` 设置为可信的签名下载地址的源，例如 `https://files.example.org`，包含非默认端口，不含路径或末尾斜杠。仅回环地址允许 HTTP。文件、图片、音频和视频无法携带 @ 提及，开启后会响应逐条明确授权的附件。示例只统计原文件字节数，最大 1 MiB，不跟随重定向，不保存内容或链接。

```sh
go test ./examples/scoped-agent
go run ./examples/scoped-agent
```

测试使用本地协议样例，不需要账号或模型。请只连接已启用 `SafetyService` 并逐条校验授权的服务器。v0.3.0 没有这项隔离，示例无法自行判断旧服务器是否执行授权。实际运行需要启用 WebSocket 投递的专用 Agent。通过进程环境注入 `KERYNEX_TOKEN`、可信的 `KERYNEX_SERVER` 和独立私有目录 `KERYNEX_STATE_DIR`。远端须使用 HTTPS 和 WSS。连接成功后，在客户端中分享一条本人消息。Agent 会在该话题中回复文字的 Unicode 码点数。

每条来源消息只回复一次。示例会在状态目录创建以 Agent、会话和消息编号命名的空目录，重启后继续去重。每套服务使用独立目录。若进程在发送期间中断，标记可能保留而消息并未送达，请先核实话题再清理对应标记。删除标记后重放可能重复发送。

## 审批模式

使用上面的环境变量，额外设置 `KERYNEX_TASKS=1` 后运行同一示例。它每两秒查询当前分配的任务，仅使用授权的文本生成带来源的行动项。手机审批有效期默认 300 秒，可通过 `KERYNEX_APPROVAL_SECONDS` 设为 1 到 3600 秒。重启后按任务编号、轮次和版本继续。唯一目标为服务端沙箱 `sandbox/actions`，不调用外部发布接口。

[工作区示例](examples/workspace/README.md)包含 Python、TypeScript、MCP 接入和两个受限角色的本地委托演练。

## 源码导览

| 路径 | 用途 |
| --- | --- |
| [`client/`](client/) | Go 即时通信客户端 |
| [`adaptivecard/`](adaptivecard/) | 卡片构建器与 JSON 校验 |
| [`agentic/`](agentic/) | 智能体事件、工具和模型配置 |
| [`kxconfig/`](kxconfig/) | 配置来源与本地覆盖 |
| [`kxlog/`](kxlog/) | 日志 |
| [`kxproto/`](kxproto/) | 协议辅助函数 |
| [`kxutil/`](kxutil/) | 通用工具 |

## 版本发布

维护者在合并到 `main` 的提交上推送新的稳定标签 `vMAJOR.MINOR.PATCH`。[工作流](.github/workflows/verify.yml)验证代码、标签来源和版本顺序后，自动创建 [GitHub Release](https://github.com/kerynex/kerynex-x/releases)。发布 Go 模块源码。使用方可在 `go.mod` 中选择所需的标签版本。

## 参与项目

[贡献指南](CONTRIBUTING.md) · [行为准则](CODE_OF_CONDUCT.md) · [安全报告](SECURITY.md)

## 许可证

项目源码和文档采用 [Mozilla Public License 2.0](LICENSE)（MPL-2.0）。第三方组件遵循各自的许可证。

许可证不授予 Kerynex 名称或标志的商标权。发布衍生版本时，请清楚标明发布者，避免暗示获得官方认可。

## 跟进任务演练

`go run ./examples/scoped-agent --preview` 使用内置虚构输入展示草稿、来源、任务编号和审批边界，无需账号。联网模式去掉参数并设置 `KERYNEX_TASKS=1`，使用已有的服务地址、Agent 令牌和专用状态目录。重启后从服务端重新读取任务。拒绝或撤权会终止当前执行，批准只写入沙箱。由本人另行确认发送到话题。
