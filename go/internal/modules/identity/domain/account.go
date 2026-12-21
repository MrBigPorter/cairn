package identity

import "time"

// Account is the global platform identity container shared across apps.
type Account struct {
	ID        string
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Active reports whether the account is enabled.
func (a Account) Active() bool {
	return a.Status.Active()
}
