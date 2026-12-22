package im

import (
	"context"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// AllowAllSendPolicy is the B2 default SendPolicy that permits every send. B3
// replaces it with a capability-aware policy implementation.
type AllowAllSendPolicy struct{}

var _ imdomain.SendPolicy = AllowAllSendPolicy{}

// AuthorizeSend always allows the send.
func (AllowAllSendPolicy) AuthorizeSend(_ context.Context, _ imdomain.SendPolicyInput) error {
	return nil
}
