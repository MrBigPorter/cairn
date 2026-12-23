package adapter

import (
	"testing"

	"github.com/google/uuid"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储
// Type: positive
func TestUUIDv7Generator_ProducesCanonicalVersion7Identifiers(t *testing.T) {
	generator := NewUUIDv7Generator()
	var _ imdomain.UUIDv7Generator = generator

	seen := make(map[string]struct{}, 128)
	for i := 0; i < 128; i++ {
		id, err := generator.NewUUIDv7()
		if err != nil {
			t.Fatalf("NewUUIDv7() error = %v", err)
		}
		parsed, err := uuid.Parse(id)
		if err != nil {
			t.Fatalf("NewUUIDv7() returned unparseable ID %q: %v", id, err)
		}
		if parsed.Version() != 7 {
			t.Fatalf("NewUUIDv7() version = %d, want 7; id=%q", parsed.Version(), id)
		}
		if parsed.Variant() != uuid.RFC4122 {
			t.Fatalf("NewUUIDv7() variant = %v, want RFC4122; id=%q", parsed.Variant(), id)
		}
		if parsed.String() != id {
			t.Fatalf("NewUUIDv7() = %q, want canonical lowercase form %q", id, parsed.String())
		}
		if _, duplicate := seen[id]; duplicate {
			t.Fatalf("NewUUIDv7() produced duplicate ID %q", id)
		}
		seen[id] = struct{}{}
	}
}
