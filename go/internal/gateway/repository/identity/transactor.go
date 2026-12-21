package identityrepo

import (
	"context"
	"errors"
	"fmt"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// TransactionRunner runs a callback in a database transaction.
type TransactionRunner interface {
	WithinTransaction(ctx context.Context, fn func(context.Context) error) error
}

// Transactor adapts the platform transaction manager to the identity domain's
// Transactor port and maps database availability errors to the identity
// persistence sentinel.
type Transactor struct {
	runner TransactionRunner
}

// NewTransactor constructs a Transactor over runner (for example
// database.NewTxManager(pool)).
func NewTransactor(runner TransactionRunner) *Transactor {
	return &Transactor{runner: runner}
}

// WithinTransaction runs fn atomically, preserving callback domain errors and
// mapping database begin/commit failures to ErrPersistenceUnavailable.
func (t *Transactor) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if t == nil || t.runner == nil {
		return fmt.Errorf("%w: transaction manager unavailable", identitydomain.ErrPersistenceUnavailable)
	}
	err := t.runner.WithinTransaction(ctx, fn)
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
		return fmt.Errorf("%w: %v", identitydomain.ErrPersistenceUnavailable, err)
	}
	return err
}
