package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"connectrpc.com/connect"
	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
	"github.com/kerynex/kerynex-x/client"
)

// Always reload the durable assignment after restart or an uncertain response.
// Only one versioned step is attempted per observation, including publication.
func runTasks(ctx context.Context, c *client.Client) error {
	ttl := 300
	if value := os.Getenv("KERYNEX_APPROVAL_SECONDS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 3600 {
			return errors.New("invalid approval lifetime")
		}
		ttl = n
	}
	for ctx.Err() == nil {
		var before int64
		for {
			page, err := c.Services().Tasks.ListTasks(ctx, connect.NewRequest(&api.ListTasksRequest{ActiveOnly: true, BeforeId: before}))
			if err != nil {
				if connect.CodeOf(err) == connect.CodeUnauthenticated {
					return errors.New("invalid agent session")
				}
				fmt.Fprintln(os.Stderr, "cannot load tasks, retrying")
				break
			}
			for _, t := range page.Msg.Tasks {
				if err := advance(ctx, c, t, int32(ttl)); err != nil {
					fmt.Fprintf(os.Stderr, "reconciling task %d run %d on next poll\n", t.TaskId, t.Run)
				}
			}
			if next := page.Msg.NextBeforeId; next < 0 || (before > 0 && next >= before) {
				return errors.New("invalid assignment cursor")
			}
			before = page.Msg.NextBeforeId
			if before == 0 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
	return nil
}

func advance(ctx context.Context, c *client.Client, t *api.TaskSnapshot, ttl int32) error {
	q := &api.UpdateTaskRequest{TaskId: t.TaskId, Run: t.Run, Version: t.Version}
	switch t.State {
	case api.TaskState_TASK_STATE_QUEUED:
		q.Action = api.TaskAction_TASK_ACTION_START
	case api.TaskState_TASK_STATE_RUNNING:
		source, err := c.Services().Messages.GetMessage(ctx, connect.NewRequest(&api.GetMessageRequest{ConversationId: t.ConversationId, MessageId: t.MessageId}))
		if err != nil {
			return err
		}
		m := source.Msg.Message
		if m.GetSenderId() != t.OwnerId || m.GetConversationId() != t.ConversationId || m.GetMessageId() != t.MessageId || m.GetBody().GetRecalled() != nil {
			return errDenied
		}
		text, _ := content(m.Body)
		q.Proposal = draftAction(t, text, ttl)
		if q.Proposal == nil {
			q.Action = api.TaskAction_TASK_ACTION_FAIL
			q.Failure = "Select a message containing readable text"
		} else {
			preference, err := c.Services().Workspace.ReadTaskMemory(ctx, connect.NewRequest(&api.ReadTaskMemoryRequest{TaskId: t.TaskId}))
			if err != nil {
				return err
			}
			// Apply style locally. Do not embed user memory in durable task events.
			switch strings.ToLower(strings.TrimSpace(preference.Msg.Text)) {
			case "bullets", "use bullet points", "use bullet points please", "使用列表":
				q.Proposal.Content = "• " + q.Proposal.Content
			}
			q.Action = api.TaskAction_TASK_ACTION_PROPOSE
		}
	case api.TaskState_TASK_STATE_APPROVED:
		q.Action = api.TaskAction_TASK_ACTION_PUBLISH
	default:
		return nil
	}
	result, err := c.Services().Tasks.UpdateTask(ctx, connect.NewRequest(q))
	if err != nil {
		return err
	}
	fmt.Printf("task %d run %d %s\n", t.TaskId, t.Run, result.Msg.Task.State)
	return nil
}

// previewFollowUp uses fictional input and never opens a service connection.
func previewFollowUp() string {
	t := &api.TaskSnapshot{TaskId: 7, Run: 1, Version: 3, ConversationId: 23, MessageId: 42}
	p := draftAction(t, "Confirm the delivery date", 300)
	return fmt.Sprintf("Offline example · task %d run %d version %d\n%s\nReview pending for %s. Sharing in the thread requires a separate confirmation.", t.TaskId, t.Run, t.Version, p.Content, p.Target)
}

func draftAction(t *api.TaskSnapshot, text string, ttl int32) *api.TaskProposal {
	body := []rune(strings.TrimSpace(text))
	// Decline ambiguous input rather than repeatedly proposing a draft the
	// server cannot display or store. Never silently rewrite its source.
	visible := false
	for _, r := range body {
		if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return nil
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			visible = true
		}
	}
	if !visible {
		return nil
	}
	// Leave room for the citation and a list marker in a 240-character action.
	if len(body) > 170 {
		body = append(body[:170], '…')
	}
	return &api.TaskProposal{Target: "sandbox/actions", TtlSeconds: ttl, Content: fmt.Sprintf("Action: %s\nSource: %d/%d", string(body), t.ConversationId, t.MessageId)}
}

// Rehearse both confirmation boundaries without reading credentials or calling a service.
func previewGroupAction(now time.Time) string {
	task := &api.TaskSnapshot{TaskId: 4, Run: 1, Version: 5, ConversationId: 23, MessageId: 42}
	proposal := draftAction(task, "Confirm the delivery date", 300)
	return fmt.Sprintf("Group #%d · task %d v%d\n%s\nSuggested deadline: %s\nOnly a member can confirm sharing. No assignment or thread reply is sent.", task.ConversationId, task.TaskId, task.Version, proposal.Content, now.UTC().Add(24*time.Hour).Format(time.RFC3339))
}
