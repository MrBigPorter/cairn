package integration_test

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

var capabilityPolicyTables = []string{
	"audit_events",
	"im_capability_policy_versions",
	"im_capability_policy_heads",
}

func setupCapabilityPolicyMigrationDatabase(t *testing.T) (string, *integrationDB) {
	t.Helper()
	dbURL := createTempDatabase(t, testDatabaseURL(t))
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	return dbURL, openMigrationTestPool(t, dbURL)
}

func capabilityPolicyMigrationFS(t *testing.T, appendTo string) fstest.MapFS {
	t.Helper()
	names := []string{
		"0001_create_gateway_baseline.up.sql",
		"0001_create_gateway_baseline.down.sql",
		"0002_identity_baseline.up.sql",
		"0002_identity_baseline.down.sql",
		"0003_im_messaging_baseline.up.sql",
		"0003_im_messaging_baseline.down.sql",
		"0004_audit_events_baseline.up.sql",
		"0004_audit_events_baseline.down.sql",
		"0005_im_capability_policy_baseline.up.sql",
		"0005_im_capability_policy_baseline.down.sql",
		"0006_identity_admin_scope.up.sql",
		"0006_identity_admin_scope.down.sql",
	}
	files := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(gatewaymigrations.Files, name)
		if err != nil {
			t.Fatalf("read migration %s: %v", name, err)
		}
		if name == appendTo {
			data = append(data, []byte("\nTHIS IS NOT VALID SQL;\n")...)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	return files
}

func assertSchemaVersion(t *testing.T, pool *integrationDB, wantVersion int, wantDirty bool) {
	t.Helper()
	var version int
	var dirty bool
	if err := pool.QueryRow(context.Background(), `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if version != wantVersion || dirty != wantDirty {
		t.Fatalf("schema_migrations = version %d dirty %v, want version %d dirty %v", version, dirty, wantVersion, wantDirty)
	}
}

func indexExists(t *testing.T, pool *integrationDB, name string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS (
		SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1
	)`, name).Scan(&exists); err != nil {
		t.Fatalf("check index %s: %v", name, err)
	}
	return exists
}

// Req: 能力策略判定模型; 基线版本与判定结果; 策略版本化与并发更新; 策略变更审计
// Type: positive
func TestCapabilityPolicyMigrationUpDownUp(t *testing.T) {
	dbURL, pool := setupCapabilityPolicyMigrationDatabase(t)
	ctx := context.Background()

	assertSchemaVersion(t, pool, 6, false)
	for _, table := range capabilityPolicyTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("migration did not create table %s", table)
		}
		if got := countRows(t, pool, table); got != 0 {
			t.Fatalf("table %s contains %d seeded rows, want 0", table, got)
		}
	}
	for _, constraint := range []string{
		"audit_events_app_fk",
		"audit_events_event_type_chk",
		"audit_events_actor_pair_chk",
		"audit_events_actor_principal_type_chk",
		"audit_events_request_id_chk",
		"audit_events_resource_type_chk",
		"audit_events_metadata_object_chk",
		"im_capability_policy_versions_pk",
		"im_capability_policy_versions_app_fk",
		"im_capability_policy_versions_version_chk",
		"im_capability_policy_versions_snapshot_object_chk",
		"im_capability_policy_versions_snapshot_size_chk",
		"im_capability_policy_versions_snapshot_hash_len_chk",
		"im_capability_policy_versions_actor_pair_chk",
		"im_capability_policy_versions_actor_type_chk",
		"im_capability_policy_versions_request_id_chk",
		"im_capability_policy_heads_pk",
		"im_capability_policy_heads_app_fk",
		"im_capability_policy_heads_current_version_chk",
		"im_capability_policy_heads_version_fk",
	} {
		if !constraintExists(t, pool, constraint) {
			t.Errorf("missing constraint %s", constraint)
		}
	}
	for _, index := range []string{
		"idx_audit_events_app_created",
		"idx_audit_events_app_event_type_created",
	} {
		if !indexExists(t, pool, index) {
			t.Errorf("missing index %s", index)
		}
	}

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("idempotent MigrateUp() error = %v", err)
	}
	if err := database.MigrateDownSteps(dbURL, gatewaymigrations.Files, 3); err != nil {
		t.Fatalf("MigrateDownSteps(3) error = %v", err)
	}
	assertSchemaVersion(t, pool, 3, false)
	for _, table := range capabilityPolicyTables {
		if tableExists(t, pool, table) {
			t.Fatalf("down migration left table %s behind", table)
		}
	}
	for _, table := range imMessagingTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("policy down migration removed IM table %s", table)
		}
	}
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() after down error = %v", err)
	}
	assertSchemaVersion(t, pool, 6, false)
	for _, table := range capabilityPolicyTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("re-up migration did not recreate table %s", table)
		}
	}

	t.Run("failure leaves no partial policy schema and recovers dirty", func(t *testing.T) {
		brokenURL := createTempDatabase(t, testDatabaseURL(t))
		if err := database.MigrateUp(brokenURL, capabilityPolicyMigrationFS(t, "0005_im_capability_policy_baseline.up.sql")); err == nil {
			t.Fatal("MigrateUp() with invalid 0005 SQL succeeded, want error")
		}
		brokenPool := openMigrationTestPool(t, brokenURL)
		if !tableExists(t, brokenPool, "audit_events") {
			t.Fatal("failed 0005 migration removed already committed audit_events table")
		}
		for _, table := range []string{"im_capability_policy_versions", "im_capability_policy_heads"} {
			if tableExists(t, brokenPool, table) {
				t.Fatalf("failed 0005 migration left partial table %s", table)
			}
		}
		assertSchemaVersion(t, brokenPool, 5, true)
		if err := database.MigrateUp(brokenURL, gatewaymigrations.Files); err == nil {
			t.Fatal("MigrateUp() with dirty schema succeeded, want error")
		}
		if err := brokenPool.Exec(ctx, `UPDATE schema_migrations SET version = 4, dirty = false`); err != nil {
			t.Fatalf("recover dirty schema_migrations: %v", err)
		}
		if err := database.MigrateUp(brokenURL, gatewaymigrations.Files); err != nil {
			t.Fatalf("MigrateUp() after dirty recovery error = %v", err)
		}
		assertSchemaVersion(t, brokenPool, 6, false)
		for _, table := range capabilityPolicyTables {
			if !tableExists(t, brokenPool, table) {
				t.Fatalf("dirty recovery did not create table %s", table)
			}
		}
	})
}

