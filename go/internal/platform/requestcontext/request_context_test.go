package requestcontext

import (
	"context"
	"testing"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestIdentityRoundTripClonesScopes(t *testing.T) {
	scopes := []string{"im"}
	ctx := WithIdentity(context.Background(), Identity{
		AppID:         "app-1",
		PrincipalID:   "principal-1",
		PrincipalType: "HUMAN",
		Scopes:        scopes,
		ParticipantID: "participant-1",
	})
	scopes[0] = "mutated"

	got, ok := IdentityFromContext(ctx)
	if !ok {
		t.Fatal("IdentityFromContext() ok = false, want true")
	}
	if got.AppID != "app-1" || got.PrincipalID != "principal-1" ||
		got.PrincipalType != "HUMAN" || got.ParticipantID != "participant-1" {
		t.Fatalf("IdentityFromContext() = %+v", got)
	}
	if len(got.Scopes) != 1 || got.Scopes[0] != "im" {
		t.Fatalf("Scopes = %v, want [im]", got.Scopes)
	}
	got.Scopes[0] = "changed"
	again, ok := IdentityFromContext(ctx)
	if !ok || again.Scopes[0] != "im" {
		t.Fatalf("context scopes were mutated: %+v", again)
	}
}

// Req: IM 运行时、迁移与生产安全基线
// Type: negative
func TestIdentityFromContext_EmptyOrNil(t *testing.T) {
	if got, ok := IdentityFromContext(context.Background()); ok || got.AppID != "" {
		t.Fatalf("IdentityFromContext(background) = %+v, %v; want zero, false", got, ok)
	}
	if got, ok := IdentityFromContext(nil); ok || got.AppID != "" {
		t.Fatalf("IdentityFromContext(nil) = %+v, %v; want zero, false", got, ok)
	}
	ctx := WithIdentity(context.Background(), Identity{AppID: "app-nil-scopes"})
	got, ok := IdentityFromContext(ctx)
	if !ok || got.Scopes != nil {
		t.Fatalf("nil scopes = %+v, %v; want nil scope slice preserved", got, ok)
	}
}
