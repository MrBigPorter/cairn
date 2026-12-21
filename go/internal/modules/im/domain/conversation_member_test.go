package im

import (
	"testing"
	"time"
)

// Req: 会话基础与单聊唯一性
// Type: positive
func TestMemberRole_Valid(t *testing.T) {
	cases := []struct {
		name string
		role MemberRole
		want bool
	}{
		{name: "owner", role: MemberRoleOwner, want: true},
		{name: "admin", role: MemberRoleAdmin, want: true},
		{name: "member", role: MemberRoleMember, want: true},
		{name: "lowercase", role: "member", want: false},
		{name: "unknown", role: "GUEST", want: false},
		{name: "empty", role: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.role.Valid(); got != tc.want {
				t.Fatalf("%q.Valid() = %v, want %v", tc.role, got, tc.want)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestConversationMember_MutedAtBoundary(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		mutedUntil *time.Time
		now        time.Time
		want       bool
	}{
		{name: "not muted", mutedUntil: nil, now: now, want: false},
		{name: "muted in future", mutedUntil: testPtr(now.Add(time.Second)), now: now, want: true},
		{name: "muted until exact boundary is lifted", mutedUntil: testPtr(now), now: now, want: false},
		{name: "muted until past is lifted", mutedUntil: testPtr(now.Add(-time.Second)), now: now, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			member := ConversationMember{MutedUntil: tc.mutedUntil}
			if got := member.MutedAt(tc.now); got != tc.want {
				t.Fatalf("MutedAt() = %v, want %v", got, tc.want)
			}
		})
	}
}
