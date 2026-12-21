package identity

import "time"

// App is a downstream platform/tenant isolation boundary that integrates with Cairn.
type App struct {
	ID        string
	Code      string
	Name      string
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Active reports whether the app is enabled.
func (a App) Active() bool {
	return a.Status.Active()
}
