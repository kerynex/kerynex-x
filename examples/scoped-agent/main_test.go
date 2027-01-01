package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	"github.com/kerynex/kerynex-proto/gen/go/api/v1/apiv1connect"
	shared "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
	"github.com/kerynex/kerynex-x/agentic"
	"github.com/kerynex/kerynex-x/client"
)

type fixture struct {
	apiv1connect.UnimplementedMessageServiceHandler
	selected     *shared.MessageEnvelope
	denied       bool
	calls, posts atomic.Int32
}

func (f *fixture) GetMessage(_ context.Context, r *connect.Request[api.GetMessageRequest]) (*connect.Response[api.GetMessageResponse], error) {
	f.calls.Add(1)
	if f.denied || r.Msg.MessageId != f.selected.MessageId || r.Msg.ConversationId != f.selected.ConversationId {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("not shared"))
	}
	return connect.NewResponse(&api.GetMessageResponse{Message: f.selected}), nil
}

func (f *fixture) SendMessage(_ context.Context, r *connect.Request[api.SendMessageRequest]) (*connect.Response[api.SendMessageResponse], error) {
	q := r.Msg
	if q.ConversationId != f.selected.ConversationId || q.GetReplyToMessageId() != f.selected.MessageId || q.ClientMessageId != f.selected.MessageId ||
		q.Body.GetText().GetText() != "Shared message: 2 Unicode code points." {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("incorrect reply"))
	}
	f.posts.Add(1)
	return connect.NewResponse(&api.SendMessageResponse{MessageId: 16}), nil
}

func TestScopedReply(t *testing.T) {
	const self = 32
	mention := &shared.MessageEntity{Type: shared.MessageEntityType_MESSAGE_ENTITY_TYPE_MENTION, Data: &shared.MessageEntity_Mention{Mention: &shared.MentionEntity{UserId: self}}}
	text := &shared.TextContent{Text: "hi", Entities: []*shared.MessageEntity{mention}}
	selected := &shared.MessageEnvelope{ConversationId: 7, MessageId: 14, SenderId: 12, Body: &shared.MessageBody{
		Type: shared.MessageType_MESSAGE_TYPE_TEXT, Content: &shared.MessageBody_Text{Text: text},
	}}
	f := &fixture{selected: selected, denied: true}
	mux := http.NewServeMux()
	mux.Handle(apiv1connect.NewMessageServiceHandler(f))
	server := httptest.NewServer(mux)
	defer server.Close()
	bot := responder{client.New("test", server.URL), self, t.TempDir()}
	event := &agentic.IncomingUpdate{Envelope: &shared.MessageEnvelope{
		ConversationId: 7, MessageId: 14, SenderId: 12,
		ReplyTo: &shared.ReplyContext{MessageId: 8, ContentPreview: "unselected"},
		Body:    &shared.MessageBody{Type: shared.MessageType_MESSAGE_TYPE_TEXT, Content: &shared.MessageBody_Text{Text: &shared.TextContent{Text: "stale event", Entities: text.Entities}}},
	}}
	call := func() error { return bot.handle(t.Context(), event) }
	if !errors.Is(call(), errDenied) || f.posts.Load() != 0 {
		t.Fatal("mention bypassed grant")
	}
	f.denied = false
	text.Entities = nil
	if call() != nil || f.posts.Load() != 0 {
		t.Fatal("stale mention caused a reply")
	}
	text.Entities = []*shared.MessageEntity{mention}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if err := call(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	restarted := responder{client.New("test", server.URL), self, bot.dir}
	if restarted.handle(t.Context(), event) != nil || f.posts.Load() != 1 || f.calls.Load() != 9 {
		t.Fatal("replayed a reply or read extra messages")
	}
	f.denied = true
	if !errors.Is(call(), errDenied) || f.posts.Load() != 1 {
		t.Fatal("revocation was ignored")
	}
}
