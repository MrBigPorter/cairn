package integration_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

var identityTables = []string{
	"apps",
	"api_keys",
	"app_identity_sources",
	"accounts",
	"external_identities",
	"principals",
	"participants",
}

func openMigrationTestPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := database.NewPool(testDatabaseConfig(databaseURL), "gateway-migration-test")
	if err != nil {
		t.Fatalf("NewPool() error = %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func tableExists(t *testing.T, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = $1
	)`, table).Scan(&exists); err != nil {
		t.Fatalf("check table %s: %v", table, err)
	}
	return exists
}

func execSQL(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func queryID(t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&id); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return id
}

func expectSQLFailure(t *testing.T, pool *pgxpool.Pool, name, query string, args ...any) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		if _, err := pool.Exec(context.Background(), query, args...); err == nil {
			t.Fatalf("statement succeeded, want constraint error: %s", query)
		}
	})
}

func createIdentityFixtures(t *testing.T, pool *pgxpool.Pool) (appID, secondAppID, accountID, principalID string) {
	t.Helper()
	appID = queryID(t, pool, `INSERT INTO apps (code, name) VALUES ('joymini', 'JoyMini') RETURNING id::text`)
	secondAppID = queryID(t, pool, `INSERT INTO apps (code, name) VALUES ('partner', 'Partner') RETURNING id::text`)
	accountID = queryID(t, pool, `INSERT INTO accounts DEFAULT VALUES RETURNING id::text`)
	principalID = queryID(t, pool, `INSERT INTO principals (app_id, account_id, principal_type, display_name)
		VALUES ($1::uuid, $2::uuid, 'HUMAN', 'Joy User') RETURNING id::text`, appID, accountID)
	return appID, secondAppID, accountID, principalID
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestIdentityMigration_CreatesSchemaConstraintsAndRuntimeGrants(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	pool := openMigrationTestPool(t, dbURL)
	ctx := context.Background()

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	for _, table := range identityTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("migration did not create table %s", table)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("table %s contains %d seeded rows, want 0", table, count)
		}
	}

	appID, secondAppID, accountID, principalID := createIdentityFixtures(t, pool)
	keyHash := `decode(repeat('ab', 32), 'hex')`

	// apps constraints
	expectSQLFailure(t, pool, "duplicate app code", `INSERT INTO apps (code, name) VALUES ('joymini', 'Duplicate')`)
	expectSQLFailure(t, pool, "non-normalized app code", `INSERT INTO apps (code, name) VALUES ('JoyMini', 'Upper')`)
	expectSQLFailure(t, pool, "invalid app status", `INSERT INTO apps (code, name, status) VALUES ('billing', 'Billing', 'PAUSED')`)

	// api_keys constraints
	apiKeyID := queryID(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'client', 'abcd1234', `+keyHash+`, ARRAY['im']::text[]) RETURNING id::text`, appID)
	expectSQLFailure(t, pool, "duplicate app key name", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'client', 'abcd5678', `+keyHash+`, ARRAY['im']::text[])`, appID)
	expectSQLFailure(t, pool, "duplicate key prefix", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'admin', 'abcd1234', `+keyHash+`, ARRAY['im']::text[])`, appID)
	expectSQLFailure(t, pool, "empty scopes", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'empty', 'empty123', `+keyHash+`, ARRAY[]::text[])`, appID)
	expectSQLFailure(t, pool, "unknown scope", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'ai', 'unknown123', `+keyHash+`, ARRAY['ai']::text[])`, appID)
	expectSQLFailure(t, pool, "wrong key hash length", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'short', 'short123', decode('ab', 'hex'), ARRAY['im']::text[])`, appID)
	expectSQLFailure(t, pool, "revoked without revoked_at", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes, status)
		VALUES ($1::uuid, 'revoked-no-ts', 'rvk00001', `+keyHash+`, ARRAY['im']::text[], 'REVOKED')`, appID)
	expectSQLFailure(t, pool, "active with revoked_at", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes, status, revoked_at)
		VALUES ($1::uuid, 'active-with-ts', 'act00001', `+keyHash+`, ARRAY['im']::text[], 'ACTIVE', now())`, appID)
	execSQL(t, pool, `UPDATE api_keys SET status = 'REVOKED', revoked_at = now() WHERE id = $1::uuid`, apiKeyID)
	// Restore an active key for later mapping uniqueness checks.
	execSQL(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes, status, revoked_at)
		VALUES ($1::uuid, 'rotated', 'rot00001', `+keyHash+`, ARRAY['im']::text[], 'REVOKED', now())`, appID)

	// app_identity_sources constraints
	execSQL(t, pool, `INSERT INTO app_identity_sources (app_id, provider, issuer) VALUES ($1::uuid, 'joymini', 'user')`, appID)
	expectSQLFailure(t, pool, "duplicate identity source", `INSERT INTO app_identity_sources (app_id, provider, issuer)
		VALUES ($1::uuid, 'joymini', 'user')`, appID)
	expectSQLFailure(t, pool, "uppercase provider", `INSERT INTO app_identity_sources (app_id, provider, issuer)
		VALUES ($1::uuid, 'JoyMini', 'user')`, appID)
	expectSQLFailure(t, pool, "uppercase issuer", `INSERT INTO app_identity_sources (app_id, provider, issuer)
		VALUES ($1::uuid, 'joymini', 'User')`, appID)

	// accounts status
	expectSQLFailure(t, pool, "invalid account status", `INSERT INTO accounts (status) VALUES ('LOCKED')`)

	// external_identities constraints
	execSQL(t, pool, `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, 'joymini', 'user', '42')`, accountID)
	expectSQLFailure(t, pool, "duplicate external identity", `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, 'joymini', 'user', '42')`, accountID)
	expectSQLFailure(t, pool, "leading space subject", `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, 'joymini', 'user', ' 42')`, accountID)
	expectSQLFailure(t, pool, "control char subject", `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, 'joymini', 'user', E'42\n43')`, accountID)
	expectSQLFailure(t, pool, "empty subject", `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, 'joymini', 'user', '')`, accountID)
	expectSQLFailure(t, pool, "too long subject", `INSERT INTO external_identities (account_id, provider, issuer, subject)
		VALUES ($1::uuid, 'joymini', 'user', repeat('x', 256))`, accountID)

	// principals constraints
	expectSQLFailure(t, pool, "duplicate app account principal", `INSERT INTO principals (app_id, account_id, principal_type)
		VALUES ($1::uuid, $2::uuid, 'HUMAN')`, appID, accountID)
	execSQL(t, pool, `INSERT INTO principals (app_id, account_id, principal_type)
		VALUES ($1::uuid, $2::uuid, 'HUMAN')`, secondAppID, accountID)
	expectSQLFailure(t, pool, "HUMAN requires account", `INSERT INTO principals (app_id, principal_type)
		VALUES ($1::uuid, 'HUMAN')`, appID)
	expectSQLFailure(t, pool, "OPERATOR requires account", `INSERT INTO principals (app_id, principal_type)
		VALUES ($1::uuid, 'OPERATOR')`, appID)
	execSQL(t, pool, `INSERT INTO principals (app_id, principal_type) VALUES ($1::uuid, 'BOT')`, appID)
	expectSQLFailure(t, pool, "invalid principal type", `INSERT INTO principals (app_id, principal_type)
		VALUES ($1::uuid, 'awaiting_human')`, appID)
	expectSQLFailure(t, pool, "invalid principal status", `INSERT INTO principals (app_id, principal_type, status)
		VALUES ($1::uuid, 'BOT', 'DELETED')`, secondAppID)

	// participants constraints
	participantID := queryID(t, pool, `INSERT INTO participants (app_id, principal_id, participant_type)
		VALUES ($1::uuid, $2::uuid, 'HUMAN') RETURNING id::text`, appID, principalID)
	expectSQLFailure(t, pool, "duplicate participant principal", `INSERT INTO participants (app_id, principal_id, participant_type)
		VALUES ($1::uuid, $2::uuid, 'HUMAN')`, appID, principalID)
	expectSQLFailure(t, pool, "participant app mismatch", `INSERT INTO participants (app_id, principal_id, participant_type)
		VALUES ($1::uuid, $2::uuid, 'HUMAN')`, secondAppID, principalID)
	expectSQLFailure(t, pool, "invalid participant type", `INSERT INTO participants (app_id, principal_id, participant_type)
		VALUES ($1::uuid, $2::uuid, 'awaiting_human')`, appID, principalID)
	expectSQLFailure(t, pool, "invalid participant status", `INSERT INTO participants (app_id, principal_id, participant_type, status)
		VALUES ($1::uuid, $2::uuid, 'HUMAN', 'INACTIVE')`, appID, queryID(t, pool, `INSERT INTO principals (app_id, principal_type) VALUES ($1::uuid, 'BOT') RETURNING id::text`, appID))

	// Required query indexes exist.
	for _, index := range []string{
		"uq_principals_app_account",
		"idx_principals_app_status",
		"idx_external_identities_account_id",
		"idx_api_keys_app_status",
		"idx_participants_app_status",
	} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1)`, index).Scan(&exists); err != nil {
			t.Fatalf("check index %s: %v", index, err)
		}
		if !exists {
			t.Errorf("missing index %s", index)
		}
	}

	// Runtime role receives DML only, never DDL, and can write all identity tables.
	var roleExists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime')`).Scan(&roleExists); err != nil {
		t.Fatalf("check runtime role: %v", err)
	}
	if !roleExists {
		t.Fatal("cairn_runtime role is required for runtime grant verification")
	}
	for _, table := range identityTables {
		var canSelect, canInsert, canUpdate, canDelete bool
		if err := pool.QueryRow(ctx, `SELECT
			has_table_privilege('cairn_runtime', $1, 'SELECT'),
			has_table_privilege('cairn_runtime', $1, 'INSERT'),
			has_table_privilege('cairn_runtime', $1, 'UPDATE'),
			has_table_privilege('cairn_runtime', $1, 'DELETE')`, table).
			Scan(&canSelect, &canInsert, &canUpdate, &canDelete); err != nil {
			t.Fatalf("check runtime privileges on %s: %v", table, err)
		}
		if !canSelect || !canInsert || !canUpdate {
			t.Errorf("runtime DML privileges on %s = select:%v insert:%v update:%v", table, canSelect, canInsert, canUpdate)
		}
		wantDelete := table == "accounts"
		if canDelete != wantDelete {
			t.Errorf("runtime DELETE privilege on %s = %v, want %v", table, canDelete, wantDelete)
		}
	}
	var schemaCreate bool
	if err := pool.QueryRow(ctx, `SELECT has_schema_privilege('cairn_runtime', 'public', 'CREATE')`).Scan(&schemaCreate); err != nil {
		t.Fatalf("check runtime schema privilege: %v", err)
	}
	if schemaCreate {
		t.Error("cairn_runtime must not have CREATE on public schema")
	}

	ddlTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin DDL tx: %v", err)
	}
	if _, err := ddlTx.Exec(ctx, `SET LOCAL ROLE cairn_runtime`); err != nil {
		_ = ddlTx.Rollback(ctx)
		t.Fatalf("set local role: %v", err)
	}
	if _, err := ddlTx.Exec(ctx, `CREATE TABLE runtime_ddl_forbidden (id integer)`); err == nil {
		_ = ddlTx.Rollback(ctx)
		t.Fatal("runtime role executed DDL, want permission denied")
	}
	_ = ddlTx.Rollback(ctx)

	insertTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin DML tx: %v", err)
	}
	if _, err := insertTx.Exec(ctx, `SET LOCAL ROLE cairn_runtime`); err != nil {
		_ = insertTx.Rollback(ctx)
		t.Fatalf("set local role: %v", err)
	}
	if _, err := insertTx.Exec(ctx, `INSERT INTO apps (code, name) VALUES ('runtime_written', 'Runtime')`); err != nil {
		_ = insertTx.Rollback(ctx)
		t.Fatalf("runtime role DML insert failed: %v", err)
	}
	_ = insertTx.Rollback(ctx)

	_, _, _, _ = participantID, apiKeyID, appID, secondAppID
	_, _ = accountID, principalID
}

