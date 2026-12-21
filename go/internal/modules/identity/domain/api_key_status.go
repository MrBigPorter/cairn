package identity

// APIKeyStatus is the lifecycle status of an app API key.
type APIKeyStatus string

const (
	APIKeyStatusActive  APIKeyStatus = "ACTIVE"
	APIKeyStatusRevoked APIKeyStatus = "REVOKED"
)

// Valid reports whether s is a known API key status.
func (s APIKeyStatus) Valid() bool {
	return s == APIKeyStatusActive || s == APIKeyStatusRevoked
}

// Active reports whether s is the enabled API key status.
func (s APIKeyStatus) Active() bool {
	return s == APIKeyStatusActive
}
