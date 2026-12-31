<p align="center">
  <img src=".github/kerynex.svg" width="88" height="88" alt="Kerynex">
</p>

<h1 align="center">Kerynex Go Libraries</h1>

<p align="center">Connect a Go client to Kerynex, handle agent events or build interactive cards. Try the card example locally without an account or a model provider.</p>

<p align="center"><a href="README.md">简体中文</a> · English</p>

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
