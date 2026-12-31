package client

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	"github.com/kerynex/kerynex-proto/gen/go/api/v1/apiv1connect"
	shared "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
	"github.com/kerynex/kerynex-x/agentic"
	"google.golang.org/protobuf/proto"
)

type threadClient struct {
	apiv1connect.MessageServiceClient
	sent *api.SendMessageRequest
}

func (m *threadClient) SendMessage(_ context.Context, r *connect.Request[api.SendMessageRequest]) (*connect.Response[api.SendMessageResponse], error) {
	m.sent = r.Msg
	return connect.NewResponse(&api.SendMessageResponse{MessageId: 8, ThreadRootId: proto.Int64(1)}), nil
}

func (m *threadClient) GetThreadHistory(_ context.Context, r *connect.Request[api.GetThreadHistoryRequest]) (*connect.Response[api.GetThreadHistoryResponse], error) {
	q := r.Msg
	if q.ConversationId != 12 || q.ThreadRootId != 1 {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("denied"))
	}
	reply := &shared.MessageEnvelope{ConversationId: 12, MessageId: 5, ThreadRootId: proto.Int64(1), ReplyTo: &shared.ReplyContext{MessageId: 3}}
	switch cur := q.Cursor.(type) {
	case *api.GetThreadHistoryRequest_AfterMessageId:
		if cur.AfterMessageId == 3 {
			return connect.NewResponse(&api.GetThreadHistoryResponse{Replies: []*shared.MessageEnvelope{reply}}), nil
		}
	case *api.GetThreadHistoryRequest_BeforeMessageId:
		if cur.BeforeMessageId == 5 {
			return connect.NewResponse(&api.GetThreadHistoryResponse{}), nil
		}
	}
	return nil, errors.New("unexpected cursor")
}

func TestThreadNavigationAndReplies(t *testing.T) {
	rpc := &threadClient{}
	c := &Client{services: Services{Messages: rpc}}
	ctx := t.Context()
	page, err := c.GetThreadHistory(ctx, &api.GetThreadHistoryRequest{ConversationId: 12, ThreadRootId: 1, Cursor: &api.GetThreadHistoryRequest_AfterMessageId{AfterMessageId: 3}})
	if err != nil || len(page.Replies) != 1 {
		t.Fatalf("read newer replies: %v", err)
	}
	update := c.convertSnUpdate(&shared.SnUpdate{Update: &shared.SnUpdate_MessageEnvelope{MessageEnvelope: page.Replies[0]}})
	if update.ThreadRootID() != 1 || update.ReplyToMessageID() != 3 || update.MessageID != 5 {
		t.Fatal("lost thread ancestry")
	}
	older, err := c.GetThreadHistory(ctx, &api.GetThreadHistoryRequest{ConversationId: 12, ThreadRootId: update.ThreadRootID(), Cursor: &api.GetThreadHistoryRequest_BeforeMessageId{BeforeMessageId: update.MessageID}})
	if err != nil || len(older.Replies) != 0 {
		t.Fatalf("read older replies: %v", err)
	}
	if err := agentic.SendText(ctx, c, 12, "reply", agentic.WithReplyTo(5)); err != nil || rpc.sent.GetReplyToMessageId() != 5 {
		t.Fatalf("wrong direct target: %v", err)
	}
	receipt, err := c.SendMessage(ctx, &agentic.SendMessageRequest{ConversationID: 12, ReplyToMessageID: proto.Int64(5), Body: rpc.sent.Body})
	if err != nil || receipt.ThreadRootID != 1 || receipt.MessageID != 8 {
		t.Fatalf("wrong receipt: %v", err)
	}
	if _, err := c.StartReplyStream(ctx, 12, 5); err != nil || rpc.sent.GetReplyToMessageId() != 5 || rpc.sent.Body.GetStream() == nil {
		t.Fatalf("wrong stream: %v", err)
	}
	if _, err := c.GetThreadHistory(ctx, &api.GetThreadHistoryRequest{ConversationId: 13, ThreadRootId: 1}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("expected access error: %v", err)
	}
}