// Req: 能力策略判定模型; 策略版本化与并发更新; 策略变更审计
// Type: adversarial
func TestCapabilityPolicyMigrationConstraintsAndPrivileges(t *testing.T) {
	_, pool := setupCapabilityPolicyMigrationDatabase(t)
	appID := queryID(t, pool, `INSERT INTO apps (code, name) VALUES ('policy', 'Policy') RETURNING id::text`)
	secondAppID := queryID(t, pool, `INSERT INTO apps (code, name) VALUES ('other', 'Other') RETURNING id::text`)
	accountID := queryID(t, pool, `INSERT INTO accounts DEFAULT VALUES RETURNING id::text`)
	principalID := queryID(t, pool, `INSERT INTO principals (app_id, account_id, principal_type, display_name)
		VALUES ($1::uuid, $2::uuid, 'HUMAN', 'Policy Admin') RETURNING id::text`, appID, accountID)

	execSQL(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'policy-admin', 'admin001', decode(repeat('d1', 32), 'hex'), ARRAY['im', 'im_admin']::text[])`, appID)
	expectSQLFailureCode(t, pool, "api key unknown scope after admin scope migration", "23514", `INSERT INTO api_keys
		(app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'unknown-scope', 'unknown1', decode(repeat('d2', 32), 'hex'), ARRAY['im', 'ai']::text[])`, appID)

	execSQL(t, pool, `INSERT INTO audit_events
		(app_id, event_type, actor_principal_id, actor_principal_type, request_id, resource_type, resource_id, metadata, created_at)
		VALUES ($1::uuid, 'im_capability_policy_updated', $2::uuid, 'HUMAN', 'req-1',
			'im_capability_policy', $1::uuid, '{"changed_features":["im.voice.call"]}'::jsonb, now())`,
		appID, principalID)
	expectSQLFailureCode(t, pool, "audit actor id without type", "23514", `INSERT INTO audit_events
		(app_id, event_type, actor_principal_id, resource_type, metadata, created_at)
		VALUES ($1::uuid, 'event', $2::uuid, 'resource', '{}'::jsonb, now())`, appID, principalID)
	expectSQLFailureCode(t, pool, "audit actor type without id", "23514", `INSERT INTO audit_events
		(app_id, event_type, actor_principal_type, resource_type, metadata, created_at)
		VALUES ($1::uuid, 'event', 'HUMAN', 'resource', '{}'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit invalid actor type", "23514", `INSERT INTO audit_events
		(app_id, event_type, actor_principal_id, actor_principal_type, request_id, resource_type, metadata, created_at)
		VALUES ($1::uuid, 'event', $2::uuid, 'UNKNOWN', 'req-2', 'resource', '{}'::jsonb, now())`, appID, principalID)
	expectSQLFailureCode(t, pool, "audit empty event type", "23514", `INSERT INTO audit_events
		(app_id, event_type, resource_type, metadata, created_at)
		VALUES ($1::uuid, '', 'resource', '{}'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit untrimmed event type", "23514", `INSERT INTO audit_events
		(app_id, event_type, resource_type, metadata, created_at)
		VALUES ($1::uuid, ' event', 'resource', '{}'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit control character event type", "23514", `INSERT INTO audit_events
		(app_id, event_type, resource_type, metadata, created_at)
		VALUES ($1::uuid, E'event\nname', 'resource', '{}'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit blank request id", "23514", `INSERT INTO audit_events
		(app_id, event_type, request_id, resource_type, metadata, created_at)
		VALUES ($1::uuid, 'event', ' ', 'resource', '{}'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit blank resource type", "23514", `INSERT INTO audit_events
		(app_id, event_type, resource_type, metadata, created_at)
		VALUES ($1::uuid, 'event', '', '{}'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit metadata array", "23514", `INSERT INTO audit_events
		(app_id, event_type, resource_type, metadata, created_at)
		VALUES ($1::uuid, 'event', 'resource', '[]'::jsonb, now())`, appID)
	expectSQLFailureCode(t, pool, "audit missing app", "23503", `INSERT INTO audit_events
		(app_id, event_type, resource_type, metadata, created_at)
		VALUES ('00000000-0000-0000-0000-000000000001'::uuid, 'event', 'resource', '{}'::jsonb, now())`)

	v0 := `{"schema_version":1,"features":{}}`
	v1 := `{"schema_version":1,"features":{"im.voice.call":{"default_effect":"DENY","allowed_actor_types":["HUMAN"],"rules":[]}}}`
	execSQL(t, pool, `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, 0, $2::jsonb, decode(repeat('a1', 32), 'hex'), now())`, appID, v0)
	expectSQLFailureCode(t, pool, "duplicate policy app version", "23505", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, 0, $2::jsonb, decode(repeat('a2', 32), 'hex'), now())`, appID, v0)
	expectSQLFailureCode(t, pool, "negative policy version", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, -1, $2::jsonb, decode(repeat('a3', 32), 'hex'), now())`, appID, v0)
	expectSQLFailureCode(t, pool, "policy snapshot array", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, 1, '[]'::jsonb, decode(repeat('a4', 32), 'hex'), now())`, appID)
	expectSQLFailureCode(t, pool, "oversize policy snapshot", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, 1, jsonb_build_object('pad', repeat('x', 70000)), decode(repeat('a5', 32), 'hex'), now())`, appID)
	expectSQLFailureCode(t, pool, "short policy snapshot hash", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode('a1', 'hex'), now())`, appID, v0)
	expectSQLFailureCode(t, pool, "policy actor id only", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_by_principal_id, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode(repeat('a6', 32), 'hex'), $3::uuid, now())`, appID, v0, principalID)
	expectSQLFailureCode(t, pool, "policy actor type and request without id", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_by_principal_type, request_id, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode(repeat('a7', 32), 'hex'), 'HUMAN', 'req-3', now())`, appID, v0)
	expectSQLFailureCode(t, pool, "policy invalid actor type", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_by_principal_id, created_by_principal_type, request_id, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode(repeat('a8', 32), 'hex'), $3::uuid, 'UNKNOWN', 'req-4', now())`, appID, v0, principalID)
	expectSQLFailureCode(t, pool, "policy blank request id", "23514", `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_by_principal_id, created_by_principal_type, request_id, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode(repeat('a9', 32), 'hex'), $3::uuid, 'HUMAN', '', now())`, appID, v0, principalID)
	execSQL(t, pool, `INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_by_principal_id, created_by_principal_type, request_id, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode(repeat('b1', 32), 'hex'), $3::uuid, 'HUMAN', 'req-5', now())`, appID, v1, principalID)

	expectSQLFailureCode(t, pool, "head without matching version", "23503", `INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at) VALUES ($1::uuid, 9, now())`, appID)
	expectSQLFailureCode(t, pool, "head cross-app version reference", "23503", `INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at) VALUES ($1::uuid, 0, now())`, secondAppID)
	expectSQLFailureCode(t, pool, "negative head version", "23514", `INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at) VALUES ($1::uuid, -1, now())`, secondAppID)
	execSQL(t, pool, `INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at) VALUES ($1::uuid, 0, now())`, appID)
	expectSQLFailureCode(t, pool, "duplicate policy head", "23505", `INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at) VALUES ($1::uuid, 1, now())`, appID)
	expectSQLFailureCode(t, pool, "delete referenced policy version", "23503",
		`DELETE FROM im_capability_policy_versions WHERE app_id = $1::uuid AND version = 0`, appID)
	execSQL(t, pool, `UPDATE im_capability_policy_heads SET current_version = 1, updated_at = now()
		WHERE app_id = $1::uuid`, appID)
}

// Req: 能力策略判定模型; 基线版本与判定结果; 策略版本化与并发更新; 策略变更审计
// Type: adversarial
func TestPolicyTablesRuntimeRolePrivileges(t *testing.T) {
	_, pool := setupCapabilityPolicyMigrationDatabase(t)
	appID := queryID(t, pool, `INSERT INTO apps (code, name) VALUES ('runtime', 'Runtime') RETURNING id::text`)
	ctx := context.Background()

	var roleExists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime')`).Scan(&roleExists); err != nil {
		t.Fatalf("check runtime role: %v", err)
	}
	if !roleExists {
		t.Fatal("cairn_runtime role is required for runtime grant verification")
	}
	wantPrivileges := []struct {
		table     string
		canUpdate bool
		canDelete bool
	}{
		{table: "audit_events"},
		{table: "im_capability_policy_versions"},
		{table: "im_capability_policy_heads", canUpdate: true},
	}
	for _, want := range wantPrivileges {
		var canSelect, canInsert, canUpdate, canDelete, canTruncate bool
		if err := pool.QueryRow(ctx, `SELECT
			has_table_privilege('cairn_runtime', $1, 'SELECT'),
			has_table_privilege('cairn_runtime', $1, 'INSERT'),
			has_table_privilege('cairn_runtime', $1, 'UPDATE'),
			has_table_privilege('cairn_runtime', $1, 'DELETE'),
			has_table_privilege('cairn_runtime', $1, 'TRUNCATE')`, want.table).
			Scan(&canSelect, &canInsert, &canUpdate, &canDelete, &canTruncate); err != nil {
			t.Fatalf("check runtime privileges on %s: %v", want.table, err)
		}
		if !canSelect || !canInsert {
			t.Errorf("runtime SELECT/INSERT privileges on %s = select:%v insert:%v, want both true", want.table, canSelect, canInsert)
		}
		if canUpdate != want.canUpdate {
			t.Errorf("runtime UPDATE privilege on %s = %v, want %v", want.table, canUpdate, want.canUpdate)
		}
		if canDelete != want.canDelete {
			t.Errorf("runtime DELETE privilege on %s = %v, want %v", want.table, canDelete, want.canDelete)
		}
		if canTruncate {
			t.Errorf("runtime TRUNCATE privilege on %s = true, want false", want.table)
		}
	}
	var schemaCreate bool
	if err := pool.QueryRow(ctx, `SELECT has_schema_privilege('cairn_runtime', 'public', 'CREATE')`).Scan(&schemaCreate); err != nil {
		t.Fatalf("check runtime schema privilege: %v", err)
	}
	if schemaCreate {
		t.Error("cairn_runtime must not have CREATE on public schema")
	}

	v0 := `{"schema_version":1,"features":{}}`
	v1 := `{"schema_version":1,"features":{"im.message.send":{"default_effect":"ALLOW","allowed_actor_types":["HUMAN"],"rules":[]}}}`
	runtimeTx := pool.gorm.WithContext(ctx).Begin()
	if runtimeTx.Error != nil {
		t.Fatalf("begin runtime DML tx: %v", runtimeTx.Error)
	}
	if err := runtimeTx.Exec(`SET LOCAL ROLE cairn_runtime`).Error; err != nil {
		_ = runtimeTx.Rollback().Error
		t.Fatalf("set local role: %v", err)
	}
	if err := runtimeTx.Exec(`INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_at)
		VALUES ($1::uuid, 0, $2::jsonb, decode(repeat('c1', 32), 'hex'), now())`, appID, v0).Error; err != nil {
		_ = runtimeTx.Rollback().Error
		t.Fatalf("runtime baseline version insert: %v", err)
	}
	if err := runtimeTx.Exec(`INSERT INTO im_capability_policy_versions
		(app_id, version, snapshot, snapshot_hash, created_by_principal_id, created_by_principal_type, request_id, created_at)
		VALUES ($1::uuid, 1, $2::jsonb, decode(repeat('c2', 32), 'hex'),
			'00000000-0000-0000-0000-000000000001'::uuid, 'HUMAN', 'req-runtime', now())`, appID, v1).Error; err != nil {
		_ = runtimeTx.Rollback().Error
		t.Fatalf("runtime update version insert: %v", err)
	}
	if err := runtimeTx.Exec(`INSERT INTO im_capability_policy_heads
		(app_id, current_version, updated_at) VALUES ($1::uuid, 0, now())`, appID).Error; err != nil {
		_ = runtimeTx.Rollback().Error
		t.Fatalf("runtime head insert: %v", err)
	}
	if err := runtimeTx.Exec(`UPDATE im_capability_policy_heads SET current_version = 1, updated_at = now()
		WHERE app_id = $1::uuid`, appID).Error; err != nil {
		_ = runtimeTx.Rollback().Error
		t.Fatalf("runtime head update: %v", err)
	}
	if err := runtimeTx.Exec(`INSERT INTO audit_events
		(app_id, event_type, resource_type, resource_id, metadata, created_at)
		VALUES ($1::uuid, 'im_capability_policy_updated', 'im_capability_policy', $1::uuid, '{"version":1}'::jsonb, now())`,
		appID).Error; err != nil {
		_ = runtimeTx.Rollback().Error
		t.Fatalf("runtime audit insert: %v", err)
	}
	if err := runtimeTx.Commit().Error; err != nil {
		t.Fatalf("commit runtime DML tx: %v", err)
	}

	expectRuntimeSQLFailureCode(t, pool, "runtime update audit events", "42501",
		`UPDATE audit_events SET metadata = '{}'::jsonb WHERE app_id = $1::uuid`, appID)
	expectRuntimeSQLFailureCode(t, pool, "runtime delete audit events", "42501",
		`DELETE FROM audit_events WHERE app_id = $1::uuid`, appID)
	expectRuntimeSQLFailureCode(t, pool, "runtime truncate audit events", "42501",
		`TRUNCATE audit_events`)
	expectRuntimeSQLFailureCode(t, pool, "runtime update policy versions", "42501",
		`UPDATE im_capability_policy_versions SET snapshot = '{}'::jsonb WHERE app_id = $1::uuid`, appID)
	expectRuntimeSQLFailureCode(t, pool, "runtime delete policy versions", "42501",
		`DELETE FROM im_capability_policy_versions WHERE app_id = $1::uuid`, appID)
	expectRuntimeSQLFailureCode(t, pool, "runtime truncate policy versions", "42501",
		`TRUNCATE im_capability_policy_versions`)
	expectRuntimeSQLFailureCode(t, pool, "runtime delete policy head", "42501",
		`DELETE FROM im_capability_policy_heads WHERE app_id = $1::uuid`, appID)
	expectRuntimeSQLFailureCode(t, pool, "runtime truncate policy head", "42501",
		`TRUNCATE im_capability_policy_heads`)
	expectRuntimeSQLFailureCode(t, pool, "runtime DDL create table", "42501",
		`CREATE TABLE runtime_policy_ddl_forbidden (id integer)`)
	expectRuntimeSQLFailureCode(t, pool, "runtime DDL alter audit events", "42501",
		`ALTER TABLE audit_events ADD COLUMN tampered text`)
}

