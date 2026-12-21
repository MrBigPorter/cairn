package identity

import (
	"context"
	"sync"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
)

type fakeAuditSink struct {
	mu      sync.Mutex
	records []identitydomain.AuditRecord
}

func (s *fakeAuditSink) EmitAudit(_ context.Context, record identitydomain.AuditRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record.Fields.Scopes = append([]string(nil), record.Fields.Scopes...)
	s.records = append(s.records, record)
}

func (s *fakeAuditSink) recordsSnapshot() []identitydomain.AuditRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]identitydomain.AuditRecord, len(s.records))
	copy(out, s.records)
	return out
}