// Req: IM 纯 Go 契约与测试基线
// Type: positive
func TestIdentityMigration_DownAndReapply(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	pool := openMigrationTestPool(t, dbURL)

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	for _, table := range identityTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("migration did not create table %s", table)
		}
	}
	if err := database.MigrateDownSteps(dbURL, gatewaymigrations.Files, 2); err != nil {
		t.Fatalf("MigrateDownSteps(2) error = %v", err)
	}
	for _, table := range identityTables {
		if tableExists(t, pool, table) {
			t.Fatalf("down migration left table %s behind", table)
		}
	}
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() after down error = %v", err)
	}
	for _, table := range identityTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("re-up migration did not recreate table %s", table)
		}
	}
	createIdentityFixtures(t, pool)
}

// Req: IM 运行时、迁移与生产安全基线
// Type: adversarial
func TestIdentityMigration_FailureLeavesNoPartialIdentitySchema(t *testing.T) {
	maintenanceURL := testDatabaseURL(t)
	dbURL := createTempDatabase(t, maintenanceURL)
	brokenFS := fstest.MapFS{
		"0001_create_gateway_baseline.up.sql":   &fstest.MapFile{Data: []byte("SELECT 1;\n")},
		"0001_create_gateway_baseline.down.sql": &fstest.MapFile{Data: []byte("SELECT 1;\n")},
		"0002_identity_baseline.up.sql": &fstest.MapFile{Data: []byte(`
CREATE TABLE apps (id integer PRIMARY KEY);
CREATE TABLE api_keys (
  id integer PRIMARY KEY,
  app_id integer NOT NULL REFERENCES apps(id),
  scopes text[] NOT NULL CHECK (cardinality(scopes) > 0)
);
THIS IS NOT VALID SQL;
`)},
		"0002_identity_baseline.down.sql": &fstest.MapFile{Data: []byte("DROP TABLE IF EXISTS api_keys;\nDROP TABLE IF EXISTS apps;\n")},
	}
	if err := database.MigrateUp(dbURL, brokenFS); err == nil {
		t.Fatal("MigrateUp() with invalid 0002 SQL succeeded, want error")
	}
	pool := openMigrationTestPool(t, dbURL)
	for _, table := range []string{"apps", "api_keys"} {
		if tableExists(t, pool, table) {
			t.Fatalf("failed identity migration left partial table %s", table)
		}
	}
	var dirty bool
	if err := pool.QueryRow(context.Background(), `SELECT dirty FROM schema_migrations LIMIT 1`).Scan(&dirty); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if !dirty {
		t.Fatal("failed identity migration did not mark schema dirty")
	}
}
