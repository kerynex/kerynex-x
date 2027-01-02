package client

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	shared "github.com/kerynex/kerynex-proto/gen/go/shared/v1"
)

// Typing returns a transient event for a human session. Never persist or replay it.
// The caller should retain the highest revision per composer until expiry.
func Typing(u *api.Update, now time.Time) *shared.TypingEvent {
	e := u.GetNonSnUpdate().GetTyping()
	if e == nil || (e.ExpiresAt != 0 && e.ExpiresAt <= now.UnixMilli()) {
		return nil
	}
	return e
}

// ConfirmActivity is explicit. Agent credentials cannot acknowledge human activity.
// Pass only IDs actually received; through is zero unless the user opened the chat.
func (c *Client) ConfirmActivity(ctx context.Context, conv, through int64, received ...int64) error {
	_, err := c.services.Activity.ConfirmActivity(ctx, connect.NewRequest(&api.ConfirmActivityRequest{ConversationId: conv, ReadThrough: through, DeliveredIds: received}))
	return err
}

// Receipts fetches a fresh snapshot, including after reconnect or invalidation.
func (c *Client) Receipts(ctx context.Context, req *api.GetReceiptsRequest) (*api.GetReceiptsResponse, error) {
	v, err := c.services.Activity.GetReceipts(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return v.Msg, nil
}

// WatchActivity uses a dedicated human login and only forwards transient hints.
// The callback runs on the read loop. Return promptly and keep any queue bounded.
// The gateway reconnects until cancellation. Reconcile visible receipts by polling
// Receipts as hints may be dropped. Watching never sends delivery or read updates.
func (c *Client) WatchActivity(ctx context.Context, device *api.DeviceInput, receive func(*api.Update), opts ...WSOption) error {
	if device.GetDeviceId() == "" || receive == nil {
		return errors.New("activity requires a device and a receiver")
	}
	// Check permissions before starting the reconnect loop.
	if _, err := c.services.Activity.ActivitySettings(ctx, connect.NewRequest(&api.ActivitySettingsRequest{})); err != nil {
		return err
	}
	opts = append(opts, func(cfg *wsConfig) { cfg.device = device; cfg.onActivity = receive })
	return c.ConnectWebSocket(ctx, nil, opts...)
}
