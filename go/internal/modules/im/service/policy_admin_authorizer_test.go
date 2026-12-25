package im

import (
	"context"
	"errors"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

func policyAdminTestInput(scopes []string) imdomain.PolicyAdminInput {
	return imdomain.PolicyAdminInput{
		AppID:         testAppID,
		PrincipalID:   testPrincipalID,
		PrincipalType: imdomain.ParticipantTypeHuman,
		Scopes:        scopes,
	}
}

// Req: 策略管理授权与租户隔离
// Type: positive
func TestScopePolicyAdminAuthorizer_AllowsOnlyIMAdminScope(t *testing.T) {
	authorizer, err := NewScopePolicyAdminAuthorizer()
	if err != nil {
		t.Fatalf("NewScopePolicyAdminAuthorizer() error = %v", err)
	}
	tests := []struct {
		name    string
		scopes  []string
		wantErr error
	}{
		{name: "admin scope alone", scopes: []string{"im_admin"}},
		{name: "im and admin scopes", scopes: []string{"im", "im_admin"}},
		{name: "normal im scope only", scopes: []string{"im"}, wantErr: imdomain.ErrForbidden},
		{name: "unrelated admin-like scope", scopes: []string{"admin"}, wantErr: imdomain.ErrForbidden},
		{name: "no scopes", scopes: nil, wantErr: imdomain.ErrForbidden},
		{name: "empty admin scope", scopes: []string{""}, wantErr: imdomain.ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := authorizer.AuthorizePolicyAdmin(context.Background(), policyAdminTestInput(tt.scopes))
			if tt.wantErr == nil && err != nil {
				t.Fatalf("AuthorizePolicyAdmin() error = %v, want nil", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("AuthorizePolicyAdmin() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// Req: 策略管理授权与租户隔离
// Type: negative
func TestScopePolicyAdminAuthorizer_DeniesMissingIdentityAndOperatorType(t *testing.T) {
	authorizer, err := NewScopePolicyAdminAuthorizer()
	if err != nil {
		t.Fatalf("NewScopePolicyAdminAuthorizer() error = %v", err)
	}
	tests := []struct {
		name  string
		input imdomain.PolicyAdminInput
	}{
		{
			name: "missing app id",
			input: imdomain.PolicyAdminInput{
				PrincipalID: testPrincipalID,
				Scopes:      []string{"im_admin"},
			},
		},
		{
			name: "missing principal id",
			input: imdomain.PolicyAdminInput{
				AppID:  testAppID,
				Scopes: []string{"im_admin"},
			},
		},
		{
			name: "operator without admin scope",
			input: imdomain.PolicyAdminInput{
				AppID:         testAppID,
				PrincipalID:   testPrincipalID,
				PrincipalType: imdomain.ParticipantTypeOperator,
				Scopes:        []string{"im"},
			},
		},
		{
			name: "operator with only normal scopes",
			input: imdomain.PolicyAdminInput{
				AppID:         testAppID,
				PrincipalID:   testPrincipalID,
				PrincipalType: imdomain.ParticipantTypeOperator,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := authorizer.AuthorizePolicyAdmin(context.Background(), tt.input); !errors.Is(err, imdomain.ErrForbidden) {
				t.Fatalf("AuthorizePolicyAdmin() error = %v, want ErrForbidden", err)
			}
		})
	}
}

// Req: 策略管理授权与租户隔离
// Type: negative
func TestDenyAllPolicyAdminAuthorizer_AlwaysDenies(t *testing.T) {
	var authorizer imdomain.PolicyAdminAuthorizer = DenyAllPolicyAdminAuthorizer{}
	if err := authorizer.AuthorizePolicyAdmin(context.Background(), policyAdminTestInput([]string{"im", "im_admin"})); !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("AuthorizePolicyAdmin() error = %v, want ErrForbidden", err)
	}
	if err := authorizer.AuthorizePolicyAdmin(context.Background(), imdomain.PolicyAdminInput{}); !errors.Is(err, imdomain.ErrForbidden) {
		t.Fatalf("AuthorizePolicyAdmin() empty input error = %v, want ErrForbidden", err)
	}
}
