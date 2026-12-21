package integration_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	identityrepo "github.com/MrBigPorter/cairn/go/internal/modules/identity/repository"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestGormTransaction_ModelAndRawShareTransaction(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	provider := identityrepo.NewProvisioningRepository(pool.gorm)

	const modelCode = "gorm-tx-model"
	const rawCode = "gorm-tx-raw"

	var savedSource identitydomain.AppIdentitySource
	var rawObserved int64
	err := database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		app, err := provider.CreateApp(txCtx, identitydomain.AppCreateInput{
			Code: modelCode,
			Name: "Model App",
		})
		if err != nil {
			return err
		}
		if app.Code != modelCode || app.ID == "" {
			return errors.New("created app missing fields")
		}

		tx := database.FromContext(txCtx, pool.gorm)
		if err := tx.WithContext(txCtx).Raw(
			`SELECT count(*) FROM apps WHERE code = $1`, modelCode,
		).Scan(&rawObserved).Error; err != nil {
			return err
		}
		if err := tx.WithContext(txCtx).Exec(
			`INSERT INTO apps (code, name) VALUES ($1, $1)`, rawCode,
		).Error; err != nil {
			return err
		}

		savedSource, err = provider.AddIdentitySource(txCtx, rawCode, "issuer", "audience")
		return err
	})
	if err != nil {
		t.Fatalf("WithinTransaction() error = %v", err)
	}
	if rawObserved != 1 {
		t.Fatalf("raw query inside transaction saw count = %d, want 1", rawObserved)
	}
	if savedSource.AppID == "" {
		t.Fatal("AddIdentitySource() did not see the raw-inserted app")
	}

	var appCount, sourceCount int64
	if err := pool.gorm.WithContext(ctx).Raw(
		`SELECT count(*) FROM apps WHERE code IN ($1, $2)`, modelCode, rawCode,
	).Scan(&appCount).Error; err != nil {
		t.Fatalf("count apps after commit: %v", err)
	}
	if appCount != 2 {
		t.Fatalf("committed app count = %d, want 2", appCount)
	}
	if err := pool.gorm.WithContext(ctx).Raw(
		`SELECT count(*) FROM app_identity_sources WHERE app_id = $1::uuid`, savedSource.AppID,
	).Scan(&sourceCount).Error; err != nil {
		t.Fatalf("count identity sources after commit: %v", err)
	}
	if sourceCount != 1 {
		t.Fatalf("committed identity source count = %d, want 1", sourceCount)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestGormTransaction_RollsBackModelAndRawTogether(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	provider := identityrepo.NewProvisioningRepository(pool.gorm)
	sentinel := errors.New("gorm rollback sentinel")

	err := database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		if _, err := provider.CreateApp(txCtx, identitydomain.AppCreateInput{
			Code: "gorm-rb-model", Name: "Rollback Model",
		}); err != nil {
			return err
		}
		tx := database.FromContext(txCtx, pool.gorm)
		if err := tx.WithContext(txCtx).Exec(
			`INSERT INTO apps (code, name) VALUES ($1, $1)`, "gorm-rb-raw",
		).Error; err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithinTransaction() error = %v, want sentinel", err)
	}

	var count int64
	if err := pool.gorm.WithContext(ctx).Raw(
		`SELECT count(*) FROM apps WHERE code IN ($1, $2)`, "gorm-rb-model", "gorm-rb-raw",
	).Scan(&count).Error; err != nil {
		t.Fatalf("count apps after rollback: %v", err)
	}
	if count != 0 {
		t.Fatalf("rows after rollback = %d, want 0", count)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestGormTransaction_NestedJoinsOuterTransaction(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	provider := identityrepo.NewProvisioningRepository(pool.gorm)
	sentinel := errors.New("outer rollback sentinel")

	err := database.WithinTransaction(ctx, pool.gorm, func(outerCtx context.Context) error {
		if _, err := provider.CreateApp(outerCtx, identitydomain.AppCreateInput{
			Code: "gorm-nested-outer", Name: "Nested Outer",
		}); err != nil {
			return err
		}
		if err := database.WithinTransaction(outerCtx, pool.gorm, func(innerCtx context.Context) error {
			_, err := provider.CreateApp(innerCtx, identitydomain.AppCreateInput{
				Code: "gorm-nested-inner", Name: "Nested Inner",
			})
			return err
		}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithinTransaction() error = %v, want sentinel", err)
	}

	var count int64
	if err := pool.gorm.WithContext(ctx).Raw(
		`SELECT count(*) FROM apps WHERE code IN ($1, $2)`,
		"gorm-nested-outer", "gorm-nested-inner",
	).Scan(&count).Error; err != nil {
		t.Fatalf("count apps after nested rollback: %v", err)
	}
	if count != 0 {
		t.Fatalf("nested rows after outer rollback = %d, want 0", count)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestGormTransaction_PanicRollsBackAndRepanics(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	provider := identityrepo.NewProvisioningRepository(pool.gorm)
	panicValue := &struct{ marker string }{marker: "gorm-panic-marker"}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
			if _, err := provider.CreateApp(txCtx, identitydomain.AppCreateInput{
				Code: "gorm-panic", Name: "Panic App",
			}); err != nil {
				return err
			}
			panic(panicValue)
		})
	}()
	if recovered != panicValue {
		t.Fatalf("recovered panic = %v, want original panic value", recovered)
	}

	var count int64
	if err := pool.gorm.WithContext(ctx).Raw(
		`SELECT count(*) FROM apps WHERE code = $1`, "gorm-panic",
	).Scan(&count).Error; err != nil {
		t.Fatalf("count apps after panic rollback: %v", err)
	}
	if count != 0 {
		t.Fatalf("rows after panic rollback = %d, want 0", count)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: negative
func TestGormTransaction_CanceledContextPropagatesAndRollsBack(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	provider := identityrepo.NewProvisioningRepository(pool.gorm)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := database.WithinTransaction(ctx, pool.gorm, func(txCtx context.Context) error {
		if _, err := provider.CreateApp(txCtx, identitydomain.AppCreateInput{
			Code: "gorm-cancel", Name: "Canceled App",
		}); err != nil {
			return err
		}
		cancel()
		tx := database.FromContext(txCtx, pool.gorm)
		return tx.WithContext(txCtx).Exec(`SELECT 1`).Error
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WithinTransaction() error = %v, want context.Canceled", err)
	}

	verifyCtx, verifyCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer verifyCancel()
	var count int64
	if err := pool.gorm.WithContext(verifyCtx).Raw(
		`SELECT count(*) FROM apps WHERE code = $1`, "gorm-cancel",
	).Scan(&count).Error; err != nil {
		t.Fatalf("count apps after cancellation: %v", err)
	}
	if count != 0 {
		t.Fatalf("rows after cancellation rollback = %d, want 0", count)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: adversarial
func TestGormErrorTranslation_RecordNotFoundAndSQLState(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()

	t.Run("gorm not found", func(t *testing.T) {
		var row struct {
			ID string `gorm:"column:id"`
		}
		err := pool.gorm.WithContext(ctx).
			Table("apps").
			Select("id::text AS id").
			Where("code = ?", "missing-code").
			Take(&row).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("Take() error = %v, want gorm.ErrRecordNotFound", err)
		}
	})

	t.Run("repository translates not found", func(t *testing.T) {
		repo := identityrepo.NewIdentityRepository(pool.gorm)
		_, found, err := repo.FindAppByID(ctx, newTestUUID(t, pool))
		if err != nil || found {
			t.Fatalf("FindAppByID() = found:%v err:%v, want false/nil", found, err)
		}
	})

	t.Run("real SQLSTATE is readable", func(t *testing.T) {
		execSQL(t, pool, `INSERT INTO apps (code, name) VALUES ('gorm-conflict', 'Conflict')`)
		err := pool.Exec(ctx, `INSERT INTO apps (code, name) VALUES ('gorm-conflict', 'Conflict')`)
		if got := database.SQLState(err); got != "23505" {
			t.Fatalf("SQLState() = %q (err=%v), want 23505", got, err)
		}
	})

	t.Run("provisioning maps conflict and redacts driver details", func(t *testing.T) {
		provider := identityrepo.NewProvisioningRepository(pool.gorm)
		const marker = "gorm-redact-marker"
		if _, err := provider.CreateApp(ctx, identitydomain.AppCreateInput{
			Code: marker, Name: "Redacted",
		}); err != nil {
			t.Fatalf("initial CreateApp() error = %v", err)
		}
		_, err := provider.CreateApp(ctx, identitydomain.AppCreateInput{
			Code: marker, Name: "Redacted",
		})
		if !errors.Is(err, identitydomain.ErrInvalidIdentityInput) {
			t.Fatalf("duplicate CreateApp() error = %v, want ErrInvalidIdentityInput", err)
		}
		for _, forbidden := range []string{marker, "23505", "SQLSTATE", "duplicate key", "apps_code_uq", "INSERT INTO"} {
			if strings.Contains(err.Error(), forbidden) {
				t.Fatalf("duplicate CreateApp() error leaked %q: %v", forbidden, err)
			}
		}
	})
}

// Req: IM 运行时、迁移与生产安全基线
// Type: security
func TestGormLogger_DoesNotLogSensitiveSQLParameters(t *testing.T) {
	_, pool := setupIdentityRepositoryDatabase(t)
	ctx := t.Context()
	const secret = "SYNTHETIC_MESSAGE_BODY_MARKER_42"

	if pool.gorm.Logger != gormlogger.Discard {
		t.Fatalf("gorm logger = %T, want gormlogger.Discard", pool.gorm.Logger)
	}

	var buf bytes.Buffer
	original := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(original) })

	if err := pool.gorm.WithContext(ctx).Exec(
		`SELECT missing_column FROM apps WHERE code = $1`, secret,
	).Error; err == nil {
		t.Fatal("query with missing column succeeded, want error")
	}
	if strings.Contains(buf.String(), secret) {
		t.Fatalf("log output leaked SQL parameter: %q", buf.String())
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: lifecycle
func TestDatabaseOpen_CloseIsIdempotentAndQueriesFailAfterClose(t *testing.T) {
	dbURL := createTempDatabase(t, testDatabaseURL(t))
	db, closeFn, err := database.Open(testDatabaseConfig(dbURL), "gorm-close-test")
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.WithContext(ctx).Exec(`SELECT 1`).Error; err != nil {
		t.Fatalf("query before close error = %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			closeFn()
		}()
	}
	wg.Wait()
	closeFn()

	if err := db.WithContext(ctx).Exec(`SELECT 1`).Error; err == nil {
		t.Fatal("query after close = nil, want error")
	}
}
