package im

import (
	"context"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// Type: positive
func TestAllowAllSendPolicy_AllowsAllRequests(t *testing.T) {
	tests := []struct {
		name  string
		input imdomain.SendPolicyInput
	}{
		{
			name: "text message in group",
			input: imdomain.SendPolicyInput{
				AppID:            testAppID,
				PrincipalID:      testPrincipalID,
				ParticipantID:    testParticipantID,
				ConversationID:   testConversationID,
				ConversationType: imdomain.ConversationTypeGroup,
				MessageType:      imdomain.MessageTypeText,
			},
		},
		{
			name: "image message in direct conversation",
			input: imdomain.SendPolicyInput{
				AppID:            testAppID,
				PrincipalID:      testPrincipalID,
				ParticipantID:    testParticipantID,
				ConversationID:   testConversationID,
				ConversationType: imdomain.ConversationTypeDirect,
				MessageType:      imdomain.MessageTypeImage,
			},
		},
		{
			name: "empty input",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var policy imdomain.SendPolicy = AllowAllSendPolicy{}
			if err := policy.AuthorizeSend(context.Background(), tt.input); err != nil {
				t.Fatalf("AuthorizeSend() error = %v, want nil", err)
			}
		})
	}
}
