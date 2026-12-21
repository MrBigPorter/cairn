package identity

import "time"

// AppIdentitySource registers an external identity namespace an app may assert.
type AppIdentitySource struct {
	AppID     string
	Provider  string
	Issuer    string
	CreatedAt time.Time
}
