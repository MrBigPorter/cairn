package integration_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	gatewaymigrations "github.com/MrBigPorter/cairn/go/migrations/gateway"
)

var imMessagingTables = []string{
	"conversations",
	"conversation_members",
	"conversation_sequences",
	"messages",
	"message_idempotency",
}

type messagingActor struct {
	PrincipalID   string
	ParticipantID string
}

func setupIMB2MigrationDatabase(t *testing.T) (string, *integrationDB) {
	t.Helper()
	dbURL := createTempDatabase(t, testDatabaseURL(t))
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	return dbURL, openMigrationTestPool(t, dbURL)
}

func createMessagingActors(t *testing.T, pool *integrationDB, appCode string, count int) (string, []messagingActor) {
	t.Helper()
	appID := queryID(t, pool, `INSERT INTO apps (code, name) VALUES ($1, $1) RETURNING id::text`, appCode)
	actors := make([]messagingActor, 0, count)
	for i := 0; i < count; i++ {
		accountID := queryID(t, pool, `INSERT INTO accounts DEFAULT VALUES RETURNING id::text`)
		principalID := queryID(t, pool, `INSERT INTO principals (app_id, account_id, principal_type, display_name)
			VALUES ($1::uuid, $2::uuid, 'HUMAN', 'Messaging User') RETURNING id::text`, appID, accountID)
		participantID := queryID(t, pool, `INSERT INTO participants (app_id, principal_id, participant_type)
			VALUES ($1::uuid, $2::uuid, 'HUMAN') RETURNING id::text`, appID, principalID)
		actors = append(actors, messagingActor{PrincipalID: principalID, ParticipantID: participantID})
	}
	return appID, actors
}

func assertSQLState(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want PostgreSQL SQLSTATE %s", wantCode)
	}
	got := database.SQLState(err)
	if got == "" {
		t.Fatalf("error = %v, want SQLSTATE %s", err, wantCode)
	}
	if got != wantCode {
		t.Fatalf("SQLSTATE = %s, want %s", got, wantCode)
	}
}

func expectSQLFailureCode(t *testing.T, pool *integrationDB, name, wantCode, query string, args ...any) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		err := pool.Exec(context.Background(), query, args...)
		assertSQLState(t, err, wantCode)
	})
}

func expectRuntimeSQLFailureCode(t *testing.T, pool *integrationDB, name, wantCode, query string, args ...any) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		ctx := context.Background()
		err := pool.gorm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(`SET LOCAL ROLE cairn_runtime`).Error; err != nil {
				return err
			}
			return tx.Exec(query, args...).Error
		})
		assertSQLState(t, err, wantCode)
	})
}

