package im

import "time"

// ConversationSequence is the per-conversation sequence allocator state.
type ConversationSequence struct {
	ConversationID string
	AppID          string
	LastSeq        int64
	LastActivityAt time.Time
}
