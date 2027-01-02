<p align="center">
  <img src=".github/kerynex.svg" width="88" height="88" alt="Kerynex">
</p>

<h1 align="center">Kerynex Go Libraries</h1>

<p align="center">Connect a Go client to Kerynex, handle agent events or build interactive cards. Try the card example locally without an account or a model provider.</p>

<p align="center">English · <a href="README.zh-CN.md">简体中文</a></p>

[Quick start](#quick-start) · [Build a card](#build-a-card) · [Repository guide](#repository-guide) · [Contributing](CONTRIBUTING.md)

## Quick start

**Toolchain** · Go 1.26.2+

Dependency versions are pinned in `go.mod`. To develop against sibling checkouts, create a local workspace here. If it already exists, run only the relevant `go work edit` commands. Keep workspace files untracked.

```sh
go work init .
go work edit -replace=github.com/kerynex/kerynex-proto=../kerynex-proto
```

Run the following commands from this repository.

```sh
go build ./...
go test ./...
```

Inspect the public APIs with `go doc ./client` or `go doc ./adaptivecard`.

## Build a card

Use this example in a Go program that imports this module. It produces JSON locally without sending a message.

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

The example produces an `AdaptiveCard` with version `1.5` and `Hello, Kerynex!` in its first body element. Run the card test from the repository root.

```sh
go test ./adaptivecard -run TestCardJSON -v
```

## Reply in a thread

For an authorized incoming message, `update.ThreadRootID()` identifies the discussion and `update.ReplyToMessageID()` identifies the direct parent. Use `agentic.WithReplyTo(update.MessageID)` to answer the current message. Use `c.StartReplyStream(ctx, update.ConversationID, update.MessageID)` to stream a reply. The server determines the root.

`c.GetThreadHistory` reads one thread without marking messages as read. Fetch only requested and authorized pages. Propagate access errors without falling back to a broader conversation query. See the [pagination example](client/thread_example_test.go).

## Agent with scoped message access

The [example](examples/scoped-agent/main.go) receives WebSocket events and rechecks the exact conversation and message ID before acting. If access is lost, it stops processing that event and logs a diagnostic. It never fetches neighbors and ignores reply previews. It accepts shared text and Markdown in direct chats. In groups it also requires an explicit mention of the agent. Plain names and @all do not trigger a reply.

Attachment downloads are disabled by default. To opt in, set `KERYNEX_FILE_ORIGIN` to the trusted origin of signed downloads, such as `https://files.example.org`. Include any non-default port and omit the path and trailing slash. HTTP is limited to loopback. Files, images, audio and video cannot carry mentions, so this mode responds to individually granted attachments even in groups. The example counts bytes up to 1 MiB, refuses redirects and stores neither the file nor its URL.

```sh
go test ./examples/scoped-agent
go run ./examples/scoped-agent
```

Tests use local protocol fixtures without accounts or models. Use only a server that enforces per-message grants through `SafetyService`. Server v0.3.0 lacks this isolation and the example cannot independently verify server policy. To run live, use a dedicated agent with WebSocket delivery. Inject its `KERYNEX_TOKEN`, a trusted `KERYNEX_SERVER` and a private `KERYNEX_STATE_DIR` through the process environment. Remote servers require HTTPS and WSS. Once connected, share one of your messages. The agent replies in its thread with the Unicode code point count.

An empty directory per agent, conversation and source message reserves a single reply across restarts. Use a separate directory per server. An interrupted send may leave a reservation even if delivery failed. Check the thread before removing its marker. Replaying after removal may duplicate a reply.

## Approval mode

Set `KERYNEX_TASKS=1` alongside the environment above and run the same example. It polls assignments every two seconds, drafts from the granted text and includes a source reference. The approval window defaults to 300 seconds. Set `KERYNEX_APPROVAL_SECONDS` from 1 to 3600. Resume by task, run and version after restart. The only destination is the server sandbox `sandbox/actions`.

See the [workspace examples](examples/workspace/README.md) for Python, TypeScript, MCP and two local workers with bounded delegation.

## Repository guide

| Path | Purpose |
| --- | --- |
| [`client/`](client/) | Go messaging client |
| [`adaptivecard/`](adaptivecard/) | Card builders and JSON validation |
| [`agentic/`](agentic/) | Agent events, tools and model configuration |
| [`kxconfig/`](kxconfig/) | Configuration sources and local overrides |
| [`kxlog/`](kxlog/) | Logging |
| [`kxproto/`](kxproto/) | Protocol helpers |
| [`kxutil/`](kxutil/) | Utilities |

## Releases

Push a new stable `vMAJOR.MINOR.PATCH` tag on a commit already merged into `main`. The [workflow](.github/workflows/verify.yml) verifies the code, tag ancestry and version order before publishing a [GitHub Release](https://github.com/kerynex/kerynex-x/releases). The release contains the Go module sources. Consumers can select the tagged version in `go.mod`.

## Community

Project policies and issue forms are in Simplified Chinese.

[Contributing](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Security reporting](SECURITY.md)

## License

The source code and documentation are licensed under the [Mozilla Public License 2.0](LICENSE) (MPL-2.0). Third-party components retain their own licenses.

The license grants no trademark rights to the Kerynex name or logo. Please identify the publisher of any derivative distribution and avoid implying official endorsement.

## Follow-up rehearsal

Run `go run ./examples/scoped-agent --preview` to see a fictional draft, citation, task identifiers and approval boundary without signing in. For live tasks omit the flag and set `KERYNEX_TASKS=1` alongside the server URL, agent token and private state directory. After restart the example reloads the assignment. Rejection or revocation stops execution. Approval writes to the sandbox. The owner confirms sharing in the thread separately.
