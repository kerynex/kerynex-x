package kxproto

import (
	sharedv1 "github.com/kerynex/kerynex-proto/gen/go/shared/v1"

	"github.com/kerynex/kerynex-x/kxutil"
)

// ConversationType returns the proto ConversationType enum for a conversation ID.
func ConversationType(conversationID int64) sharedv1.ConversationType {
	if kxutil.IsGroupConversation(conversationID) {
		return sharedv1.ConversationType_CONVERSATION_TYPE_GROUP
	}
	return sharedv1.ConversationType_CONVERSATION_TYPE_PRIVATE
}
