package identityrepo_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/gateway/repository/identity"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

type stubTxRunner struct {
	calls int
	err   error
}

func (r *stubTxRunner) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	r.calls++
	if r.err != nil {
		return r.err
	}
	return fn(ctx)
}

// Req: 平台访问令牌换发
// Type: negative
func TestTransactor_MapsDatabaseUnavailableToIdentitySentinel(t *testing.T) {
	runner := &stubTxRunner{err: fmt.Errorf("%w: begin transaction", database.ErrDatabaseUnavailable)}
	transactor := identityrepo.NewTransactor(runner)
	err := transactor.WithinTransaction(context.Background(), func(context.Context) error { return nil })
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("WithinTransaction() error = %v, want ErrPersistenceUnavailable", err)
	}
	if runner.calls != 1 {
		t.Fatalf("runner calls = %d, want 1", runner.calls)
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping(t *testing.T) {
	runner := &stubTxRunner{}
	transactor := identityrepo.NewTransactor(runner)
	for _, sentinel := range []error{
		identitydomain.ErrCredentialDisabled,
		identitydomain.ErrForbidden,
		identitydomain.ErrPersistenceUnavailable,
	} {
		err := transactor.WithinTransaction(context.Background(), func(context.Context) error { return sentinel })
		if !errors.Is(err, sentinel) {
			t.Fatalf("WithinTransaction() error = %v, want %v", err, sentinel)
		}
	}
	if runner.calls != 3 {
		t.Fatalf("runner calls = %d, want 3", runner.calls)
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestTransactor_RejectsNilRunner(t *testing.T) {
	transactor := identityrepo.NewTransactor(nil)
	err := transactor.WithinTransaction(context.Background(), func(context.Context) error { return nil })
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("WithinTransaction() error = %v, want ErrPersistenceUnavailable", err)
	}
}