// Req: 策略管理授权与租户隔离; 策略输入校验
// Type: adversarial
func TestIdentityMigration_AdminScopeDownStripsMixedAndRemovesAdminOnlyKeys(t *testing.T) {
	dbURL, pool := setupCapabilityPolicyMigrationDatabase(t)
	appID := queryID(t, pool, `INSERT INTO apps (code, name) VALUES ('policy-rollback', 'Policy Rollback') RETURNING id::text`)
	execSQL(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'policy-admin', 'adm001', decode(repeat('d1', 32), 'hex'), ARRAY['im', 'im_admin']::text[])`, appID)
	execSQL(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'admin-only', 'adm002', decode(repeat('d2', 32), 'hex'), ARRAY['im_admin']::text[])`, appID)

	if err := database.MigrateDownSteps(dbURL, gatewaymigrations.Files, 1); err != nil {
		t.Fatalf("MigrateDownSteps(1) error = %v", err)
	}
	assertSchemaVersion(t, pool, 5, false)

	var mixedScopes []string
	if err := pool.QueryRow(context.Background(), `SELECT scopes FROM api_keys WHERE name = 'policy-admin'`).Scan(&mixedScopes); err != nil {
		t.Fatalf("read stripped scopes: %v", err)
	}
	if len(mixedScopes) != 1 || mixedScopes[0] != "im" {
		t.Fatalf("stripped scopes = %v, want [im]", mixedScopes)
	}
	var adminOnlyCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM api_keys WHERE name = 'admin-only'`).Scan(&adminOnlyCount); err != nil {
		t.Fatalf("count admin-only keys: %v", err)
	}
	if adminOnlyCount != 0 {
		t.Fatalf("admin-only key count = %d, want 0", adminOnlyCount)
	}
	expectSQLFailure(t, pool, "im_admin rejected after down", `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'reintroduced-admin', 'adm003', decode(repeat('d3', 32), 'hex'), ARRAY['im', 'im_admin']::text[])`, appID)

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() after down error = %v", err)
	}
	assertSchemaVersion(t, pool, 6, false)
	execSQL(t, pool, `INSERT INTO api_keys (app_id, name, key_prefix, key_hash, scopes)
		VALUES ($1::uuid, 'policy-admin-2', 'adm004', decode(repeat('d4', 32), 'hex'), ARRAY['im', 'im_admin']::text[])`, appID)
}
