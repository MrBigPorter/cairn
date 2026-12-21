package identityrepo_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
)

type stubTxOutcome struct {
	commits     atomic.Int32
	rollbacks   atomic.Int32
	commitErr   error
	rollbackErr error
}

type stubConnector struct {
	outcome     *stubTxOutcome
	beginErr    error
	commitErr   error
	rollbackErr error
}

func (c stubConnector) Connect(context.Context) (driver.Conn, error) {
	return &stubConn{outcome: c.outcome, beginErr: c.beginErr, commitErr: c.commitErr, rollbackErr: c.rollbackErr}, nil
}

func (c stubConnector) Driver() driver.Driver { return stubDriver{} }

type stubDriver struct{}

func (stubDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("stub driver open is not used")
}

type stubConn struct {
	outcome     *stubTxOutcome
	beginErr    error
	commitErr   error
	rollbackErr error
}

func (*stubConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("stub prepare is not supported")
}
func (*stubConn) Close() error { return nil }
func (c *stubConn) Begin() (driver.Tx, error) {
	if c.beginErr != nil {
		return nil, c.beginErr
	}
	return &stubTx{outcome: c.outcome, commitErr: c.commitErr, rollbackErr: c.rollbackErr}, nil
}

type stubTx struct {
	outcome     *stubTxOutcome
	commitErr   error
	rollbackErr error
}

func (t *stubTx) Commit() error {
	t.outcome.commits.Add(1)
	return t.commitErr
}
func (t *stubTx) Rollback() error {
	t.outcome.rollbacks.Add(1)
	return t.rollbackErr
}

func newStubGormDB(t *testing.T, connector stubConnector) *gorm.DB {
	t.Helper()
	sqlDB := sql.OpenDB(connector)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		SkipDefaultTransaction: true,
		DisableAutomaticPing:   true,
		Logger:                 gormlogger.Discard,
	})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	return db
}

// Req: 平台访问令牌换发
// Type: negative
func TestTransactor_MapsDatabaseUnavailableToIdentitySentinel(t *testing.T) {
	const marker = "INTERNAL_BEGIN_MARKER_42"
	outcome := &stubTxOutcome{}
	db := newStubGormDB(t, stubConnector{outcome: outcome, beginErr: errors.New(marker)})
	transactor := identityrepo.NewTransactor(db)

	callbackCalled := false
	err := transactor.WithinTransaction(context.Background(), func(context.Context) error {
		callbackCalled = true
		return nil
	})
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("WithinTransaction() error = %v, want ErrPersistenceUnavailable", err)
	}
	if strings.Contains(err.Error(), marker) {
		t.Fatalf("WithinTransaction() error leaked cause: %v", err)
	}
	if callbackCalled {
		t.Fatal("callback ran after transaction begin failed")
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestTransactor_CommitsSuccessfulCallback(t *testing.T) {
	outcome := &stubTxOutcome{}
	db := newStubGormDB(t, stubConnector{outcome: outcome})
	transactor := identityrepo.NewTransactor(db)

	called := false
	err := transactor.WithinTransaction(context.Background(), func(context.Context) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("WithinTransaction() error = %v, want nil", err)
	}
	if !called {
		t.Fatal("callback was not called")
	}
	if outcome.commits.Load() != 1 || outcome.rollbacks.Load() != 0 {
		t.Fatalf("transaction outcome = commits:%d rollbacks:%d, want 1/0",
			outcome.commits.Load(), outcome.rollbacks.Load())
	}
}

// Req: 平台访问令牌换发
// Type: positive
func TestTransactor_PassesThroughCallbackDomainErrorWithoutMapping(t *testing.T) {
	outcome := &stubTxOutcome{}
	db := newStubGormDB(t, stubConnector{outcome: outcome})
	transactor := identityrepo.NewTransactor(db)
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
	if outcome.commits.Load() != 0 || outcome.rollbacks.Load() != 3 {
		t.Fatalf("transaction outcome = commits:%d rollbacks:%d, want 0/3",
			outcome.commits.Load(), outcome.rollbacks.Load())
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestTransactor_RejectsNilDB(t *testing.T) {
	transactor := identityrepo.NewTransactor(nil)
	err := transactor.WithinTransaction(context.Background(), func(context.Context) error { return nil })
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("WithinTransaction() error = %v, want ErrPersistenceUnavailable", err)
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestTransactor_MapsCommitFailureWithoutLeakingCause(t *testing.T) {
	const marker = "INTERNAL_COMMIT_MARKER_42"
	outcome := &stubTxOutcome{}
	db := newStubGormDB(t, stubConnector{outcome: outcome, commitErr: errors.New(marker)})
	transactor := identityrepo.NewTransactor(db)

	err := transactor.WithinTransaction(context.Background(), func(context.Context) error { return nil })
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) {
		t.Fatalf("WithinTransaction() error = %v, want ErrPersistenceUnavailable", err)
	}
	if strings.Contains(err.Error(), marker) {
		t.Fatalf("WithinTransaction() error leaked cause: %v", err)
	}
	if outcome.commits.Load() != 1 {
		t.Fatalf("commit attempts = %d, want 1", outcome.commits.Load())
	}
}

// Req: 平台访问令牌换发
// Type: adversarial
func TestTransactor_PreservesCallbackErrorWhenRollbackFails(t *testing.T) {
	const marker = "INTERNAL_ROLLBACK_MARKER_42"
	outcome := &stubTxOutcome{}
	db := newStubGormDB(t, stubConnector{outcome: outcome, rollbackErr: errors.New(marker)})
	transactor := identityrepo.NewTransactor(db)

	err := transactor.WithinTransaction(context.Background(), func(context.Context) error {
		return identitydomain.ErrForbidden
	})
	if !errors.Is(err, identitydomain.ErrForbidden) {
		t.Fatalf("WithinTransaction() error = %v, want ErrForbidden", err)
	}
	if strings.Contains(err.Error(), marker) {
		t.Fatalf("WithinTransaction() error leaked rollback cause: %v", err)
	}
	if outcome.rollbacks.Load() != 1 {
		t.Fatalf("rollback attempts = %d, want 1", outcome.rollbacks.Load())
	}
}

// Req: 平台访问令牌换发
// Type: negative
func TestRepository_NilHandleReturnsPersistenceUnavailable(t *testing.T) {
	repo := identityrepo.NewIdentityRepository(nil)
	_, found, err := repo.FindAppByID(context.Background(), "11111111-1111-4111-8111-111111111111")
	if !errors.Is(err, identitydomain.ErrPersistenceUnavailable) || found {
		t.Fatalf("FindAppByID() = (found=%v, err=%v), want (false, ErrPersistenceUnavailable)", found, err)
	}
}
