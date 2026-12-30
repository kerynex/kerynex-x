package kxutil_test

import (
	"testing"

	"github.com/kerynex/kerynex-x/kxutil"
)

func TestPrivateConversationID(t *testing.T) {
	id1 := kxutil.PrivateConversationID(10, 20)
	id2 := kxutil.PrivateConversationID(20, 10)
	if id1 != id2 {
		t.Errorf("PrivateConversationID(10,20) = %d, PrivateConversationID(20,10) = %d", id1, id2)
	}

	high := int32(id1 >> 32)
	low := int32(id1 & 0xFFFFFFFF)
	if high != 20 || low != 10 {
		t.Errorf("high=%d, low=%d, want 20, 10", high, low)
	}
}

func TestConversationType(t *testing.T) {
	privateID := kxutil.PrivateConversationID(10, 20)
	if !kxutil.IsPrivateConversation(privateID) {
		t.Error("expected PRIVATE")
	}
	if kxutil.IsGroupConversation(privateID) {
		t.Error("expected not GROUP")
	}

	groupID := int64(42)
	if !kxutil.IsGroupConversation(groupID) {
		t.Error("expected GROUP")
	}
	if kxutil.IsPrivateConversation(groupID) {
		t.Error("expected not PRIVATE")
	}
}

func TestConversationPeerID(t *testing.T) {
	convID := kxutil.PrivateConversationID(10, 20)
	if peer := kxutil.ConversationPeerID(convID, 10); peer != 20 {
		t.Errorf("peer for user 10 = %d, want 20", peer)
	}
	if peer := kxutil.ConversationPeerID(convID, 20); peer != 10 {
		t.Errorf("peer for user 20 = %d, want 10", peer)
	}
}

func TestConversationUserIDs(t *testing.T) {
	convID := kxutil.PrivateConversationID(5, 100)
	a, b := kxutil.ConversationUserIDs(convID)
	if a != 100 || b != 5 {
		t.Errorf("got (%d, %d), want (100, 5)", a, b)
	}

	a, b = kxutil.ConversationUserIDs(42)
	if a != 0 || b != 0 {
		t.Errorf("group got (%d, %d), want (0, 0)", a, b)
	}
}

func TestGroupIDFromConversation(t *testing.T) {
	if gid := kxutil.GroupIDFromConversation(42); gid != 42 {
		t.Errorf("got %d, want 42", gid)
	}
	privateID := kxutil.PrivateConversationID(10, 20)
	if gid := kxutil.GroupIDFromConversation(privateID); gid != 0 {
		t.Errorf("private got %d, want 0", gid)
	}
}

func TestWebhookSignVerify(t *testing.T) {
	secret := "test-secret"
	ts := kxutil.UnixNowString() // use current time to pass drift check
	body := []byte(`{"type":"message"}`)

	sig := kxutil.WebhookSign(secret, ts, body)
	if !kxutil.WebhookVerify(secret, sig, ts, body) {
		t.Error("valid signature rejected")
	}
	if kxutil.WebhookVerify(secret, "sha256=bad", ts, body) {
		t.Error("invalid signature accepted")
	}
	// Expired timestamp should fail.
	if kxutil.WebhookVerify(secret, sig, "1700000000", body) {
		t.Error("expired timestamp accepted")
	}
}

func TestInitDataSignVerify(t *testing.T) {
	secret := "agent-secret-key"

	params := make(map[string][]string)
	params["user"] = []string{`{"user_id":13}`}
	params["agent_user_id"] = []string{"42"}
	params["auth_date"] = []string{kxutil.UnixNowString()}
	params["platform"] = []string{"desktop"}

	hash := kxutil.InitDataSign(secret, params)
	params["hash"] = []string{hash}

	// Build query string using net/url.
	qs := ""
	for k, v := range params {
		if qs != "" {
			qs += "&"
		}
		qs += k + "=" + v[0]
	}

	result, err := kxutil.InitDataVerify(secret, qs)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if result.Get("user") != `{"user_id":13}` {
		t.Errorf("user = %q", result.Get("user"))
	}
}
