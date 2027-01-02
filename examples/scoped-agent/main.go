// Command scoped-agent replies to a single explicitly shared message without a model.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	shared "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
	"github.com/kerynex/kerynex-x/agentic"
	"github.com/kerynex/kerynex-x/client"
	"github.com/kerynex/kerynex-x/kxutil"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--preview-group" {
		fmt.Println(previewGroupAction(time.Now()))
		return
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "--preview" {
			fmt.Fprintln(os.Stderr, "usage: scoped-agent [--preview | --preview-group]")
			os.Exit(2)
		}
		fmt.Println(previewFollowUp())
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	server, token, dir := os.Getenv("KERYNEX_SERVER"), os.Getenv("KERYNEX_TOKEN"), os.Getenv("KERYNEX_STATE_DIR")
	u, err := url.Parse(server)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return errors.New("set KERYNEX_SERVER to an HTTPS server or local loopback URL")
	}
	if !strings.HasPrefix(token, "kxa_") || dir == "" {
		return errors.New("set KERYNEX_TOKEN to an agent token and KERYNEX_STATE_DIR to a private directory")
	}
	if os.MkdirAll(dir, 0700) != nil {
		return errors.New("cannot prepare replay directory")
	}
	c := client.New(token, strings.TrimRight(server, "/"), client.WithHTTPClient(&http.Client{
		Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}))
	if os.Getenv("KERYNEX_TASKS") == "1" {
		return runTasks(ctx, c)
	}
	self, err := c.SelfUserID(ctx)
	if err != nil || self <= 0 {
		return errors.New("cannot identify agent")
	}
	conf, err := c.Services().Auth.GetClientConfig(ctx, connect.NewRequest(&api.GetClientConfigRequest{}))
	if err != nil {
		return errors.New("cannot discover gateway")
	}
	gateway, err := url.Parse(conf.Msg.GetGateway().GetWsUrl())
	if err != nil || gateway.Hostname() == "" || gateway.User != nil || gateway.RawQuery != "" || gateway.Fragment != "" ||
		!(gateway.Scheme == "wss" || (u.Scheme == "http" && gateway.Scheme == "ws" && gateway.Hostname() == u.Hostname())) {
		return errors.New("invalid or insecure gateway")
	}
	bot := responder{c, self, dir}
	if err := c.ConnectWebSocket(ctx, bot.handle, client.WithGatewayURL(gateway.String())); err != nil {
		return errors.New("agent connection ended")
	}
	return nil
}

type responder struct {
	client *client.Client
	self   int32
	dir    string
}

var errDenied = errors.New("message unavailable or grant expired; ask the author to share it again")

// Treat delivery as a hint. Do not use the pushed text, reply preview or history.
func (b responder) handle(ctx context.Context, event *agentic.IncomingUpdate) error {
	if event == nil || event.Envelope == nil {
		return nil
	}
	m := event.Envelope
	if m.SenderId <= 0 || m.SenderId == b.self || m.MessageId <= 0 || m.ConversationId <= 0 || m.Body.GetRecalled() != nil {
		return nil
	}
	r, err := b.client.Services().Messages.GetMessage(ctx, connect.NewRequest(&api.GetMessageRequest{
		ConversationId: m.ConversationId, MessageId: m.MessageId,
	}))
	if err != nil {
		if denied(err) {
			return errDenied
		}
		return errors.New("cannot verify shared message; stopped")
	}
	current := r.Msg.Message
	if current == nil || current.SenderId != m.SenderId || current.ConversationId != m.ConversationId ||
		current.MessageId != m.MessageId || current.GetUpdatedAt() != m.GetUpdatedAt() || current.Body.GetRecalled() != nil {
		return errDenied
	}
	file := attachment(current.Body)
	text, entities := content(current.Body)
	// Media cannot carry mentions. Explicitly enabling a trusted download
	// origin opts this example into individually granted attachment events.
	if file == "" && (text == "" || (!kxutil.IsPrivateConversation(m.ConversationId) && !mentions(entities, b.self))) {
		return nil
	}
	if file != "" && os.Getenv("KERYNEX_FILE_ORIGIN") == "" {
		return nil
	}

	// The server scopes client IDs by conversation and sender. Reserve locally
	// before sending too, so restarts and concurrent deliveries cannot double post.
	key := fmt.Sprintf("%d-%d-%d", b.self, m.ConversationId, m.MessageId)
	marker := filepath.Join(b.dir, key)
	if err := os.Mkdir(marker, 0700); errors.Is(err, os.ErrExist) {
		return nil
	} else if err != nil {
		return errors.New("cannot reserve reply")
	}
	summary := fmt.Sprintf("Shared message: %d Unicode code points.", utf8.RuneCountInString(text))
	if file != "" {
		size, readErr := b.measure(ctx, file)
		if readErr != nil {
			_ = os.Remove(marker)
			return readErr
		}
		summary = fmt.Sprintf("Shared attachment: %d bytes.", size)
	}
	_, err = b.client.SendMessage(ctx, &agentic.SendMessageRequest{
		ConversationID: m.ConversationId, ClientMessageID: m.MessageId, ReplyToMessageID: &m.MessageId,
		Body: &shared.MessageBody{Type: shared.MessageType_MESSAGE_TYPE_TEXT, Content: &shared.MessageBody_Text{Text: &shared.TextContent{Text: summary}}},
	})
	if denied(err) {
		_ = os.Remove(marker)
		return errDenied
	}
	if err != nil {
		return errors.New("reply outcome uncertain; check thread before resetting replay state")
	}
	return nil
}

func denied(err error) bool {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound, connect.CodePermissionDenied, connect.CodeFailedPrecondition:
		return true
	}
	return false
}

func content(body *shared.MessageBody) (string, []*shared.MessageEntity) {
	if t := body.GetText(); t != nil {
		return t.Text, t.Entities
	}
	if m := body.GetMarkdown(); m != nil {
		return m.RawMarkdown, m.Entities
	}
	return "", nil
}

func mentions(entities []*shared.MessageEntity, self int32) bool {
	for _, e := range entities {
		if m := e.GetMention(); e.GetType() == shared.MessageEntityType_MESSAGE_ENTITY_TYPE_MENTION && m != nil && !m.IsAll && m.UserId == self {
			return true
		}
	}
	return false
}
