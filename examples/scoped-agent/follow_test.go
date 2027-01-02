package main

import (
	"strings"
	"testing"
	"time"

	api "github.com/kerynex/kerynex-proto/gen/go/api/v1"
)

// A deterministic, offline rehearsal with no service credentials.
func TestFollowUpPreview(t *testing.T) {
	t.Setenv("KERYNEX_TOKEN", "never-print-this-value")
	preview := previewFollowUp()
	if strings.Contains(preview, "never-print-this-value") || !strings.Contains(preview, "task 7 run 1 version 3") || !strings.Contains(preview, "Source: 23/42") {
		t.Fatal("invalid offline rehearsal")
	}
	s := &api.TaskSnapshot{TaskId: 7, Run: 1, ConversationId: 23, MessageId: 42}
	p := draftAction(s, "Confirm the delivery date", 300)
	if p == nil || p.Target != "sandbox/actions" || !strings.Contains(p.Content, "Source: 23/42") || p.TtlSeconds != 300 {
		t.Fatal("unexpected preview")
	}
	if draftAction(s, "\u202ehidden", 300) != nil {
		t.Fatal("unsafe directional override")
	}
}

func TestGroupPreview(t *testing.T) {
	t.Setenv("KERYNEX_TOKEN", "private-sentinel")
	got := previewGroupAction(time.Unix(0, 0))
	for _, want := range []string{"Group #23", "Source: 23/42", "1970-01-02T00:00:00Z", "Only a member"} {
		if !strings.Contains(got, want) {
			t.Fatal("missing confirmation detail")
		}
	}
	if strings.Contains(got, "private-sentinel") {
		t.Fatal("preview accessed a secret")
	}
}
