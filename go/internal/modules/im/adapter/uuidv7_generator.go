package adapter

import (
	"github.com/google/uuid"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// UUIDv7Generator adapts the google/uuid UUIDv7 generator to the IM domain
// port so conversation and message identifiers are generated server-side.
type UUIDv7Generator struct{}

var _ imdomain.UUIDv7Generator = UUIDv7Generator{}

// NewUUIDv7Generator constructs the production UUIDv7 generator adapter.
func NewUUIDv7Generator() UUIDv7Generator {
	return UUIDv7Generator{}
}

// NewUUIDv7 returns one canonical lowercase UUIDv7 string. Generator failures
// are mapped to a typed internal domain error without exposing their cause.
func (UUIDv7Generator) NewUUIDv7() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", imdomain.NewDomainError(imdomain.ErrorCodeInternal, err)
	}
	return id.String(), nil
}
