package imrepo

import (
	"testing"
	"time"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// Req: 会话基础与单聊唯一性
// Type: adversarial
func TestBuildInitialMembers_NormalizesUUIDCaseForDedupAndOwner(t *testing.T) {
	const (
		creatorUpper = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
		creatorLower = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		memberUpper  = "BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"
		memberLower  = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	)
	createdAt := time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC)
	input := imdomain.ConversationCreate{
		ID:                     "CCCCCCCC-CCCC-4CCC-8CCC-CCCCCCCCCCCC",
		AppID:                  "DDDDDDDD-DDDD-4DDD-8DDD-DDDDDDDDDDDD",
		Type:                   imdomain.ConversationTypeGroup,
		CreatedByParticipantID: creatorUpper,
		MemberParticipantIDs:   []string{creatorLower, memberUpper, memberLower},
		CreatedAt:              createdAt,
	}
	members, ok := buildInitialMembers(input)
	if !ok {
		t.Fatal("buildInitialMembers() rejected valid input")
	}
	if len(members) != 2 {
		t.Fatalf("member count = %d, want 2: %#v", len(members), members)
	}
	if members[0].ParticipantID.String() != creatorLower || members[0].Role != string(imdomain.MemberRoleOwner) {
		t.Fatalf("creator member = %#v, want lowercase creator with OWNER role", members[0])
	}
	if members[1].ParticipantID.String() != memberLower || members[1].Role != string(imdomain.MemberRoleMember) {
		t.Fatalf("second member = %#v, want lowercase member with MEMBER role", members[1])
	}
}

// Req: 会话基础与单聊唯一性
// Type: negative
func TestBuildInitialMembers_RejectsInvalidMember(t *testing.T) {
	input := imdomain.ConversationCreate{
		ID:                     "CCCCCCCC-CCCC-4CCC-8CCC-CCCCCCCCCCCC",
		AppID:                  "DDDDDDDD-DDDD-4DDD-8DDD-DDDDDDDDDDDD",
		Type:                   imdomain.ConversationTypeGroup,
		CreatedByParticipantID: "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
		MemberParticipantIDs:   []string{"not-a-uuid"},
		CreatedAt:              time.Date(2030, 4, 5, 6, 7, 8, 0, time.UTC),
	}
	if _, ok := buildInitialMembers(input); ok {
		t.Fatal("buildInitialMembers() accepted invalid member UUID")
	}
}
