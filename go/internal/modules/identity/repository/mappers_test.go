package identityrepo

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	identitydomain "github.com/MrBigPorter/cairn/go/internal/modules/identity/domain"
	"github.com/MrBigPorter/cairn/go/internal/modules/identity/repository/model"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestPrincipalFromModel_MapsUUIDAndNullableColumns(t *testing.T) {
	const (
		idUpper      = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
		appUpper     = "BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"
		accountUpper = "CCCCCCCC-CCCC-4CCC-8CCC-CCCCCCCCCCCC"
		displayName  = "Synthetic User"
		avatarURL    = "https://example.invalid/avatar.png"
	)
	accountID := uuid.MustParse(accountUpper)
	row := model.Principal{
		ID:            uuid.MustParse(idUpper),
		AppID:         uuid.MustParse(appUpper),
		AccountID:     &accountID,
		PrincipalType: string(identitydomain.PrincipalTypeHuman),
		DisplayName:   stringPtr(displayName),
		AvatarURL:     stringPtr(avatarURL),
		Status:        string(identitydomain.StatusActive),
		CreatedAt:     time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
		UpdatedAt:     time.Date(2030, 1, 2, 4, 4, 5, 0, time.UTC),
	}

	got := principalFromModel(row)
	if got.ID != strings.ToLower(idUpper) || got.AppID != strings.ToLower(appUpper) {
		t.Fatalf("principal IDs = %q/%q, want lowercase UUIDs", got.ID, got.AppID)
	}
	if got.AccountID == nil || *got.AccountID != strings.ToLower(accountUpper) {
		t.Fatalf("principal AccountID = %v, want %q", got.AccountID, strings.ToLower(accountUpper))
	}
	if got.DisplayName == nil || *got.DisplayName != displayName {
		t.Fatalf("principal DisplayName = %v, want %q", got.DisplayName, displayName)
	}
	if got.AvatarURL == nil || *got.AvatarURL != avatarURL {
		t.Fatalf("principal AvatarURL = %v, want %q", got.AvatarURL, avatarURL)
	}
	if got.PrincipalType != identitydomain.PrincipalTypeHuman || got.Status != identitydomain.StatusActive {
		t.Fatalf("principal type/status = %s/%s, want HUMAN/ACTIVE", got.PrincipalType, got.Status)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestPrincipalFromModel_PreservesNilNullableColumns(t *testing.T) {
	row := model.Principal{
		ID:            uuid.MustParse("AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"),
		AppID:         uuid.MustParse("BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"),
		PrincipalType: string(identitydomain.PrincipalTypeBot),
		Status:        string(identitydomain.StatusActive),
	}
	got := principalFromModel(row)
	if got.AccountID != nil || got.DisplayName != nil || got.AvatarURL != nil {
		t.Fatalf("principal nullable fields = %v/%v/%v, want nil/nil/nil",
			got.AccountID, got.DisplayName, got.AvatarURL)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestAPIKeyFromModel_MapsUUIDAndScopesWithoutAliasing(t *testing.T) {
	row := model.APIKey{
		ID:        uuid.MustParse("AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"),
		AppID:     uuid.MustParse("BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"),
		Name:      "integration-key",
		KeyPrefix: "abcd1234",
		KeyHash:   []byte{1, 2, 3},
		Scopes:    database.TextArray{"im"},
		Status:    string(identitydomain.APIKeyStatusActive),
		CreatedAt: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	got := apiKeyFromModel(row)
	if got.ID != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" ||
		got.AppID != "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb" {
		t.Fatalf("api key IDs = %q/%q, want lowercase UUIDs", got.ID, got.AppID)
	}
	if !slices.Equal(got.Scopes, []string{"im"}) {
		t.Fatalf("api key Scopes = %v, want [im]", got.Scopes)
	}
	row.Scopes[0] = "mutated"
	if !slices.Equal(got.Scopes, []string{"im"}) {
		t.Fatalf("api key Scopes aliased model slice: %v", got.Scopes)
	}
	if !bytes.Equal(got.KeyHash, []byte{1, 2, 3}) {
		t.Fatalf("api key KeyHash = %v, want [1 2 3]", got.KeyHash)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestAPIKeyFromModel_EmptyScopesStayNonNil(t *testing.T) {
	got := apiKeyFromModel(model.APIKey{
		ID:     uuid.MustParse("AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"),
		AppID:  uuid.MustParse("BBBBBBBB-BBBB-4BBB-8BBB-BBBBBBBBBBBB"),
		Scopes: database.TextArray{},
	})
	if got.Scopes == nil || len(got.Scopes) != 0 {
		t.Fatalf("api key Scopes = %#v, want non-nil empty slice", got.Scopes)
	}
}

// Req: 接入平台、身份来源与主体模型
// Type: positive
func TestIdentityColumnProjections_UseBareDatabaseColumns(t *testing.T) {
	forbidden := []string{"::text", "array_to_json", "COALESCE("}
	for name, columns := range map[string]string{
		"apiKeyColumns":    apiKeyColumns("k."),
		"principalColumns": principalColumns,
	} {
		for _, token := range forbidden {
			if strings.Contains(columns, token) {
				t.Fatalf("%s projection contains %q: %s", name, token, columns)
			}
		}
	}
}

func stringPtr(value string) *string { return &value }
