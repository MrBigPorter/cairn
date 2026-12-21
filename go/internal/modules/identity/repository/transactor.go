package identityrepo

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// Transactor adapts the platform GORM transaction helper to the identity
// domain's Transactor port and maps database availability errors to the
// identity persistence sentinel.
type Transactor struct {
	db *gorm.DB
}

// NewTransactor constructs a Transactor over a GORM database handle.
func NewTransactor(db *gorm.DB) *Transactor {
	return &Transactor{db: db}
}

// WithinTransaction runs fn atomically, preserving callback domain errors and
// mapping database begin/commit failures to ErrPersistenceUnavailable.
func (t *Transactor) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if t == nil || t.db == nil {
		return fmt.Errorf("%w: transaction manager unavailable", identitydomain.ErrPersistenceUnavailable)
	}
	err := database.WithinTransaction(ctx, t.db, fn)
	if err == nil {
		return nil
	}
	if errors.Is(err, identitydomain.ErrInvalidIdentityInput) ||
		errors.Is(err, identitydomain.ErrInvalidCredential) ||
		errors.Is(err, identitydomain.ErrCredentialDisabled) ||
		errors.Is(err, identitydomain.ErrForbidden) ||
		errors.Is(err, identitydomain.ErrScopeNotAllowed) ||
		errors.Is(err, identitydomain.ErrIdentitySourceNotAllowed) ||
		errors.Is(err, identitydomain.ErrPersistenceUnavailable) ||
		errors.Is(err, identitydomain.ErrNotFound) {
		return err
	}
	if errors.Is(err, database.ErrDatabaseUnavailable) {
		return fmt.Errorf("%w: %s", identitydomain.ErrPersistenceUnavailable, err.Error())
	}
	return err
}
