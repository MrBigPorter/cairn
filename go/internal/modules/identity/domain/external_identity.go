package identity

import "time"

// ExternalIdentity maps one external (provider, issuer, subject) namespace
// identity to exactly one account.
type ExternalIdentity struct {
	ID        string
	AccountID string
	Provider  string
	Issuer    string
	Subject   string
	CreatedAt time.Time
	UpdatedAt time.Time
}
