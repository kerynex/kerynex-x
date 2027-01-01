package main

import (
	"strings"
	"testing"

	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
)

func TestDraftAction(t *testing.T) {
	s := &api.TaskSnapshot{ConversationId: 12, MessageId: 987654321098765432}
	if draftAction(s, "  ", 30) != nil {
		t.Fatal("empty action")
	}
	p := draftAction(s, strings.Repeat("🙂", 700), 30)
	if p.Target != "sandbox/actions" || p.TtlSeconds != 30 || !strings.HasSuffix(p.Content, "…\nSource: 12/987654321098765432") {
		t.Fatal("incorrect action or source")
	}
}
