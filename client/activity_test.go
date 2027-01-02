package client_test

import (
	"context"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	shared "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
	"github.com/kerynex/kerynex-x/client"
)

func TestTypingExpiry(t *testing.T) {
	e := &shared.TypingEvent{ExpiresAt: 99}
	v := &api.Update{Update: &api.Update_NonSnUpdate{NonSnUpdate: &shared.NonSnUpdate{Update: &shared.NonSnUpdate_Typing{Typing: e}}}}
	if client.Typing(v, time.UnixMilli(98)) != e || client.Typing(v, time.UnixMilli(99)) != nil {
		t.Fatal("expiry boundary")
	}
	e.ExpiresAt = 0
	if client.Typing(v, time.Now()) == nil {
		t.Fatal("lost stop")
	}
}

func ExampleClient_Receipts() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := client.New(os.Getenv("KERYNEX_TOKEN"), os.Getenv("KERYNEX_SERVER"))
	// After local receipt of private message 10. Do not infer delivery of 9.
	if err := c.ConfirmActivity(ctx, 8589934593, 0, 10); err != nil {
		return
	}
	// Only on foreground entry.
	if err := c.ConfirmActivity(ctx, 8589934593, 10); err != nil {
		return
	}
	// Typing is a separate signal, never triggered by subscription or confirmation.
	_, err := c.Services().Activity.SetTyping(ctx, connect.NewRequest(&api.SetTypingRequest{ConversationId: 42, Active: true, Sequence: time.Now().UnixMicro()}))
	if err != nil {
		return
	}
	q := &api.GetReceiptsRequest{ConversationId: 42, MessageIds: []int64{11}, ListForId: 11}
	for {
		page, err := c.Receipts(ctx, q)
		if err != nil || page.NextUserId == 0 {
			return
		}
		q.AfterUserId = page.NextUserId
	}
}

func ExampleClient_WatchActivity() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := client.New(os.Getenv("KERYNEX_TOKEN"), os.Getenv("KERYNEX_SERVER"))
	device := &api.DeviceInput{DeviceId: os.Getenv("KERYNEX_DEVICE"), DeviceType: shared.DeviceType_DEVICE_TYPE_CLI}
	updates := make(chan *api.Update, 16)
	err := c.WatchActivity(ctx, device, func(u *api.Update) {
		// The UI consumes this bounded channel and refreshes snapshots independently.
		select {
		case updates <- u:
		default:
		}
	})
	if err != nil && ctx.Err() == nil {
		return
	}
}
