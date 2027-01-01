package main

import (
	"strings"
	"testing"

	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
)

func TestDraftAction(t *testing.T) {
	s := &api.TaskSnapshot{ConversationId: 12, MessageId: 987654321098765432}
	for _, body := range []string{"  ", "\u200B", "abc\x00def", "\u202efake"} {
		if draftAction(s, body, 30) != nil {
			t.Fatal("invalid action")
		}
	}
	p := draftAction(s, strings.Repeat("🙂", 700), 30)
	if p.Target != "sandbox/actions" || p.TtlSeconds != 30 || !strings.HasSuffix(p.Content, "…\nSource: 12/987654321098765432") {
		t.Fatal("incorrect action or source")
	}
}
