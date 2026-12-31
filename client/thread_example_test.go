package client_test

import (
	"context"
	"fmt"
	"os"

	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	"github.com/kerynex/kerynex-x/client"
)

// Read a specific authorized thread. Neither cursor marks the conversation as read.
func ExampleClient_GetThreadHistory() {
	c := client.New(os.Getenv("KERYNEX_TOKEN"), os.Getenv("KERYNEX_SERVER"))
	ctx := context.Background()
	req := &api.GetThreadHistoryRequest{ConversationId: 42, ThreadRootId: 101, Limit: 20}
	page, err := c.GetThreadHistory(ctx, req)
	if err != nil {
		fmt.Println(err)
		return
	}
	if len(page.Replies) == 0 {
		return
	}

	// The initial page is newest first. Save both boundaries before paging.
	newest := page.Replies[0].MessageId
	oldest := page.Replies[len(page.Replies)-1].MessageId
	if page.HasMore {
		req.Cursor = &api.GetThreadHistoryRequest_BeforeMessageId{BeforeMessageId: oldest}
		older, err := c.GetThreadHistory(ctx, req)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("Older replies:", len(older.Replies))
	}
	req.Cursor = &api.GetThreadHistoryRequest_AfterMessageId{AfterMessageId: newest}
	newer, err := c.GetThreadHistory(ctx, req)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("New replies:", len(newer.Replies))
}
