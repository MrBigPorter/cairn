package imrepo

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// Transactor adapts the platform GORM transaction helper to the IM Transactor
// port. It preserves domain errors and maps database availability failures to
// im.ErrServiceUnavailable without exposing driver details.
type Transactor struct {
	db *gorm.DB
}

var _ imdomain.Transactor = (*Transactor)(nil)

// NewTransactor constructs a Transactor over a GORM database handle.
func NewTransactor(db *gorm.DB) *Transactor {
	return &Transactor{db: db}
}

// WithinTransaction runs fn atomically, preserving IM domain errors and mapping
// database begin/commit failures to ErrServiceUnavailable.
func (t *Transactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if t == nil || t.db == nil {
		return fmt.Errorf("%w: transaction manager unavailable", imdomain.ErrServiceUnavailable)
	}
	err := database.WithinTransaction(ctx, t.db, fn)
	if err == nil {
		return nil
	}
	if _, ok := imdomain.CodeOf(err); ok {
		return err
	}
	if errors.Is(err, database.ErrDatabaseUnavailable) {
		return imPersistenceError("within transaction")
	}
	return err
}
