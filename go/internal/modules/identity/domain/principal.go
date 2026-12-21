package identity

import "time"

// Principal is an app-scoped authenticatable identity backed by an account
// when the type requires one.
type Principal struct {
	ID            string
	AppID         string
	AccountID     *string
	PrincipalType PrincipalType
	DisplayName   *string
	AvatarURL     *string
	Status        Status
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Active reports whether the principal is enabled.
func (p Principal) Active() bool {
	return p.Status.Active()
}
