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