func constraintExists(t *testing.T, pool *integrationDB, name string) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = $1)`, name).Scan(&exists); err != nil {
		t.Fatalf("check constraint %s: %v", name, err)
	}
	return exists
}

func tableColumnNames(t *testing.T, pool *integrationDB, table string) []string {
	t.Helper()
	rows, err := pool.gorm.WithContext(context.Background()).Raw(`SELECT column_name
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = $1
		ORDER BY ordinal_position`, table).Rows()
	if err != nil {
		t.Fatalf("query columns for %s: %v", table, err)
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan column for %s: %v", table, err)
		}
		columns = append(columns, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate columns for %s: %v", table, err)
	}
	return columns
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: positive
func TestIMB2MigrationUpDownUp(t *testing.T) {
	dbURL, pool := setupIMB2MigrationDatabase(t)
	ctx := context.Background()
	latest, err := gatewaymigrations.LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion() error = %v", err)
	}

	assertVersion := func(wantVersion int, wantDirty bool) {
		t.Helper()
		var version int
		var dirty bool
		if err := pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty); err != nil {
			t.Fatalf("read schema_migrations: %v", err)
		}
		if version != wantVersion || dirty != wantDirty {
			t.Fatalf("schema_migrations = version %d dirty %v, want version %d dirty %v", version, dirty, wantVersion, wantDirty)
		}
	}

	assertVersion(latest, false)
	for _, table := range imMessagingTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("migration did not create table %s", table)
		}
		if got := countRows(t, pool, table); got != 0 {
			t.Fatalf("table %s contains %d seeded rows, want 0", table, got)
		}
	}
	if !constraintExists(t, pool, "participants_id_app_uq") {
		t.Fatal("missing participants_id_app_uq constraint after up")
	}
	for _, index := range []string{
		"conversations_app_id_id_uq",
		"uq_conversations_active_direct",
		"idx_conversation_members_app_participant",
		"idx_conversation_sequences_app_activity",
		"messages_conversation_seq_uq",
		"messages_app_id_id_uq",
		"message_idempotency_message_id_uq",
	} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1
		)`, index).Scan(&exists); err != nil {
			t.Fatalf("check index %s: %v", index, err)
		}
		if !exists {
			t.Errorf("missing index %s", index)
		}
	}

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("idempotent MigrateUp() error = %v", err)
	}
	if err := database.MigrateDownSteps(dbURL, gatewaymigrations.Files, latest-2); err != nil {
		t.Fatalf("MigrateDownSteps(%d) error = %v", latest-2, err)
	}
	assertVersion(2, false)
	for _, table := range imMessagingTables {
		if tableExists(t, pool, table) {
			t.Fatalf("down migration left table %s behind", table)
		}
	}
	for _, table := range identityTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("IM down migration removed identity table %s", table)
		}
	}
	if constraintExists(t, pool, "participants_id_app_uq") {
		t.Fatal("down migration left participants_id_app_uq constraint behind")
	}

	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() after down error = %v", err)
	}
	assertVersion(latest, false)
	for _, table := range imMessagingTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("re-up migration did not recreate table %s", table)
		}
	}
	if !constraintExists(t, pool, "participants_id_app_uq") {
		t.Fatal("re-up migration did not recreate participants_id_app_uq constraint")
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestIMB2MigrationConstraints(t *testing.T) {
	_, pool := setupIMB2MigrationDatabase(t)
	appID, actors := createMessagingActors(t, pool, "msga", 3)
	secondAppID, secondActors := createMessagingActors(t, pool, "msgb", 1)

	p0, p1, p2 := actors[0].ParticipantID, actors[1].ParticipantID, actors[2].ParticipantID
	secondParticipantID := secondActors[0].ParticipantID
	directA, directB := p0, p1
	if directA > directB {
		directA, directB = directB, directA
	}

	directID := queryID(t, pool, `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, direct_b_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'DIRECT', $2::uuid, $3::uuid, $2::uuid) RETURNING id::text`,
		appID, directA, directB)
	expectSQLFailureCode(t, pool, "duplicate active direct pair", "23505", `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, direct_b_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'DIRECT', $2::uuid, $3::uuid, $2::uuid)`, appID, directA, directB)
	expectSQLFailureCode(t, pool, "reversed direct pair", "23514", `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, direct_b_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'DIRECT', $2::uuid, $3::uuid, $2::uuid)`, appID, directB, directA)
	expectSQLFailureCode(t, pool, "direct missing participant", "23514", `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'DIRECT', $2::uuid, $2::uuid)`, appID, directA)
	expectSQLFailureCode(t, pool, "non-direct with direct pair", "23514", `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, direct_b_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'GROUP', $2::uuid, $3::uuid, $2::uuid)`, appID, directA, directB)
	expectSQLFailureCode(t, pool, "invalid conversation type", "23514", `INSERT INTO conversations
		(app_id, type, created_by_participant_id) VALUES ($1::uuid, 'CHANNEL', $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "invalid conversation status", "23514", `INSERT INTO conversations
		(app_id, type, status, created_by_participant_id) VALUES ($1::uuid, 'GROUP', 'CLOSED', $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "conversation name too long", "23514", `INSERT INTO conversations
		(app_id, type, name, created_by_participant_id) VALUES ($1::uuid, 'GROUP', repeat('n', 129), $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "conversation name with control character", "23514", `INSERT INTO conversations
		(app_id, type, name, created_by_participant_id) VALUES ($1::uuid, 'GROUP', E'Team\nRoom', $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "unknown creator participant", "23503", `INSERT INTO conversations
		(app_id, type, created_by_participant_id) VALUES ($1::uuid, 'GROUP', gen_random_uuid())`, appID)
	expectSQLFailureCode(t, pool, "creator participant from another app", "23503", `INSERT INTO conversations
		(app_id, type, created_by_participant_id) VALUES ($1::uuid, 'GROUP', $2::uuid)`,
		appID, secondParticipantID)
	crossA, crossB := secondParticipantID, p0
	if crossA > crossB {
		crossA, crossB = crossB, crossA
	}
	expectSQLFailureCode(t, pool, "direct participant from another app", "23503", `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, direct_b_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'DIRECT', $2::uuid, $3::uuid, $4::uuid)`, appID, crossA, crossB, p0)

	execSQL(t, pool, `UPDATE conversations SET status = 'ARCHIVED' WHERE id = $1::uuid`, directID)
	activeDirectID := queryID(t, pool, `INSERT INTO conversations
		(app_id, type, direct_a_participant_id, direct_b_participant_id, created_by_participant_id)
		VALUES ($1::uuid, 'DIRECT', $2::uuid, $3::uuid, $2::uuid) RETURNING id::text`,
		appID, directA, directB)
	if activeDirectID == "" {
		t.Fatal("active direct conversation after archive returned empty ID")
	}

	expectSQLFailureCode(t, pool, "business missing external reference", "23514", `INSERT INTO conversations
		(app_id, type, created_by_participant_id) VALUES ($1::uuid, 'BUSINESS', $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "business half external reference", "23514", `INSERT INTO conversations
		(app_id, type, external_ref_type, created_by_participant_id)
		VALUES ($1::uuid, 'BUSINESS', 'order', $2::uuid)`, appID, p0)
	businessID := queryID(t, pool, `INSERT INTO conversations
		(app_id, type, external_ref_type, external_ref_id, created_by_participant_id)
		VALUES ($1::uuid, 'BUSINESS', 'order', 'order-42', $2::uuid) RETURNING id::text`, appID, p0)
	if businessID == "" {
		t.Fatal("valid business conversation returned empty ID")
	}
	expectSQLFailureCode(t, pool, "group with external reference", "23514", `INSERT INTO conversations
		(app_id, type, external_ref_type, external_ref_id, created_by_participant_id)
		VALUES ($1::uuid, 'GROUP', 'order', 'order-42', $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "external ref type too long", "23514", `INSERT INTO conversations
		(app_id, type, external_ref_type, external_ref_id, created_by_participant_id)
		VALUES ($1::uuid, 'BUSINESS', repeat('t', 65), 'order-42', $2::uuid)`, appID, p0)
	expectSQLFailureCode(t, pool, "external ref id too long", "23514", `INSERT INTO conversations
		(app_id, type, external_ref_type, external_ref_id, created_by_participant_id)
		VALUES ($1::uuid, 'BUSINESS', 'order', repeat('i', 256), $2::uuid)`, appID, p0)

	groupID := queryID(t, pool, `INSERT INTO conversations (app_id, type, name, created_by_participant_id)
		VALUES ($1::uuid, 'GROUP', 'Team', $2::uuid) RETURNING id::text`, appID, p0)
	execSQL(t, pool, `INSERT INTO conversation_members (conversation_id, participant_id, app_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'OWNER')`, groupID, p0, appID)
	execSQL(t, pool, `INSERT INTO conversation_members (conversation_id, participant_id, app_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'MEMBER')`, groupID, p1, appID)
	expectSQLFailureCode(t, pool, "duplicate conversation member", "23505", `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role) VALUES ($1::uuid, $2::uuid, $3::uuid, 'MEMBER')`,
		groupID, p1, appID)
	expectSQLFailureCode(t, pool, "invalid member role", "23514", `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role) VALUES ($1::uuid, $2::uuid, $3::uuid, 'GUEST')`,
		groupID, p2, appID)
	expectSQLFailureCode(t, pool, "unknown member participant", "23503", `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role) VALUES ($1::uuid, gen_random_uuid(), $2::uuid, 'MEMBER')`,
		groupID, appID)
	expectSQLFailureCode(t, pool, "member app mismatch", "23503", `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role) VALUES ($1::uuid, $2::uuid, $3::uuid, 'MEMBER')`,
		groupID, p2, secondAppID)
	expectSQLFailureCode(t, pool, "member participant from another app", "23503", `INSERT INTO conversation_members
		(conversation_id, participant_id, app_id, role) VALUES ($1::uuid, $2::uuid, $3::uuid, 'MEMBER')`,
		groupID, secondParticipantID, appID)

	secondGroupID := queryID(t, pool, `INSERT INTO conversations (app_id, type, name, created_by_participant_id)
		VALUES ($1::uuid, 'GROUP', 'Second app', $2::uuid) RETURNING id::text`, secondAppID, secondParticipantID)
	execSQL(t, pool, `INSERT INTO conversation_members (conversation_id, participant_id, app_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'OWNER')`, secondGroupID, secondParticipantID, secondAppID)
	secondMessageID := queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 1, $3::uuid, 'TEXT', 'other app', '{}'::jsonb) RETURNING id::text`,
		secondAppID, secondGroupID, secondParticipantID)

	expectSQLFailureCode(t, pool, "negative conversation sequence", "23514", `INSERT INTO conversation_sequences
		(conversation_id, app_id, last_seq) VALUES ($1::uuid, $2::uuid, -1)`, groupID, appID)
	execSQL(t, pool, `INSERT INTO conversation_sequences (conversation_id, app_id, last_seq)
		VALUES ($1::uuid, $2::uuid, 0)`, groupID, appID)
	expectSQLFailureCode(t, pool, "duplicate conversation sequence", "23505", `INSERT INTO conversation_sequences
		(conversation_id, app_id, last_seq) VALUES ($1::uuid, $2::uuid, 0)`, groupID, appID)
	expectSQLFailureCode(t, pool, "conversation sequence app mismatch", "23503", `INSERT INTO conversation_sequences
		(conversation_id, app_id, last_seq) VALUES ($1::uuid, $2::uuid, 0)`, activeDirectID, secondAppID)

	textMessageID := queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 1, $3::uuid, 'TEXT', 'hello', '{}'::jsonb) RETURNING id::text`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "duplicate conversation seq", "23505", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 1, $3::uuid, 'TEXT', 'duplicate', '{}'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "zero message seq", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 0, $3::uuid, 'TEXT', 'zero', '{}'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "invalid message type", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 2, $3::uuid, 'STICKER', 'sticker', '{}'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "system message with sender", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 2, $3::uuid, 'SYSTEM', 'joined', '{}'::jsonb)`, appID, groupID, p0)
	systemMessageID := queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 2, 'SYSTEM', 'joined', '{}'::jsonb) RETURNING id::text`, appID, groupID)
	expectSQLFailureCode(t, pool, "non-system message without sender", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 3, 'TEXT', 'missing sender', '{}'::jsonb)`, appID, groupID)
	expectSQLFailureCode(t, pool, "sender not conversation member", "23503", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 3, $3::uuid, 'TEXT', 'outsider', '{}'::jsonb)`, appID, groupID, p2)
	expectSQLFailureCode(t, pool, "empty message content", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 3, $3::uuid, 'TEXT', '', '{}'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "text content over 64 KiB", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 3, $3::uuid, 'TEXT', repeat('a', 65537), '{}'::jsonb)`, appID, groupID, p0)
	textAtLimitID := queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 3, $3::uuid, 'TEXT', repeat('a', 65536), '{}'::jsonb) RETURNING id::text`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "media reference over 2048 bytes", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 4, $3::uuid, 'IMAGE', repeat('u', 2049), '{"width":1,"height":1}'::jsonb)`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "media content with control character", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 8, $3::uuid, 'IMAGE', E'https://example.test/a\nb.png', '{"width":1,"height":1}'::jsonb)`,
		appID, groupID, p0)
	mediaAtLimitID := queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 4, $3::uuid, 'IMAGE', repeat('u', 2048), '{"width":1,"height":1}'::jsonb) RETURNING id::text`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "array message meta", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 5, $3::uuid, 'TEXT', 'hello', '[]'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "scalar message meta", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 5, $3::uuid, 'TEXT', 'hello', '"value"'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "text message with non-empty meta", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 9, $3::uuid, 'TEXT', 'hello', '{"extra":1}'::jsonb)`, appID, groupID, p0)
	expectSQLFailureCode(t, pool, "image missing height", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 10, $3::uuid, 'IMAGE', 'https://example.test/image.png', '{"width":1}'::jsonb)`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "image extra meta field", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 11, $3::uuid, 'IMAGE', 'https://example.test/image.png', '{"width":1,"height":1,"extra":1}'::jsonb)`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "image non-positive width", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 12, $3::uuid, 'IMAGE', 'https://example.test/image.png', '{"width":0,"height":1}'::jsonb)`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "file invalid file name", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 13, $3::uuid, 'FILE', 'https://example.test/file', '{"file_name":" receipt.pdf","size_bytes":1}'::jsonb)`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "location latitude out of range", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 14, $3::uuid, 'LOCATION', 'geo:0,0', '{"latitude":90.1,"longitude":0}'::jsonb)`,
		appID, groupID, p0)
	expectSQLFailureCode(t, pool, "oversized message meta", "23514", `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 15, $3::uuid, 'FILE', 'https://example.test/file',
		jsonb_build_object('file_name', repeat('a', 9000), 'size_bytes', 1))`, appID, groupID, p0)
	queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 6, $3::uuid, 'FILE', 'https://example.test/file/1',
		'{"file_name":"receipt.pdf","size_bytes":42}'::jsonb) RETURNING id::text`, appID, groupID, p0)
	queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 7, $3::uuid, 'LOCATION', 'geo:37.7,-122.4',
		'{"latitude":37.7,"longitude":-122.4}'::jsonb) RETURNING id::text`, appID, groupID, p0)

	gotMessageColumns := tableColumnNames(t, pool, "messages")
	slices.Sort(gotMessageColumns)
	wantMessageColumns := []string{
		"app_id", "content", "conversation_id", "created_at", "id", "meta",
		"sender_participant_id", "seq", "type",
	}
	if !slices.Equal(gotMessageColumns, wantMessageColumns) {
		t.Errorf("messages columns = %v, want exactly %v", gotMessageColumns, wantMessageColumns)
	}
	gotIdempotencyColumns := tableColumnNames(t, pool, "message_idempotency")
	slices.Sort(gotIdempotencyColumns)
	wantIdempotencyColumns := []string{
		"app_id", "created_at", "idempotency_key_hash", "message_id",
		"operation", "principal_id", "request_hash",
	}
	if !slices.Equal(gotIdempotencyColumns, wantIdempotencyColumns) {
		t.Errorf("message_idempotency columns = %v, want exactly %v", gotIdempotencyColumns, wantIdempotencyColumns)
	}

	idempotencyInsert := `INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'SEND_MESSAGE', decode(repeat('01', 32), 'hex'), decode(repeat('02', 32), 'hex'), $3::uuid)`
	execSQL(t, pool, idempotencyInsert, appID, actors[0].PrincipalID, textMessageID)
	expectSQLFailureCode(t, pool, "duplicate idempotency scope", "23505", idempotencyInsert,
		appID, actors[0].PrincipalID, textMessageID)
	execSQL(t, pool, `INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'SEND_MESSAGE', decode(repeat('01', 32), 'hex'), decode(repeat('02', 32), 'hex'), $3::uuid)`,
		appID, actors[1].PrincipalID, systemMessageID)
	expectSQLFailureCode(t, pool, "duplicate message idempotency message_id", "23505", `INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'SEND_MESSAGE', decode(repeat('03', 32), 'hex'), decode(repeat('04', 32), 'hex'), $3::uuid)`,
		appID, actors[0].PrincipalID, textMessageID)
	expectSQLFailureCode(t, pool, "request hash wrong length", "23514", `INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'OTHER', decode(repeat('05', 32), 'hex'), decode('01', 'hex'), $3::uuid)`,
		appID, actors[0].PrincipalID, mediaAtLimitID)
	expectSQLFailureCode(t, pool, "idempotency key hash wrong length", "23514", `INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'OTHER', decode('01', 'hex'), decode(repeat('06', 32), 'hex'), $3::uuid)`,
		appID, actors[0].PrincipalID, textAtLimitID)
	expectSQLFailureCode(t, pool, "idempotency principal app mismatch", "23503", `INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'OTHER', decode(repeat('07', 32), 'hex'), decode(repeat('08', 32), 'hex'), $3::uuid)`,
		secondAppID, actors[0].PrincipalID, secondMessageID)

	ctx := context.Background()
	crossAppTx := pool.gorm.WithContext(ctx).Begin()
	if crossAppTx.Error != nil {
		t.Fatalf("begin deferred cross-app FK tx: %v", crossAppTx.Error)
	}
	defer func() { _ = crossAppTx.Rollback().Error }()
	if err := crossAppTx.Exec(`INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'CROSS_APP', decode(repeat('0d', 32), 'hex'), decode(repeat('0e', 32), 'hex'), $3::uuid)`,
		appID, actors[0].PrincipalID, secondMessageID).Error; err != nil {
		t.Fatalf("deferred cross-app message FK insert inside tx error = %v", err)
	}
	assertSQLState(t, crossAppTx.Commit().Error, "23503")

	missingMessageTx := pool.gorm.WithContext(ctx).Begin()
	if missingMessageTx.Error != nil {
		t.Fatalf("begin deferred FK tx: %v", missingMessageTx.Error)
	}
	defer func() { _ = missingMessageTx.Rollback().Error }()
	if err := missingMessageTx.Exec(`INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'MISSING', decode(repeat('09', 32), 'hex'), decode(repeat('0a', 32), 'hex'), gen_random_uuid())`,
		appID, actors[0].PrincipalID).Error; err != nil {
		t.Fatalf("deferred FK insert inside tx error = %v", err)
	}
	assertSQLState(t, missingMessageTx.Commit().Error, "23503")

	claimTx := pool.gorm.WithContext(ctx).Begin()
	if claimTx.Error != nil {
		t.Fatalf("begin claim tx: %v", claimTx.Error)
	}
	defer func() { _ = claimTx.Rollback().Error }()
	claimedMessageID := queryID(t, pool, `SELECT gen_random_uuid()::text`)
	if err := claimTx.Exec(`INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'SEND_MESSAGE', decode(repeat('0b', 32), 'hex'), decode(repeat('0c', 32), 'hex'), $3::uuid)`,
		appID, actors[1].PrincipalID, claimedMessageID).Error; err != nil {
		t.Fatalf("claim insert before message error = %v", err)
	}
	if err := claimTx.Exec(`INSERT INTO messages
		(id, app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 20, $4::uuid, 'TEXT', 'claimed', '{}'::jsonb)`,
		claimedMessageID, appID, groupID, p0).Error; err != nil {
		t.Fatalf("message insert after claim error = %v", err)
	}
	if err := claimTx.Commit().Error; err != nil {
		t.Fatalf("claim + message commit error = %v", err)
	}
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestRuntimeRolePrivileges(t *testing.T) {
	_, pool := setupIMB2MigrationDatabase(t)
	appID, actors := createMessagingActors(t, pool, "runtime", 2)
	p0 := actors[0].ParticipantID
	conversationID := queryID(t, pool, `INSERT INTO conversations (app_id, type, name, created_by_participant_id)
		VALUES ($1::uuid, 'GROUP', 'Runtime', $2::uuid) RETURNING id::text`, appID, p0)
	execSQL(t, pool, `INSERT INTO conversation_members (conversation_id, participant_id, app_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'OWNER')`, conversationID, p0, appID)
	execSQL(t, pool, `INSERT INTO conversation_sequences (conversation_id, app_id, last_seq, last_activity_at)
		VALUES ($1::uuid, $2::uuid, 1, now())`, conversationID, appID)
	messageID := queryID(t, pool, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 1, $3::uuid, 'TEXT', 'original', '{}'::jsonb) RETURNING id::text`,
		appID, conversationID, p0)

	wantPrivileges := []struct {
		table     string
		canUpdate bool
		canDelete bool
	}{
		{table: "conversations", canUpdate: true},
		{table: "conversation_members", canUpdate: true},
		{table: "conversation_sequences", canUpdate: true},
		{table: "message_idempotency", canUpdate: false},
		{table: "messages", canUpdate: false},
	}
	var roleExists bool
	if err := pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cairn_runtime')`).Scan(&roleExists); err != nil {
		t.Fatalf("check runtime role: %v", err)
	}
	if !roleExists {
		t.Fatal("cairn_runtime role is required for runtime grant verification")
	}
	for _, want := range wantPrivileges {
		var canSelect, canInsert, canUpdate, canDelete, canTruncate bool
		if err := pool.QueryRow(context.Background(), `SELECT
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
	if err := pool.QueryRow(context.Background(), `SELECT has_schema_privilege('cairn_runtime', 'public', 'CREATE')`).Scan(&schemaCreate); err != nil {
		t.Fatalf("check runtime schema privilege: %v", err)
	}
	if schemaCreate {
		t.Error("cairn_runtime must not have CREATE on public schema")
	}

	ctx := context.Background()
	runtimeTx := pool.gorm.WithContext(ctx).Begin()
	if runtimeTx.Error != nil {
		t.Fatalf("begin runtime DML tx: %v", runtimeTx.Error)
	}
	defer func() { _ = runtimeTx.Rollback().Error }()
	if err := runtimeTx.Exec(`SET LOCAL ROLE cairn_runtime`).Error; err != nil {
		t.Fatalf("set local role: %v", err)
	}
	runtimeConversationID := queryIDFromTx(t, runtimeTx, `INSERT INTO conversations
		(app_id, type, name, created_by_participant_id)
		VALUES ($1::uuid, 'SUPPORT', 'Runtime support', $2::uuid) RETURNING id::text`, appID, p0)
	if err := runtimeTx.Exec(`INSERT INTO conversation_members (conversation_id, participant_id, app_id, role)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'MEMBER')`, runtimeConversationID, p0, appID).Error; err != nil {
		t.Fatalf("runtime member insert: %v", err)
	}
	if err := runtimeTx.Exec(`INSERT INTO conversation_sequences (conversation_id, app_id)
		VALUES ($1::uuid, $2::uuid)`, runtimeConversationID, appID).Error; err != nil {
		t.Fatalf("runtime sequence insert: %v", err)
	}
	runtimeMessageID := queryIDFromTx(t, runtimeTx, `INSERT INTO messages
		(app_id, conversation_id, seq, sender_participant_id, type, content, meta)
		VALUES ($1::uuid, $2::uuid, 1, $3::uuid, 'TEXT', 'runtime', '{}'::jsonb) RETURNING id::text`,
		appID, runtimeConversationID, p0)
	if err := runtimeTx.Exec(`INSERT INTO message_idempotency
		(app_id, principal_id, operation, idempotency_key_hash, request_hash, message_id)
		VALUES ($1::uuid, $2::uuid, 'SEND_MESSAGE', decode(repeat('11', 32), 'hex'), decode(repeat('12', 32), 'hex'), $3::uuid)`,
		appID, actors[0].PrincipalID, runtimeMessageID).Error; err != nil {
		t.Fatalf("runtime idempotency insert: %v", err)
	}
	for _, query := range []string{
		`UPDATE conversations SET name = 'Runtime updated', updated_at = now() WHERE id = '` + runtimeConversationID + `'`,
		`UPDATE conversation_members SET muted_until = now() WHERE conversation_id = '` + runtimeConversationID + `'`,
		`UPDATE conversation_sequences SET last_seq = 1, last_activity_at = now() WHERE conversation_id = '` + runtimeConversationID + `'`,
	} {
		if err := runtimeTx.Exec(query).Error; err != nil {
			t.Fatalf("runtime allowed update failed: %v", err)
		}
	}
	if err := runtimeTx.Commit().Error; err != nil {
		t.Fatalf("commit runtime DML tx: %v", err)
	}

	expectRuntimeSQLFailureCode(t, pool, "runtime update messages", "42501",
		`UPDATE messages SET content = 'tampered' WHERE id = $1::uuid`, messageID)
	expectRuntimeSQLFailureCode(t, pool, "runtime delete messages", "42501",
		`DELETE FROM messages WHERE id = $1::uuid`, messageID)
	expectRuntimeSQLFailureCode(t, pool, "runtime truncate messages", "42501",
		`TRUNCATE messages`)
	expectRuntimeSQLFailureCode(t, pool, "runtime delete conversation", "42501",
		`DELETE FROM conversations WHERE id = $1::uuid`, conversationID)
	expectRuntimeSQLFailureCode(t, pool, "runtime delete conversation member", "42501",
		`DELETE FROM conversation_members WHERE conversation_id = $1::uuid`, conversationID)
	expectRuntimeSQLFailureCode(t, pool, "runtime update message_idempotency", "42501",
		`UPDATE message_idempotency SET request_hash = decode(repeat('13', 32), 'hex') WHERE message_id = $1::uuid`,
		runtimeMessageID)
	var content string
	if err := pool.QueryRow(ctx, `SELECT content FROM messages WHERE id = $1::uuid`, messageID).Scan(&content); err != nil {
		t.Fatalf("read message after denied mutations: %v", err)
	}
	if content != "original" {
		t.Fatalf("message content = %q after denied mutations, want %q", content, "original")
	}
	expectRuntimeSQLFailureCode(t, pool, "runtime DDL create table", "42501",
		`CREATE TABLE runtime_ddl_forbidden (id integer)`)
	expectRuntimeSQLFailureCode(t, pool, "runtime DDL alter messages", "42501",
		`ALTER TABLE messages ADD COLUMN tampered text`)
}

func queryIDFromTx(t *testing.T, tx *gorm.DB, query string, args ...any) string {
	t.Helper()
	var id string
	if err := tx.Raw(query, args...).Row().Scan(&id); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return id
}

// Req: 会话基础与单聊唯一性; 消息发送、分页与不可变存储; 消息请求幂等
// Type: adversarial
func TestIMB2MigrationFailureLeavesNoPartialSchemaAndRecoversDirty(t *testing.T) {
	dbURL := createTempDatabase(t, testDatabaseURL(t))
	read := func(name string) []byte {
		t.Helper()
		data, err := fs.ReadFile(gatewaymigrations.Files, name)
		if err != nil {
			t.Fatalf("read migration %s: %v", name, err)
		}
		return data
	}
	brokenFiles := fstest.MapFS{
		"0001_create_gateway_baseline.up.sql":   &fstest.MapFile{Data: read("0001_create_gateway_baseline.up.sql")},
		"0001_create_gateway_baseline.down.sql": &fstest.MapFile{Data: read("0001_create_gateway_baseline.down.sql")},
		"0002_identity_baseline.up.sql":         &fstest.MapFile{Data: read("0002_identity_baseline.up.sql")},
		"0002_identity_baseline.down.sql":       &fstest.MapFile{Data: read("0002_identity_baseline.down.sql")},
		"0003_im_messaging_baseline.up.sql": &fstest.MapFile{Data: append(
			read("0003_im_messaging_baseline.up.sql"),
			[]byte("\nTHIS IS NOT VALID SQL;\n")...,
		)},
		"0003_im_messaging_baseline.down.sql": &fstest.MapFile{Data: read("0003_im_messaging_baseline.down.sql")},
	}
	if err := database.MigrateUp(dbURL, brokenFiles); err == nil {
		t.Fatal("MigrateUp() with invalid 0003 SQL succeeded, want error")
	}

	pool := openMigrationTestPool(t, dbURL)
	ctx := context.Background()
	for _, table := range identityTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("failed 0003 migration left identity table %s missing", table)
		}
	}
	for _, table := range imMessagingTables {
		if tableExists(t, pool, table) {
			t.Fatalf("failed 0003 migration left partial table %s", table)
		}
	}
	if constraintExists(t, pool, "participants_id_app_uq") {
		t.Fatal("failed 0003 migration left participants_id_app_uq constraint behind")
	}
	var version int
	var dirty bool
	if err := pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if version != 3 || !dirty {
		t.Fatalf("schema_migrations after failed 0003 = version %d dirty %v, want version 3 dirty true", version, dirty)
	}
	probe := database.NewSchemaProbe(pool.gorm, 3)
	if err := probe.Check(ctx); !errors.Is(err, database.ErrSchemaDirty) {
		t.Fatalf("probe after failed 0003 = %v, want ErrSchemaDirty", err)
	}
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err == nil {
		t.Fatal("MigrateUp() with dirty schema succeeded, want error")
	}

	if err := pool.Exec(ctx, `UPDATE schema_migrations SET version = 2, dirty = false`); err != nil {
		t.Fatalf("recover dirty schema_migrations: %v", err)
	}
	if err := database.MigrateUp(dbURL, gatewaymigrations.Files); err != nil {
		t.Fatalf("MigrateUp() after dirty recovery error = %v", err)
	}
	latest, err := gatewaymigrations.LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion() error = %v", err)
	}
	recoveredProbe := database.NewSchemaProbe(pool.gorm, latest)
	if err := recoveredProbe.Check(ctx); err != nil {
		t.Fatalf("probe after dirty recovery = %v, want nil", err)
	}
	for _, table := range imMessagingTables {
		if !tableExists(t, pool, table) {
			t.Fatalf("dirty recovery did not create table %s", table)
		}
	}
}
