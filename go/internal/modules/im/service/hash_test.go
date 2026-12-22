package im

import (
	"bytes"
	"encoding/hex"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// Req: 消息请求幂等
// Type: positive
func TestHashSendRequest_FixedVector(t *testing.T) {
	got := hashSendRequest("conversation-1", imdomain.MessageTypeText, "hello", []byte(`{}`))
	want, err := hex.DecodeString("2c89157399a31fd97ae257d3cedded33246c1de22e11950160d6653c24a8df3a")
	if err != nil {
		t.Fatalf("decode fixed vector: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("hashSendRequest() = %x, want %x", got, want)
	}
}

// Req: 消息请求幂等
// Type: negative
func TestHashSendRequest_LengthPrefixesPreventFieldBoundaryCollision(t *testing.T) {
	first := hashSendRequest("ab", imdomain.MessageTypeText, "c", []byte(`{}`))
	second := hashSendRequest("a", imdomain.MessageType("bTEXT"), "c", []byte(`{}`))
	if bytes.Equal(first, second) {
		t.Fatal("hashSendRequest() collided across shifted field boundaries")
	}
}

// Req: 消息请求幂等
// Type: negative
func TestHashSendRequest_ChangesWithNormalizedFields(t *testing.T) {
	baseline := hashSendRequest("conversation-1", imdomain.MessageTypeText, "hello", []byte(`{}`))
	tests := []struct {
		name           string
		conversationID string
		messageType    imdomain.MessageType
		content        string
		meta           []byte
	}{
		{name: "conversation id", conversationID: "conversation-2", messageType: imdomain.MessageTypeText, content: "hello", meta: []byte(`{}`)},
		{name: "message type", conversationID: "conversation-1", messageType: imdomain.MessageTypeImage, content: "hello", meta: []byte(`{}`)},
		{name: "content", conversationID: "conversation-1", messageType: imdomain.MessageTypeText, content: "hello!", meta: []byte(`{}`)},
		{name: "meta", conversationID: "conversation-1", messageType: imdomain.MessageTypeText, content: "hello", meta: []byte(`{"width":1}`)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := hashSendRequest(tc.conversationID, tc.messageType, tc.content, tc.meta)
			if bytes.Equal(got, baseline) {
				t.Fatalf("hashSendRequest() did not change when %s changed", tc.name)
			}
		})
	}
}

// Req: 消息请求幂等
// Type: positive
func TestHashIdempotencyKey_IsRawSHA256(t *testing.T) {
	got := hashIdempotencyKey("abc")
	want, err := hex.DecodeString("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
	if err != nil {
		t.Fatalf("decode fixed vector: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("hashIdempotencyKey() = %x, want %x", got, want)
	}
}
